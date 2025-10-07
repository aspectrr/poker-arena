package model

import (
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Player represents an AI agent capable of playing poker via LLM reasoning.
type Player struct {
	gorm.Model
	Name          string `gorm:"size:100;not null" json:"name"`
	ModelName     string `gorm:"size:150;not null" json:"model_name"`
	StartingChips int    `gorm:"not null" json:"starting_chips"`
	Games         []Game `gorm:"many2many:game_players;" json:"-"`
	Moves         []Move `json:"-"`
}

// Game captures the persisted state for a single poker table.
type Game struct {
	gorm.Model
	ExternalID    string         `gorm:"uniqueIndex;size:64" json:"external_id"`
	Status        string         `gorm:"size:32;not null" json:"status"`
	TournamentID  *uint          `json:"tournament_id,omitempty"`
	Tournament    *Tournament    `json:"-"`
	StateSnapshot datatypes.JSON `json:"state_snapshot,omitempty"`
	HandHistory   datatypes.JSON `json:"hand_history,omitempty"`
	Pot           int            `json:"pot"`
	BigBlind      int            `json:"big_blind"`
	Players       []Player       `gorm:"many2many:game_players;" json:"players"`
	Moves         []Move         `json:"-"`
}

// Move records individual betting decisions.
type Move struct {
	gorm.Model
	GameID    uint   `json:"game_id"`
	Game      Game   `json:"-"`
	PlayerID  uint   `json:"player_id"`
	Player    Player `json:"-"`
	Action    string `gorm:"size:16;not null" json:"action"` // fold, call, raise
	Amount    int    `json:"amount"`
	Stage     string `gorm:"size:16;not null" json:"stage"` // preflop, flop, turn, river, showdown
	Reasoning string `gorm:"type:text" json:"reasoning"`
}

// Tournament groups games and aggregates results.
type Tournament struct {
	gorm.Model
	Name        string `gorm:"size:120;not null" json:"name"`
	Description string `gorm:"size:255" json:"description"`
	Games       []Game `json:"-"`
}
