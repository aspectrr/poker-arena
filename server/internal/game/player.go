package game

import (
	"context"
	"errors"
	"fmt"
	"time"

	"pokerarena/internal/llm"
	"pokerarena/internal/model"
)

// Player wraps persistent player data with runtime state.
type Player struct {
	Model      *model.Player
	Chips      int
	Hand       []Card
	CurrentBet int
	HasFolded  bool
	IsAllIn    bool
	ModelName  string
	client     *llm.Client
}

// NewPlayer creates a runtime player representation.
func NewPlayer(m *model.Player, client *llm.Client) *Player {
	modelName := ""
	if m != nil {
		modelName = m.ModelName
	}
	if modelName == "" && client != nil {
		modelName = client.DefaultModel
	}
	return &Player{
		Model:     m,
		Chips:     m.StartingChips,
		Hand:      make([]Card, 0, 2),
		ModelName: modelName,
		client:    client,
	}
}

// ID returns the persistent identifier.
func (p *Player) ID() uint {
	if p.Model == nil {
		return 0
	}
	return p.Model.ID
}

// Name returns the player label.
func (p *Player) Name() string {
	if p.Model == nil {
		return "unknown"
	}
	return p.Model.Name
}

// DecideAction prompts the configured LLM for the next move.
func (p *Player) DecideAction(ctx context.Context, state GameState) (*llm.DecisionResponse, error) {
	if p.client == nil {
		return nil, errors.New("llm client not configured for player")
	}

	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	decision, err := p.client.DecideAction(ctx, llm.DecisionRequest{
		GameState:  state,
		PlayerID:   p.ID(),
		PlayerName: p.Name(),
	}, llm.DecisionOptions{
		Model: p.ModelName,
	})
	if err != nil {
		return nil, err
	}

	switch decision.Action {
	case "fold", "call":
		return decision, nil
	case "raise":
		if decision.Amount <= 0 {
			return nil, fmt.Errorf("invalid raise amount: %d", decision.Amount)
		}
		return decision, nil
	default:
		return nil, fmt.Errorf("unsupported action from LLM: %s", decision.Action)
	}
}
