package arena

import (
	"encoding/json"
	"fmt"

	"gorm.io/datatypes"

	"pokerarena/internal/game"
)

// CreatePlayerInput holds player creation params.
type CreatePlayerInput struct {
	Name          string
	ModelName     string
	StartingChips int
}

// CreateGameInput configures a new game.
type CreateGameInput struct {
	PlayerIDs    []uint
	BigBlind     int
	TournamentID *uint
}

// TableSnapshot is a serializable view of a poker game.
type TableSnapshot struct {
	ID             uint                  `json:"id"`
	Stage          game.Stage            `json:"stage"`
	CommunityCards []game.Card           `json:"community_cards"`
	Pot            int                   `json:"pot"`
	Players        []TablePlayerSnapshot `json:"players"`
	LastMove       *game.MoveSnapshot    `json:"last_move,omitempty"`
	Winners        []TableWinner         `json:"winners,omitempty"`
	Completed      bool                  `json:"completed"`
	BigBlind       int                   `json:"big_blind"`
}

// TablePlayerSnapshot extends state with private cards.
type TablePlayerSnapshot struct {
	ID         uint        `json:"id"`
	Name       string      `json:"name"`
	Chips      int         `json:"chips"`
	CurrentBet int         `json:"current_bet"`
	HasFolded  bool        `json:"has_folded"`
	IsAllIn    bool        `json:"is_all_in"`
	Hand       []game.Card `json:"hand"`
}

// TableWinner records showdown outcomes.
type TableWinner struct {
	PlayerID uint   `json:"player_id"`
	Name     string `json:"name"`
}

func buildSnapshot(pg *game.PokerGame) *TableSnapshot {
	players := make([]TablePlayerSnapshot, 0, len(pg.Players))
	for _, p := range pg.Players {
		players = append(players, TablePlayerSnapshot{
			ID:         p.ID(),
			Name:       p.Name(),
			Chips:      p.Chips,
			CurrentBet: p.CurrentBet,
			HasFolded:  p.HasFolded,
			IsAllIn:    p.IsAllIn,
			Hand:       append([]game.Card{}, p.Hand...),
		})
	}
	winners := []TableWinner{}
	for _, w := range pg.Winners {
		winners = append(winners, TableWinner{PlayerID: w.ID(), Name: w.Name()})
	}
	return &TableSnapshot{
		ID:             pg.ID,
		Stage:          pg.Stage,
		CommunityCards: append([]game.Card{}, pg.CommunityCards...),
		Pot:            pg.Pot,
		Players:        players,
		LastMove:       pg.LastMove,
		Winners:        winners,
		Completed:      pg.Completed,
		BigBlind:       pg.BigBlind,
	}
}

func hydrateFromSnapshot(pg *game.PokerGame, data datatypes.JSON) error {
	if len(data) == 0 {
		return nil
	}
	var snapshot TableSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return err
	}
	if snapshot.ID != pg.ID {
		return fmt.Errorf("snapshot mismatch for game %d", pg.ID)
	}
	pg.Stage = snapshot.Stage
	pg.CommunityCards = append([]game.Card{}, snapshot.CommunityCards...)
	pg.Pot = snapshot.Pot
	pg.BigBlind = snapshot.BigBlind
	pg.Completed = snapshot.Completed
	pg.LastMove = snapshot.LastMove
	pg.Winners = nil
	for _, w := range snapshot.Winners {
		for _, p := range pg.Players {
			if p.ID() == w.PlayerID {
				pg.Winners = append(pg.Winners, p)
				break
			}
		}
	}
	for _, snap := range snapshot.Players {
		for _, p := range pg.Players {
			if p.ID() == snap.ID {
				p.Hand = append([]game.Card{}, snap.Hand...)
				p.Chips = snap.Chips
				p.CurrentBet = snap.CurrentBet
				p.HasFolded = snap.HasFolded
				p.IsAllIn = snap.IsAllIn
			}
		}
	}
	return nil
}
