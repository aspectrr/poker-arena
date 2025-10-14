package game

import "time"

// Stage represents the current round of betting in Texas Hold'em.
type Stage string

const (
	StagePreFlop  Stage = "preflop"
	StageFlop     Stage = "flop"
	StageTurn     Stage = "turn"
	StageRiver    Stage = "river"
	StageShowdown Stage = "showdown"
)

// GameState encapsulates all public information needed for an agent decision.
type GameState struct {
	GameID         uint             `json:"game_id"`
	Stage          Stage            `json:"stage"`
	CommunityCards []Card           `json:"community_cards"`
	Pot            int              `json:"pot"`
	MinimumRaise   int              `json:"minimum_raise"`
	CurrentBet     int              `json:"current_bet"`
	Players        []PlayerSnapshot `json:"players"`
	ActivePlayerID uint             `json:"active_player_id"`
	PlayerHand     []Card           `json:"player_hand"`
	TurnDeadline   time.Time        `json:"turn_deadline"`
	LastMove       *MoveSnapshot    `json:"last_move,omitempty"`
}

// PlayerSnapshot represents the observable state of a player.
type PlayerSnapshot struct {
	ID         uint   `json:"id"`
	Name       string `json:"name"`
	Chips      int    `json:"chips"`
	CurrentBet int    `json:"current_bet"`
	HasFolded  bool   `json:"has_folded"`
	IsAllIn    bool   `json:"is_all_in"`
}

// MoveSnapshot provides context about the previous action.
type MoveSnapshot struct {
	PlayerID uint   `json:"player_id"`
	Action   string `json:"action"`
	Amount   int    `json:"amount"`
	Stage    Stage  `json:"stage"`
	Reason   string `json:"reason,omitempty"`
}
