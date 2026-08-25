// Package testharness provides built-in decision providers for testing.
package testharness

import (
	"context"
	"sync"
)

// xorShift64 is a tiny deterministic RNG.
type xorShift64 struct {
	state uint64
}

func newXorShift64(seed uint64) *xorShift64 {
	if seed == 0 {
		seed = 1
	}
	return &xorShift64{state: seed}
}

func (x *xorShift64) next() uint64 {
	x.state ^= x.state << 13
	x.state ^= x.state >> 7
	x.state ^= x.state << 17
	if x.state == 0 {
		x.state = 1
	}
	return x.state
}

func (x *xorShift64) intn(n int) int {
	if n <= 0 {
		return 0
	}
	return int(x.next() % uint64(n))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// StubProvider is a deterministic decision provider that picks actions using
// a seeded xorshift64 RNG. Same seed -> same game trace.
// This is the default for tests and CI.
type StubProvider struct {
	mu   sync.Mutex
	seed uint64
	rng  *xorShift64
}

func NewStubProvider(seed uint64) *StubProvider {
	return &StubProvider{
		seed: seed,
		rng:  newXorShift64(seed),
	}
}

func (s *StubProvider) Decide(ctx context.Context, view StateView) (Decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	you := view.You
	turn := view.Turn
	player := view.CurrentTurn

	// Always end turn if game is over (defensive).
	if view.Phase == "game_over" {
		return Decision{Turn: turn, Player: player, Type: "turn_end"}, nil
	}

	roll := s.rng.intn(10)
	switch {
	case roll < 3 && len(you.Hand) > 2:
		idx := s.rng.intn(len(you.Hand))
		return Decision{
			Turn:    turn,
			Player:  player,
			Type:    "before_discard",
			Payload: map[string]any{"hand_index": idx},
		}, nil
	case roll < 7 && len(you.Hand) > 0:
		// Play up to 5 cards (or all if fewer)
		numToPlay := s.rng.intn(min(5, len(you.Hand))) + 1
		indices := make([]int, numToPlay)
		for i := 0; i < numToPlay; i++ {
			indices[i] = i
		}
		return Decision{
			Turn:    turn,
			Player:  player,
			Type:    "play_hand",
			Payload: map[string]any{"hand_indices": indices},
		}, nil
	default:
		return Decision{Turn: turn, Player: player, Type: "turn_end"}, nil
	}
}

// RuleProvider is a configurable rule-based provider that follows simple
// deterministic rules. Useful for testing specific strategies.
type RuleProvider struct {
	// PreferPlayCards: if true, always play a card if possible
	// If false, always end turn if possible
	PreferPlayCards bool

	// PreferDiscard: if true, discard when hand > 2
	PreferDiscard bool

	// PreferredCardKeys: if set, prefer playing these card keys in order
	PreferredCardKeys []string

	// DiscardCardKeys: if set, prefer discarding these card keys in order
	DiscardCardKeys []string
}

func (r *RuleProvider) Decide(ctx context.Context, view StateView) (Decision, error) {
	you := view.You
	turn := view.Turn
	player := view.CurrentTurn

	if view.Phase == "game_over" {
		return Decision{Turn: turn, Player: player, Type: "turn_end"}, nil
	}

	// If hand is full-ish and we prefer discard, discard
	if r.PreferDiscard && len(you.Hand) > 2 {
		idx := r.findCardToDiscard(you)
		if idx >= 0 {
			return Decision{
				Turn:    turn,
				Player:  player,
				Type:    "before_discard",
				Payload: map[string]any{"hand_index": idx},
			}, nil
		}
	}

	// If we have cards, play up to 5
	if len(you.Hand) > 0 && r.PreferPlayCards {
		indices := r.findCardsToPlay(you)
		if len(indices) > 0 {
			return Decision{
				Turn:    turn,
				Player:  player,
				Type:    "play_hand",
				Payload: map[string]any{"hand_indices": indices},
			}, nil
		}
	}

	// Default: end turn
	return Decision{Turn: turn, Player: player, Type: "turn_end"}, nil
}

func (r *RuleProvider) findCardsToPlay(you SideView) []int {
	var indices []int
	maxPlay := min(5, len(you.Hand))

	if len(r.PreferredCardKeys) == 0 {
		// Play first N cards
		for i := 0; i < maxPlay; i++ {
			indices = append(indices, i)
		}
		return indices
	}

	// Find preferred cards in order
	for _, preferred := range r.PreferredCardKeys {
		for i, card := range you.Hand {
			if card.Key == preferred && len(indices) < maxPlay {
				indices = append(indices, i)
			}
		}
	}

	// Fill remaining slots with first available cards
	if len(indices) < maxPlay {
		for i := range you.Hand {
			if len(indices) >= maxPlay {
				break
			}
			// Check if already in indices
			found := false
			for _, idx := range indices {
				if idx == i {
					found = true
					break
				}
			}
			if !found {
				indices = append(indices, i)
			}
		}
	}

	return indices
}

func (r *RuleProvider) findCardToDiscard(you SideView) int {
	if len(r.DiscardCardKeys) == 0 {
		// Discard the last card (often least useful)
		if len(you.Hand) > 0 {
			return len(you.Hand) - 1
		}
		return -1
	}
	// Find first preferred discard card
	for _, preferred := range r.DiscardCardKeys {
		for i, card := range you.Hand {
			if card.Key == preferred {
				return i
			}
		}
	}
	// Fallback: last card
	if len(you.Hand) > 0 {
		return len(you.Hand) - 1
	}
	return -1
}

// NewRuleProvider creates a provider with common presets.
func NewRuleProvider(preset string) *RuleProvider {
	switch preset {
	case "aggressive":
		return &RuleProvider{
			PreferPlayCards:   true,
			PreferDiscard:     false,
			PreferredCardKeys: []string{"knight", "red_ally", "farmer"},
		}
	case "conservative":
		return &RuleProvider{
			PreferPlayCards:   false,
			PreferDiscard:     true,
			DiscardCardKeys:   []string{"knight"}, // keep farmers for score
		}
	case "balanced":
		return &RuleProvider{
			PreferPlayCards:   true,
			PreferDiscard:     true,
			PreferredCardKeys: []string{"farmer", "knight"},
			DiscardCardKeys:   []string{"knight"},
		}
	default:
		return &RuleProvider{
			PreferPlayCards: true,
			PreferDiscard:   true,
		}
	}
}
// ─── TempoProvider ───────────────────────────────────────────────────────────────
// TempoProvider prefers low-duration, high-score cards. Plays knights aggressively,
// discards when hand > 3 to keep hand size manageable.
type TempoProvider struct {
	mu  sync.Mutex
	rng *xorShift64
}

func NewTempoProvider(seed uint64) *TempoProvider {
	return &TempoProvider{rng: newXorShift64(seed)}
}

func (t *TempoProvider) Decide(ctx context.Context, view StateView) (Decision, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	you := view.You
	turn := view.Turn
	player := view.CurrentTurn

	if view.Phase == "game_over" {
		return Decision{Turn: turn, Player: player, Type: "turn_end"}, nil
	}

	// Prefer knights (high score, low duration)
	var knightIdx, farmerIdx, otherIdx = -1, -1, -1
	for i, c := range you.Hand {
		switch c.Key {
		case "knight":
			knightIdx = i
		case "farmer":
			if farmerIdx == -1 {
				farmerIdx = i
			}
		default:
			if otherIdx == -1 {
				otherIdx = i
			}
		}
	}

	// Discard if hand > 3 (keep hand lean)
	if len(you.Hand) > 3 {
		idx := -1
		// Discard other cards first, then farmers
		if otherIdx >= 0 {
			idx = otherIdx
		} else if farmerIdx >= 0 {
			idx = farmerIdx
		} else if knightIdx >= 0 {
			idx = knightIdx
		}
		if idx >= 0 {
			return Decision{
				Turn: turn, Player: player, Type: "before_discard",
				Payload: map[string]any{"hand_index": idx},
			}, nil
		}
	}

	// Play cards: prefer knights, then farmers, then others
	if len(you.Hand) > 0 {
		indices := make([]int, 0, min(5, len(you.Hand)))
		if knightIdx >= 0 {
			indices = append(indices, knightIdx)
		}
		if farmerIdx >= 0 {
			indices = append(indices, farmerIdx)
		}
		if otherIdx >= 0 && len(indices) < 5 {
			indices = append(indices, otherIdx)
		}
		if len(indices) > 0 {
			return Decision{
				Turn: turn, Player: player, Type: "play_hand",
				Payload: map[string]any{"hand_indices": indices},
			}, nil
		}
	}

	return Decision{Turn: turn, Player: player, Type: "turn_end"}, nil
}

// ─── ValueProvider ───────────────────────────────────────────────────────────────
// ValueProvider maximizes score per card. Prefers farmers, veteran, coach.
// Holds cards for best combo, discards knights first.
type ValueProvider struct {
	mu  sync.Mutex
	rng *xorShift64
}

func NewValueProvider(seed uint64) *ValueProvider {
	return &ValueProvider{rng: newXorShift64(seed)}
}

func (v *ValueProvider) Decide(ctx context.Context, view StateView) (Decision, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	you := view.You
	turn := view.Turn
	player := view.CurrentTurn

	if view.Phase == "game_over" {
		return Decision{Turn: turn, Player: player, Type: "turn_end"}, nil
	}

	// Score cards by value: farmer=2, knight=3, veteran=2+discard, coach=1+draw
	// Prefer: veteran > coach > farmer > knight > other
	var veteranIdx, coachIdx, farmerIdx, knightIdx, otherIdx = -1, -1, -1, -1, -1
	for i, c := range you.Hand {
		switch c.Key {
		case "veteran":
			veteranIdx = i
		case "coach":
			coachIdx = i
		case "farmer":
			farmerIdx = i
		case "knight":
			knightIdx = i
		default:
			otherIdx = i
		}
	}

	// Discard knights first (low value per card, no synergy)
	if len(you.Hand) > 2 {
		idx := -1
		if knightIdx >= 0 {
			idx = knightIdx
		} else if otherIdx >= 0 {
			idx = otherIdx
		}
		if idx >= 0 {
			return Decision{
				Turn: turn, Player: player, Type: "before_discard",
				Payload: map[string]any{"hand_index": idx},
			}, nil
		}
	}

	// Play cards: prefer veteran > coach > farmer > knight > other
	if len(you.Hand) > 0 {
		indices := make([]int, 0, min(5, len(you.Hand)))
		addIfFound := func(idx int) {
			if idx >= 0 && len(indices) < 5 {
				indices = append(indices, idx)
			}
		}
		addIfFound(veteranIdx)
		addIfFound(coachIdx)
		addIfFound(farmerIdx)
		addIfFound(knightIdx)
		addIfFound(otherIdx)
		if len(indices) > 0 {
			return Decision{
				Turn: turn, Player: player, Type: "play_hand",
				Payload: map[string]any{"hand_indices": indices},
			}, nil
		}
	}

	return Decision{Turn: turn, Player: player, Type: "turn_end"}, nil
}

// ─── CardSynergyProvider ─────────────────────────────────────────────────────────
// CardSynergyProvider detects synergy patterns. Prefers red_ally + other cards,
// salvager + discard, coach + farmer together.
type CardSynergyProvider struct {
	mu  sync.Mutex
	rng *xorShift64
}

func NewCardSynergyProvider(seed uint64) *CardSynergyProvider {
	return &CardSynergyProvider{rng: newXorShift64(seed)}
}

func (s *CardSynergyProvider) Decide(ctx context.Context, view StateView) (Decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	you := view.You
	turn := view.Turn
	player := view.CurrentTurn

	if view.Phase == "game_over" {
		return Decision{Turn: turn, Player: player, Type: "turn_end"}, nil
	}

	// Find all cards by type
	type cardSlot struct {
		idx int
		key string
	}
	var redAlly, salvager, coach, farmer, knight, other []cardSlot
	for i, c := range you.Hand {
		switch c.Key {
		case "red_ally", "red_ally_score":
			redAlly = append(redAlly, cardSlot{i, c.Key})
		case "salvager":
			salvager = append(salvager, cardSlot{i, c.Key})
		case "coach":
			coach = append(coach, cardSlot{i, c.Key})
		case "farmer":
			farmer = append(farmer, cardSlot{i, c.Key})
		case "knight":
			knight = append(knight, cardSlot{i, c.Key})
		default:
			other = append(other, cardSlot{i, c.Key})
		}
	}

	// Synergy: play red_ally alongside other cards for maximum value
	// Build hand prioritizing synergy pairs
	indices := make([]int, 0, min(5, len(you.Hand)))

	addSlots := func(slots []cardSlot) {
		for _, c := range slots {
			if len(indices) >= 5 {
				return
			}
			indices = append(indices, c.idx)
		}
	}

	// If we have red_ally, pair it with any other cards
	if len(redAlly) > 0 {
		addSlots(redAlly)
		// Add farmers next (each farmer play triggers red_ally)
		addSlots(farmer)
		addSlots(knight)
		addSlots(coach)
		addSlots(salvager)
		addSlots(other)
	} else if len(coach) > 0 && len(farmer) > 0 {
		// Coach + farmer synergy: coach draws, farmer scores
		addSlots(coach)
		addSlots(farmer)
		addSlots(knight)
		addSlots(salvager)
		addSlots(other)
	} else {
		// Default: play all cards we can
		addSlots(farmer)
		addSlots(knight)
		addSlots(coach)
		addSlots(salvager)
		addSlots(redAlly)
		addSlots(other)
	}

	if len(indices) > 0 {
		return Decision{
			Turn: turn, Player: player, Type: "play_hand",
			Payload: map[string]any{"hand_indices": indices},
		}, nil
	}

	// Fallback: if hand > 2 and no good plays, discard weakest
	if len(you.Hand) > 2 {
		var discardIdx = len(you.Hand) - 1
		for i, c := range you.Hand {
			if c.Key == "knight" {
				discardIdx = i
				break
			}
		}
		return Decision{
			Turn: turn, Player: player, Type: "before_discard",
			Payload: map[string]any{"hand_index": discardIdx},
		}, nil
	}

	return Decision{Turn: turn, Player: player, Type: "turn_end"}, nil
}
