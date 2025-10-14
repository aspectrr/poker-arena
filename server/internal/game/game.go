package game

import (
	"context"
	"errors"
	"fmt"
	"time"

	"pokerarena/internal/llm"
)

const DefaultTurnDuration = 20 * time.Second

// PokerGame orchestrates a single hand of Texas Hold'em.
type PokerGame struct {
	ID                 uint
	Players            []*Player
	Deck               []Card
	CommunityCards     []Card
	Pot                int
	Stage              Stage
	DealerIndex        int
	CurrentPlayerIndex int
	stageStartingIndex int
	lastAggressorIndex int
	actedThisRound     map[uint]bool
	MinRaise           int
	CurrentBet         int
	BigBlind           int
	SmallBlind         int
	Moves              []MoveSnapshot
	LastMove           *MoveSnapshot
	Winners            []*Player
	Completed          bool
	TurnStart          time.Time
	TurnDeadline       time.Time
	TurnDuration       time.Duration
}

// NewPokerGame constructs a poker game with the supplied players.
func NewPokerGame(id uint, players []*Player, bigBlind int) (*PokerGame, error) {
	if len(players) < 2 {
		return nil, errors.New("poker game requires at least two players")
	}
	if bigBlind <= 0 {
		bigBlind = 20
	}
	smallBlind := bigBlind / 2
	if smallBlind == 0 {
		smallBlind = 10
	}
	return &PokerGame{
		ID:                 id,
		Players:            players,
		BigBlind:           bigBlind,
		SmallBlind:         smallBlind,
		DealerIndex:        0,
		stageStartingIndex: 0,
	}, nil
}

// Start initializes deck, hands, and blinds.
func (g *PokerGame) Start() {
	g.Completed = false
	g.Pot = 0
	g.Stage = StagePreFlop
	g.Deck = NewDeck()
	g.CommunityCards = make([]Card, 0, 5)
	g.MinRaise = g.BigBlind
	g.CurrentBet = 0
	g.Moves = nil
	g.LastMove = nil
	g.Winners = nil
	g.actedThisRound = map[uint]bool{}

	for _, p := range g.Players {
		p.Hand = make([]Card, 0, 2)
		p.CurrentBet = 0
		p.HasFolded = false
		p.IsAllIn = false
	}

	g.dealHoleCards()
	g.postBlinds()
	g.prepareForNextTurn()
}

// Step performs the next actionable move in the game, prompting an LLM if needed.
func (g *PokerGame) Step(ctx context.Context) (*MoveSnapshot, error) {
	if g.Completed {
		return nil, errors.New("game already completed")
	}
	if g.Stage == "" {
		g.Start()
	}

	// Ensure we have someone to act.
	if g.activePlayersRemaining() <= 1 {
		g.completeWithRemaining()
		return g.LastMove, nil
	}

	player, err := g.currentPlayer()
	if err != nil {
		return nil, err
	}
	if player.HasFolded || player.IsAllIn || player.Chips == 0 {
		g.advanceToNextPlayer()
		return g.Step(ctx)
	}

	state := g.buildState(player)
	decision, err := player.DecideAction(ctx, state)
	if err != nil {
		return nil, err
	}

	move, err := g.applyDecision(player, decision)
	if err != nil {
		return nil, err
	}

	g.LastMove = move
	g.Moves = append(g.Moves, *move)
	g.actedThisRound[player.ID()] = true

	if g.activePlayersRemaining() <= 1 {
		g.completeWithRemaining()
		return move, nil
	}

	nextIdx := g.nextActivePlayerIndex(g.CurrentPlayerIndex)

	if g.shouldAdvanceStage(nextIdx) {
		if err := g.advanceStage(); err != nil {
			return move, err
		}
	} else {
		g.CurrentPlayerIndex = nextIdx
	}

	if !g.Completed {
		g.prepareForNextTurn()
	}

	return move, nil
}

func (g *PokerGame) currentPlayer() (*Player, error) {
	if g.CurrentPlayerIndex < 0 || g.CurrentPlayerIndex >= len(g.Players) {
		return nil, fmt.Errorf("invalid current player index: %d", g.CurrentPlayerIndex)
	}
	return g.Players[g.CurrentPlayerIndex], nil
}

func (g *PokerGame) advanceToNextPlayer() {
	g.CurrentPlayerIndex = g.nextActivePlayerIndex(g.CurrentPlayerIndex)
}

func (g *PokerGame) nextActivePlayerIndex(start int) int {
	count := len(g.Players)
	for i := 1; i <= count; i++ {
		idx := (start + i) % count
		p := g.Players[idx]
		if !p.HasFolded && !p.IsAllIn && p.Chips > 0 {
			return idx
		}
	}
	// If all remaining players are all-in or folded, just return start to avoid loops.
	return start
}

func (g *PokerGame) activePlayersRemaining() int {
	total := 0
	for _, p := range g.Players {
		if !p.HasFolded {
			total++
		}
	}
	return total
}

