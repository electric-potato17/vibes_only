package game

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// Phase represents the current phase of the game.
type Phase string

const (
	PhasePlanning  Phase = "planning"
	PhaseExecuting Phase = "executing"
	PhaseGameOver  Phase = "game_over"
)

// GameState is the full state of a game at a point in time.
// It is derived by replaying the EVENT LOG from the initial state.
// It is never persisted — only the event log is.
type GameState struct {
	Phase         Phase        `json:"phase"`
	Turn          int          `json:"turn"`
	CurrentTurn   int          `json:"current_turn"` // which player (0 or 1) can act
	Player        [2]SideState `json:"player"`
	DeckTotal     int          `json:"deck_total"`
	DeckRemaining int          `json:"deck_remaining"`
	Deck          *Deck        `json:"-"`
	Discard       []string     `json:"discard"` // card keys in discard pile
	Ghosts        []GhostEntry `json:"ghosts"`  // active ghost card effects
	Winner        int          `json:"winner"`  // -1 = none, 0 or 1 = winner index
	seed          int64        // shuffle seed, for deterministic replay
	rng           *XorShift64  `json:"-"` // deterministic RNG for card effects, seeded from seed
	drawSeq       int          // monotonically increasing, for deterministic card IDs
	config        GameConfig   // game rules config
	// processed is the highest event seq replayed. Lives here so replay
	// cursor is co-located with the state it tracks. JSON-skip via tag.
	processed int `json:"-"`
	// CurrentHandPlay holds the cards being played this hand (for positional effects).
	CurrentHandPlay []CardInstance `json:"-"`
	// BoardCountAtHandPlayStart is the board count when this hand play started.
	BoardCountAtHandPlayStart int `json:"-"`
}

// SideState holds one player's game state.
type SideState struct {
	Hand  []CardInstance `json:"hand"`
	Board []CardInstance `json:"board"`
	Score int            `json:"score"`
}

