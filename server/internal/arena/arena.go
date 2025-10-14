package arena

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"pokerarena/internal/game"
	"pokerarena/internal/llm"
	"pokerarena/internal/model"
)

// PokerArena manages active poker games and persistence.
type PokerArena struct {
	db        *gorm.DB
	llmClient *llm.Client

	mu      sync.RWMutex
	games   map[uint]*game.PokerGame
	runners map[uint]context.CancelFunc
}

// New creates a new arena instance.
func New(db *gorm.DB, client *llm.Client) *PokerArena {
	return &PokerArena{
		db:        db,
		llmClient: client,
		games:     map[uint]*game.PokerGame{},
		runners:   map[uint]context.CancelFunc{},
	}
}

// CreatePlayer registers a new AI agent.
func (a *PokerArena) CreatePlayer(ctx context.Context, input CreatePlayerInput) (*model.Player, error) {
	modelName := strings.TrimSpace(input.ModelName)
	player := &model.Player{
		Name:          input.Name,
		ModelName:     modelName,
		StartingChips: input.StartingChips,
	}
	if player.StartingChips == 0 {
		player.StartingChips = 1000
	}
	if player.ModelName == "" && a.llmClient != nil {
		player.ModelName = strings.TrimSpace(a.llmClient.DefaultModel)
	}
	if player.ModelName == "" {
		return nil, fmt.Errorf("model name is required for player")
	}
	if err := a.db.WithContext(ctx).Create(player).Error; err != nil {
		return nil, err
	}
	return player, nil
}

// ListPlayers returns registered players.
func (a *PokerArena) ListPlayers(ctx context.Context) ([]model.Player, error) {
	var players []model.Player
	if err := a.db.WithContext(ctx).Find(&players).Error; err != nil {
		return nil, err
	}
	return players, nil
}

// CreateTournament persists a tournament.
func (a *PokerArena) CreateTournament(ctx context.Context, name, description string) (*model.Tournament, error) {
	t := &model.Tournament{
		Name:        name,
		Description: description,
	}
	if err := a.db.WithContext(ctx).Create(t).Error; err != nil {
		return nil, err
	}
	return t, nil
}

// CreateGame initializes a game record.
func (a *PokerArena) CreateGame(ctx context.Context, input CreateGameInput) (*model.Game, error) {
	if len(input.PlayerIDs) < 2 {
		return nil, fmt.Errorf("game requires at least two players")
	}
	var players []model.Player
	if err := a.db.WithContext(ctx).Find(&players, input.PlayerIDs).Error; err != nil {
		return nil, err
	}
	if len(players) != len(input.PlayerIDs) {
		return nil, fmt.Errorf("one or more players not found")
	}
	gameModel := &model.Game{
		ExternalID: uuid.NewString(),
		Status:     "pending",
		BigBlind:   input.BigBlind,
	}
	if input.TournamentID != nil {
		gameModel.TournamentID = input.TournamentID
	}

	if err := a.db.WithContext(ctx).Create(gameModel).Error; err != nil {
		return nil, err
	}

	if err := a.db.WithContext(ctx).Model(gameModel).Association("Players").Append(players); err != nil {
		return nil, err
	}

	return gameModel, nil
}

// ListGames returns recent games with players eager-loaded.
func (a *PokerArena) ListGames(ctx context.Context) ([]model.Game, error) {
	var games []model.Game
	if err := a.db.WithContext(ctx).
		Preload("Players").
		Order("created_at DESC").
		Limit(20).
		Find(&games).Error; err != nil {
		return nil, err
	}
	return games, nil
}

// StartGame prepares the in-memory state for a given game.
func (a *PokerArena) StartGame(ctx context.Context, gameID uint) (*game.PokerGame, error) {
	pg, err := a.ensureGame(ctx, gameID)
	if err != nil {
		return nil, err
	}
	a.stopRunner(gameID)
	pg.Start()

	if err := a.updateGameRecord(ctx, pg, "running"); err != nil {
		return nil, err
	}
	a.startRunner(pg)
	return pg, nil
}

// StepGame requests the next move from the active player.
func (a *PokerArena) StepGame(ctx context.Context, gameID uint) (*game.MoveSnapshot, *game.PokerGame, error) {
	pg, err := a.ensureGame(ctx, gameID)
	if err != nil {
		return nil, nil, err
	}
	move, err := pg.Step(ctx)
	if err != nil {
		return nil, nil, err
	}

	status := "running"
	if pg.Completed {
		status = "completed"
	}
	if err := a.updateGameRecord(ctx, pg, status); err != nil {
		return nil, nil, err
	}
	if err := a.recordMove(ctx, pg, move); err != nil {
		return nil, nil, err
	}
	if pg.Completed {
		a.stopRunner(pg.ID)
	}
	return move, pg, nil
}