func (g *PokerGame) buildState(player *Player) GameState {
	snapshots := make([]PlayerSnapshot, 0, len(g.Players))
	for _, p := range g.Players {
		snapshots = append(snapshots, PlayerSnapshot{
			ID:         p.ID(),
			Name:       p.Name(),
			Chips:      p.Chips,
			CurrentBet: p.CurrentBet,
			HasFolded:  p.HasFolded,
			IsAllIn:    p.IsAllIn,
		})
	}
	state := GameState{
		GameID:         g.ID,
		Stage:          g.Stage,
		CommunityCards: append([]Card{}, g.CommunityCards...),
		Pot:            g.Pot,
		MinimumRaise:   g.MinRaise,
		CurrentBet:     g.CurrentBet,
		Players:        snapshots,
		ActivePlayerID: player.ID(),
		PlayerHand:     append([]Card{}, player.Hand...),
		TurnDeadline:   g.TurnDeadline,
	}
	if g.LastMove != nil {
		state.LastMove = g.LastMove
	}
	return state
}

func (g *PokerGame) applyDecision(player *Player, decision *llm.DecisionResponse) (*MoveSnapshot, error) {
	idx := g.CurrentPlayerIndex
	contribution := 0
	switch decision.Action {
	case "fold":
		player.HasFolded = true
	case "call":
		callAmount := g.CurrentBet - player.CurrentBet
		if callAmount < 0 {
			callAmount = 0
		}
		contribution = g.commitChips(player, callAmount)
		if contribution < callAmount && player.Chips == 0 {
			player.IsAllIn = true
		}
	case "raise":
		callAmount := g.CurrentBet - player.CurrentBet
		if callAmount < 0 {
			callAmount = 0
		}
		raiseAmount := decision.Amount
		if raiseAmount < g.MinRaise && player.Chips > callAmount+raiseAmount {
			return nil, fmt.Errorf("raise amount %d smaller than minimum %d", raiseAmount, g.MinRaise)
		}
		total := callAmount + raiseAmount
		contribution = g.commitChips(player, total)
		if contribution < total {
			player.IsAllIn = true
		}
		if player.CurrentBet > g.CurrentBet {
			diff := player.CurrentBet - g.CurrentBet
			if diff > g.MinRaise {
				g.MinRaise = diff
			}
			g.CurrentBet = player.CurrentBet
			g.lastAggressorIndex = idx
			g.actedThisRound = map[uint]bool{player.ID(): true}
		}
	default:
		return nil, fmt.Errorf("unsupported action %q", decision.Action)
	}

	move := &MoveSnapshot{
		PlayerID: player.ID(),
		Action:   decision.Action,
		Amount:   contribution,
		Stage:    g.Stage,
		Reason:   decision.Reason,
	}

	if player.Chips == 0 && !player.HasFolded {
		player.IsAllIn = true
	}

	return move, nil
}

func (g *PokerGame) commitChips(player *Player, amount int) int {
	if amount <= 0 {
		return 0
	}
	if amount > player.Chips {
		amount = player.Chips
	}
	player.Chips -= amount
	player.CurrentBet += amount
	g.Pot += amount
	if player.Chips == 0 {
		player.IsAllIn = true
	}
	return amount
}

func (g *PokerGame) shouldAdvanceStage(nextIdx int) bool {
	allEqual := g.allBetsEqualOrAllIn()
	if g.Stage == StagePreFlop && g.lastAggressorIndex == -1 {
		// During blinds round there is always an aggressor (big blind)
		g.lastAggressorIndex = g.bigBlindIndex()
	}
	if g.lastAggressorIndex == -1 {
		// No raises yet, advance once everyone has acted.
		return allEqual && g.everyActivePlayerActed()
	}
	return allEqual && nextIdx == g.lastAggressorIndex
}

func (g *PokerGame) everyActivePlayerActed() bool {
	for _, p := range g.Players {
		if p.HasFolded || p.IsAllIn {
			continue
		}
		if !g.actedThisRound[p.ID()] {
			return false
		}
	}
	return true
}

func (g *PokerGame) allBetsEqualOrAllIn() bool {
	target := g.CurrentBet
	for _, p := range g.Players {
		if p.HasFolded {
			continue
		}
		if p.IsAllIn {
			continue
		}
		if p.CurrentBet != target {
			return false
		}
	}
	return true
}

func (g *PokerGame) advanceStage() error {
	g.resetBets()
	g.actedThisRound = map[uint]bool{}
	g.lastAggressorIndex = -1
	g.CurrentBet = 0
	g.MinRaise = g.BigBlind

	switch g.Stage {
	case StagePreFlop:
		g.Stage = StageFlop
		g.CommunityCards = append(g.CommunityCards, g.drawCard(), g.drawCard(), g.drawCard())
	case StageFlop:
		g.Stage = StageTurn
		g.CommunityCards = append(g.CommunityCards, g.drawCard())
	case StageTurn:
		g.Stage = StageRiver
		g.CommunityCards = append(g.CommunityCards, g.drawCard())
	case StageRiver:
		g.Stage = StageShowdown
		g.resolveShowdown()
		return nil
	case StageShowdown:
		return errors.New("game already at showdown")
	default:
		return fmt.Errorf("unsupported stage %s", g.Stage)
	}

	firstToAct := g.leftOfDealer()
	g.CurrentPlayerIndex = firstToAct
	g.stageStartingIndex = firstToAct
	return nil
}

