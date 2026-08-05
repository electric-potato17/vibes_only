package game

import (
	"fmt"
)

// Phase represents the current phase of the game.
type Phase string

const (
	PhasePlanning  Phase = "planning"
	PhaseExecuting Phase = "executing"
	PhaseGameOver  Phase = "game_over"
)

// GameState is the full state of a game at a point in time.
// It is derived by replaying the action log from the initial state.
// It is never persisted — only the action log is.
type GameState struct {
	Phase         Phase        `json:"phase"`
	Turn          int          `json:"turn"`
	CurrentTurn   int          `json:"current_turn"` // which player (0 or 1) can act
	Player        [2]SideState `json:"player"`
	DeckRemaining int          `json:"deck_remaining"`
	DeckTotal     int          `json:"deck_total"`
	Deck          *Deck        `json:"-"`
	Winner        int          `json:"winner"` // -1 = none, 0 or 1 = winner index
	seed          int64        // shuffle seed, for deterministic replay
	drawSeq       int          // monotonically increasing, for deterministic card IDs
}

// SideState holds one player's game state.
type SideState struct {
	Hand        []CardInstance `json:"hand"`
	Board       []CardInstance `json:"board"`
	AttackTotal int            `json:"attack_total"`
	PlaysUsed   int            `json:"plays_used"`
	MaxPlays    int            `json:"max_plays"`
}

// DefaultDeck is the starting deck for a simple game.
// TODO: loaded from player's deck in DB.
var DefaultDeck = []string{
	"farmer", "farmer", "farmer", "farmer", "farmer",
	"knight", "knight", "knight", "knight", "knight",
	"farmer", "farmer", "farmer", "farmer", "farmer",
	"knight", "knight", "knight", "knight", "knight",
}

// NewGame creates the initial game state.
// Uses a fixed seed for the deck shuffle so replay is deterministic.
// In production, the seed is derived from the game ID.
func NewGame() *GameState {
	return NewGameWithSeed(42)
}

// NewGameWithSeed creates a game with a specific shuffle seed.
func NewGameWithSeed(seed int64) *GameState {
	gs := &GameState{
		Phase:       PhasePlanning,
		Turn:        1,
		CurrentTurn: 0, // player 0 goes first
		Deck:        NewDeck(DefaultDeck),
		Winner:      -1,
		seed:        seed,
	}
	gs.Deck.Shuffle(seed)

	for i := range gs.Player {
		gs.Player[i] = SideState{
			Hand:     make([]CardInstance, 0),
			Board:    make([]CardInstance, 0),
			MaxPlays: 3,
		}
	}

	// Draw starting hands
	for i := range gs.Player {
		for j := 0; j < startingHand; j++ {
			gs.drawCard(i)
		}
	}

	return gs
}

// Clone returns a deep copy of the game state.
func (gs *GameState) Clone() *GameState {
	c := &GameState{
		Phase:         gs.Phase,
		Turn:          gs.Turn,
		CurrentTurn:   gs.CurrentTurn,
		Deck:          gs.Deck.Clone(),
		DeckRemaining: gs.Deck.Remaining(),
		DeckTotal:     gs.Deck.Total(),
		Winner:        gs.Winner,
		seed:          gs.seed,
		drawSeq:       gs.drawSeq,
	}

	for i := range gs.Player {
		c.Player[i] = SideState{
			Hand:        cloneCards(gs.Player[i].Hand),
			Board:       cloneCards(gs.Player[i].Board),
			AttackTotal: gs.Player[i].AttackTotal,
			PlaysUsed:   gs.Player[i].PlaysUsed,
			MaxPlays:    gs.Player[i].MaxPlays,
		}
	}

	return c
}

func cloneCards(in []CardInstance) []CardInstance {
	out := make([]CardInstance, len(in))
	copy(out, in)
	return out
}

// drawCard draws one card from the deck into a player's hand.
func (gs *GameState) drawCard(playerIdx int) bool {
	const maxHandSize = 10
	if len(gs.Player[playerIdx].Hand) >= maxHandSize {
		return false
	}
	key, ok := gs.Deck.Draw()
	if !ok {
		return false
	}
	card := CardInstance{
		ID:       gs.nextCardID(playerIdx),
		Key:      key,
		Duration: GetTemplate(key).Duration,
	}
	gs.Player[playerIdx].Hand = append(gs.Player[playerIdx].Hand, card)
	return true
}

// nextCardID generates a deterministic card ID. Same seed + same draw sequence
// always produces the same IDs. This makes replay truly deterministic.
func (gs *GameState) nextCardID(playerIdx int) string {
	gs.drawSeq++
	return fmt.Sprintf("c-%d-%d", gs.drawSeq, playerIdx)
}

// DrawCards draws n cards for a player.
func (gs *GameState) DrawCards(playerIdx, n int) int {
	drawn := 0
	for i := 0; i < n; i++ {
		if !gs.drawCard(playerIdx) {
			break
		}
		drawn++
	}
	return drawn
}

// ResetPlays resets play counters for a new turn.
func (gs *GameState) ResetPlays() {
	for i := range gs.Player {
		gs.Player[i].PlaysUsed = 0
	}
}

// FlipTurn switches CurrentTurn to the other player.
func (gs *GameState) FlipTurn() {
	gs.CurrentTurn = 1 - gs.CurrentTurn
}

// Summary returns a compact string for debugging.
func (gs *GameState) Summary() string {
	return fmt.Sprintf(
		"Turn %d | %s | P0: hand=%d board=%d atk=%d | P1: hand=%d board=%d atk=%d | Deck: %d",
		gs.Turn, gs.Phase,
		len(gs.Player[0].Hand), len(gs.Player[0].Board), gs.Player[0].AttackTotal,
		len(gs.Player[1].Hand), len(gs.Player[1].Board), gs.Player[1].AttackTotal,
		gs.Deck.Remaining(),
	)
}