// GetGameSnapshot returns the current open state.
func (a *PokerArena) GetGameSnapshot(ctx context.Context, gameID uint) (*TableSnapshot, error) {
	pg, err := a.ensureGame(ctx, gameID)
	if err != nil {
		return nil, err
	}
	return buildSnapshot(pg), nil
}

func (a *PokerArena) ensureGame(ctx context.Context, gameID uint) (*game.PokerGame, error) {
	a.mu.RLock()
	if pg, ok := a.games[gameID]; ok {
		a.mu.RUnlock()
		return pg, nil
	}
	a.mu.RUnlock()

	var gameModel model.Game
	if err := a.db.WithContext(ctx).
		Preload("Players").
		First(&gameModel, gameID).Error; err != nil {
		return nil, err
	}

	players := make([]*game.Player, 0, len(gameModel.Players))
	for i := range gameModel.Players {
		playerModel := gameModel.Players[i]
		player := game.NewPlayer(&playerModel, a.llmClient)
		players = append(players, player)
	}

	pg, err := game.NewPokerGame(gameModel.ID, players, gameModel.BigBlind)
	if err != nil {
		return nil, err
	}
	if gameModel.Status == "running" || gameModel.Status == "completed" {
		// Attempt to hydrate from snapshot.
		if len(gameModel.StateSnapshot) > 0 {
			if err := hydrateFromSnapshot(pg, gameModel.StateSnapshot); err != nil {
				return nil, err
			}
		} else {
			pg.Start()
		}
	} else {
		pg.Start()
	}

	a.mu.Lock()
	a.games[gameID] = pg
	a.mu.Unlock()
	if gameModel.Status == "running" && !pg.Completed {
		before := pg.TurnDeadline
		pg.EnsureTurnWindow()
		if pg.TurnDeadline.After(before) || before.IsZero() {
			_ = a.updateGameRecord(ctx, pg, "running")
		}
		a.startRunner(pg)
	}
	return pg, nil
}

func (a *PokerArena) updateGameRecord(ctx context.Context, pg *game.PokerGame, status string) error {
	stateBytes, err := json.Marshal(buildSnapshot(pg))
	if err != nil {
		return err
	}
	historyBytes, err := json.Marshal(pg.Moves)
	if err != nil {
		return err
	}
	updates := map[string]any{
		"Status":        status,
		"StateSnapshot": datatypes.JSON(stateBytes),
		"HandHistory":   datatypes.JSON(historyBytes),
		"Pot":           pg.Pot,
	}
	return a.db.WithContext(ctx).Model(&model.Game{}).Where("id = ?", pg.ID).Updates(updates).Error
}

func (a *PokerArena) recordMove(ctx context.Context, pg *game.PokerGame, move *game.MoveSnapshot) error {
	if move == nil {
		return nil
	}
	record := &model.Move{
		GameID:    pg.ID,
		PlayerID:  move.PlayerID,
		Action:    move.Action,
		Amount:    move.Amount,
		Stage:     string(move.Stage),
		Reasoning: move.Reason,
	}
	return a.db.WithContext(ctx).Create(record).Error
}

func (a *PokerArena) startRunner(pg *game.PokerGame) {
	if pg == nil || pg.Completed {
		return
	}
	a.mu.Lock()
	if _, ok := a.runners[pg.ID]; ok {
		a.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.runners[pg.ID] = cancel
	a.mu.Unlock()

	go a.runGame(ctx, pg.ID)
}

func (a *PokerArena) stopRunner(gameID uint) {
	a.mu.Lock()
	cancel, ok := a.runners[gameID]
	if ok {
		cancel()
		delete(a.runners, gameID)
	}
	a.mu.Unlock()
}

func (a *PokerArena) runGame(ctx context.Context, gameID uint) {
	for {
		a.mu.RLock()
		pg, ok := a.games[gameID]
		if !ok {
			a.mu.RUnlock()
			return
		}
		completed := pg.Completed
		deadline := pg.TurnDeadline
		a.mu.RUnlock()

		if completed {
			a.stopRunner(gameID)
			return
		}

		wait := time.Until(deadline)
		if wait < 0 {
			wait = 0
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		if _, _, err := a.StepGame(ctx, gameID); err != nil {
			log.Printf("poker arena: step error for game %d: %v", gameID, err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}
}