// DeckFromStart returns the deck keys recorded in the game_start log event.
// Old logs (created before the deck was included in the payload) fall back
// to the store's GameMeta.DeckKeys. Both replay paths use this so the log
// alone determines the deck whenever it is present — game_start + the
// user's play/discard posts are then fully self-sufficient for replay.
func DeckFromStart(events []Event, fallback []string) []string {
	for _, ev := range events {
		if ev.Type != EventGameStart {
			continue
		}
		payload, ok := ev.Payload.(map[string]any)
		if !ok {
			break
		}
		raw, ok := payload["deck"]
		if !ok {
			break
		}
		switch d := raw.(type) {
		case []string:
			if len(d) > 0 {
				return d
			}
		case []interface{}:
			out := make([]string, 0, len(d))
			for _, v := range d {
				if s, ok := v.(string); ok {
					out = append(out, s)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
		break
	}
	return fallback
}

// ─── GameState CRUD Methods (the ONLY way to mutate state) ───

// PlayHand plays multiple cards from hand sequentially (left to right).
// handIndices are the indices in the current hand to play.
// handOrder is optional: if provided, reorders hand before playing (uses card IDs).
// Each played card is moved to discard after scoring.
// Returns the cards that were played.
func (gs *GameState) PlayHand(player int, handIndices []int, handOrder []string) []CardInstance {
	// Reorder hand if handOrder provided
	if len(handOrder) > 0 {
		hand := gs.Player[player].Hand
		newHand := make([]CardInstance, len(handOrder))
		for i, idStr := range handOrder {
			for _, c := range hand {
				if c.ID == idStr {
					newHand[i] = c
					break
				}
			}
		}
		gs.Player[player].Hand = newHand
	}

	// Sort indices descending so we can remove from hand without shifting issues
	// But we need to play left-to-right, so we'll collect cards first
	var played []CardInstance
	for _, idx := range handIndices {
		if idx < 0 || idx >= len(gs.Player[player].Hand) {
			continue
		}
		card := gs.Player[player].Hand[idx]
		played = append(played, card)
	}

	// Remove from hand (from highest index to lowest to avoid shifting)
	// First, mark which cards to remove
	removeSet := make(map[int]bool)
	for _, idx := range handIndices {
		if idx >= 0 && idx < len(gs.Player[player].Hand) {
			removeSet[idx] = true
		}
	}
	newHand := make([]CardInstance, 0, len(gs.Player[player].Hand)-len(removeSet))
	for i, c := range gs.Player[player].Hand {
		if !removeSet[i] {
			newHand = append(newHand, c)
		}
	}
	gs.Player[player].Hand = newHand

	// Add to discard
	for _, c := range played {
		gs.Discard = append(gs.Discard, c.Key)
	}

	return played
}

// MoveHandToBoard moves a card from hand to board.
func (gs *GameState) MoveHandToBoard(player, handIndex int) CardInstance {
	card := gs.Player[player].Hand[handIndex]
	gs.Player[player].Hand = append(gs.Player[player].Hand[:handIndex], gs.Player[player].Hand[handIndex+1:]...)
	gs.Player[player].Board = append(gs.Player[player].Board, card)
	return card
}

// DiscardHandCard removes a card from a player's hand and adds it to the
// discard pile. Returns the discarded card.
func (gs *GameState) DiscardHandCard(player, handIndex int) CardInstance {
	card := gs.Player[player].Hand[handIndex]
	gs.Player[player].Hand = append(gs.Player[player].Hand[:handIndex], gs.Player[player].Hand[handIndex+1:]...)
	gs.Discard = append(gs.Discard, card.Key)
	return card
}

// RemoveFromBoard removes a card from board by index, returns it.
func (gs *GameState) RemoveFromBoard(player, boardIndex int) CardInstance {
	card := gs.Player[player].Board[boardIndex]
	gs.Player[player].Board = append(gs.Player[player].Board[:boardIndex], gs.Player[player].Board[boardIndex+1:]...)
	return card
}

// DrawCards draws n cards for a player. Returns number drawn.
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

// drawCard draws one card from the deck into a player's hand.
func (gs *GameState) drawCard(playerIdx int) bool {
	const maxHandSize = 15
	if len(gs.Player[playerIdx].Hand) >= maxHandSize {
		return false
	}
	key, ok := gs.Deck.Draw()
	if !ok {
		return false
	}
	// Defensive: a deck built from a player collection could contain a
	// key that hasn't been registered as a template (e.g. the API
	// received a card buy that succeeded but the template file wasn't
	// reloaded). Treat unknown templates as zero-duration rather than
	// panicking — the card still enters the hand, it just expires
	// immediately. The alternative was a process-wide crash that took
	// down the API on every draw for that player.
	tmpl := GetTemplate(key)
	dur := 0
	col := ""
	if tmpl != nil {
		dur = tmpl.Duration
		col = tmpl.Color
	}
	card := CardInstance{
		ID:       gs.nextCardID(playerIdx),
		Key:      key,
		Duration: dur,
		Color:    col,
	}
	gs.Player[playerIdx].Hand = append(gs.Player[playerIdx].Hand, card)
	gs.DeckRemaining--
	return true
}

// RebuildDeckFromDiscard reshuffles discard pile into deck.
func (gs *GameState) RebuildDeckFromDiscard() {
	gs.Deck.remaining = gs.Discard
	gs.Discard = nil
	gs.Deck.Shuffle(int64(gs.Turn))
}

// ─── Deck / ID Helpers ───

// DefaultDeck is the starting deck for a simple game.
// TODO: loaded from player's deck in DB.
var DefaultDeck = []string{
	"farmer", "farmer", "farmer", "farmer", "farmer",
	"knight", "knight", "knight", "knight", "knight",
	"farmer", "farmer", "farmer", "farmer", "farmer",
	"knight", "knight", "knight", "knight", "knight",
}

// SeedFromString hashes any string into a deterministic int64 seed.
// Same input → same output across runs and machines. Used to derive a game's
// shuffle seed from its game ID so replay always matches.
// Returns a positive int64 by using the lower 63 bits of the FNV-64a hash.
func SeedFromString(s string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return int64(h.Sum64() & 0x7FFFFFFFFFFFFFFF)
}

// NewGame creates the initial game state with default config.
// Uses a fixed seed for the deck shuffle so replay is deterministic.
// In production, the seed is derived from the game ID.
func NewGame() *GameState {
	return NewGameWithConfig(DefaultConfig())
}

// NewGameWithConfig creates a game with default deck and custom config.
func NewGameWithConfig(cfg GameConfig) *GameState {
	return NewGameWithDeckConfig(DefaultDeck, 42, cfg)
}

// NewGameWithSeed creates a game with a specific shuffle seed and default config.
func NewGameWithSeed(seed int64) *GameState {
	return NewGameWithDeckConfig(DefaultDeck, seed, DefaultConfig())
}

// NewGameWithDeck creates a game with a custom deck and default config.
// The deck is a list of card keys (e.g., ["farmer", "knight", "farmer", ...]).
// The seed determines the shuffle order. If seed == 0, a deterministic seed
// is derived from the deck keys themselves (for replay from log).
func NewGameWithDeck(deckKeys []string, seed int64) *GameState {
	return NewGameWithDeckConfig(deckKeys, seed, DefaultConfig())
}

// NewGameWithDeckConfig creates a game with custom deck and config.
func NewGameWithDeckConfig(deckKeys []string, seed int64, cfg GameConfig) *GameState {
	if seed == 0 {
		// Derive seed from deck keys for replay determinism
		seed = SeedFromString(strings.Join(deckKeys, ","))
	}
	gs := &GameState{
		Phase:       PhasePlanning,
		Turn:        1,
		CurrentTurn: 0, // player 0 goes first
		Deck:        NewDeck(deckKeys),
		Discard:     make([]string, 0),
		Ghosts:      make([]GhostEntry, 0),
		Winner:      -1,
		seed:        seed,
		processed:   -1,
		config:      cfg,
	}
	gs.Deck.Shuffle(seed)

	// Initialize deterministic RNG for card effects
	gs.rng = NewXorShift64(uint64(seed))

	for i := range gs.Player {
		gs.Player[i] = SideState{
			Hand:  make([]CardInstance, 0),
			Board: make([]CardInstance, 0),
		}
	}

	// Draw starting hands
	for i := range gs.Player {
		for j := 0; j < gs.config.StartingHand; j++ {
			gs.drawCard(i)
		}
	}

	// Initialize deck counters
	gs.DeckTotal = gs.Deck.Total()
	gs.DeckRemaining = gs.Deck.Remaining()

	return gs
}

// Clone returns a deep copy of the game state.
func (gs *GameState) Clone() *GameState {
	c := &GameState{
		Phase:         gs.Phase,
		Turn:          gs.Turn,
		CurrentTurn:   gs.CurrentTurn,
		Deck:          gs.Deck.Clone(),
		DeckTotal:     gs.Deck.Total(),
		DeckRemaining: gs.Deck.Remaining(),
		Discard:       append([]string(nil), gs.Discard...),
		Winner:        gs.Winner,
		seed:          gs.seed,
		drawSeq:       gs.drawSeq,
		processed:     gs.processed,
		config:        gs.config,
		rng:           NewXorShift64(uint64(gs.seed)),
	}

	for i := range gs.Player {
		c.Player[i] = SideState{
			Hand:  cloneCards(gs.Player[i].Hand),
			Board: cloneCards(gs.Player[i].Board),
			Score: gs.Player[i].Score,
		}
	}

	return c
}

func cloneGhosts(in []GhostEntry) []GhostEntry {
	out := make([]GhostEntry, len(in))
	copy(out, in)
	return out
}

func cloneCards(in []CardInstance) []CardInstance {
	out := make([]CardInstance, len(in))
	copy(out, in)
	return out
}

// nextCardID generates a deterministic card ID. Same seed + same draw sequence
// always produces the same IDs. This makes replay truly deterministic.
func (gs *GameState) nextCardID(playerIdx int) string {
	gs.drawSeq++
	return fmt.Sprintf("c-%d-%d", gs.drawSeq, playerIdx)
}

// Summary returns a compact string for debugging.
func (gs *GameState) Summary() string {
	return fmt.Sprintf(
		"Turn %d | %s | P0: hand=%d board=%d score=%d | P1: hand=%d board=%d score=%d | Deck: %d",
		gs.Turn, gs.Phase,
		len(gs.Player[0].Hand), len(gs.Player[0].Board), gs.Player[0].Score,
		len(gs.Player[1].Hand), len(gs.Player[1].Board), gs.Player[1].Score,
		gs.Deck.Remaining(),
	)
}