func (g *PokerGame) resetBets() {
	for _, p := range g.Players {
		p.CurrentBet = 0
	}
}

func (g *PokerGame) drawCard() Card {
	top := g.Deck[0]
	g.Deck = g.Deck[1:]
	return top
}

func (g *PokerGame) dealHoleCards() {
	for i := 0; i < 2; i++ {
		for _, p := range g.Players {
			p.Hand = append(p.Hand, g.drawCard())
		}
	}
}

func (g *PokerGame) postBlinds() {
	sbIdx := g.leftOfDealer()
	bbIdx := g.nextActivePlayerIndex(sbIdx)
	sbAmount := g.SmallBlind
	if sbAmount > g.Players[sbIdx].Chips {
		sbAmount = g.Players[sbIdx].Chips
	}
	g.commitChips(g.Players[sbIdx], sbAmount)

	bbAmount := g.BigBlind
	if bbAmount > g.Players[bbIdx].Chips {
		bbAmount = g.Players[bbIdx].Chips
	}
	g.commitChips(g.Players[bbIdx], bbAmount)
	g.CurrentBet = g.Players[bbIdx].CurrentBet
	g.lastAggressorIndex = bbIdx
	g.CurrentPlayerIndex = g.nextActivePlayerIndex(bbIdx)
	g.stageStartingIndex = g.CurrentPlayerIndex
}

func (g *PokerGame) leftOfDealer() int {
	return g.nextActivePlayerIndex(g.DealerIndex)
}

func (g *PokerGame) bigBlindIndex() int {
	return g.nextActivePlayerIndex(g.leftOfDealer())
}

func (g *PokerGame) resolveShowdown() {
	type playerRank struct {
		player *Player
		rank   HandRank
	}
	results := []playerRank{}
	for _, p := range g.Players {
		if p.HasFolded {
			continue
		}
		allCards := append([]Card{}, p.Hand...)
		allCards = append(allCards, g.CommunityCards...)
		rank := BestHand(allCards)
		results = append(results, playerRank{player: p, rank: rank})
	}
	if len(results) == 0 {
		g.Completed = true
		return
	}

	bestRank := results[0].rank
	winners := []*Player{results[0].player}
	for i := 1; i < len(results); i++ {
		comp := results[i].rank.Compare(bestRank)
		if comp > 0 {
			bestRank = results[i].rank
			winners = []*Player{results[i].player}
		} else if comp == 0 {
			winners = append(winners, results[i].player)
		}
	}
	g.awardPot(winners)
	g.Stage = StageShowdown
	g.Completed = true
}

func (g *PokerGame) completeWithRemaining() {
	if g.Completed {
		return
	}
	var winner *Player
	for _, p := range g.Players {
		if !p.HasFolded {
			winner = p
			break
		}
	}
	if winner == nil {
		g.Completed = true
		return
	}
	g.awardPot([]*Player{winner})
	g.Stage = StageShowdown
	g.Completed = true
	g.TurnDeadline = time.Time{}
	g.TurnStart = time.Time{}
}

func (g *PokerGame) awardPot(winners []*Player) {
	if len(winners) == 0 {
		return
	}
	share := g.Pot / len(winners)
	remainder := g.Pot % len(winners)
	for i, w := range winners {
		payout := share
		if i == 0 {
			payout += remainder
		}
		w.Chips += payout
	}
	g.Winners = winners
	g.Pot = 0
	g.TurnDeadline = time.Time{}
	g.TurnStart = time.Time{}
}

func (g *PokerGame) prepareForNextTurn() {
	if g.TurnDuration == 0 {
		g.TurnDuration = DefaultTurnDuration
	}
	now := time.Now()
	g.TurnStart = now
	g.TurnDeadline = now.Add(g.TurnDuration)
}

// ActivePlayerID returns the ID of the current player to act.
func (g *PokerGame) ActivePlayerID() uint {
	player, err := g.currentPlayer()
	if err != nil {
		return 0
	}
	return player.ID()
}

// EnsureTurnWindow guarantees a valid deadline is set for the active player.
func (g *PokerGame) EnsureTurnWindow() {
	if g.Completed {
		return
	}
	if g.TurnDuration == 0 {
		g.TurnDuration = DefaultTurnDuration
	}
	if g.TurnDeadline.IsZero() || time.Now().After(g.TurnDeadline) {
		g.prepareForNextTurn()
	}
}
