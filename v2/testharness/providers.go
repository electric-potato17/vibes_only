// Package testharness provides built-in decision providers for testing.
package testharness

import (
	"context"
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

// StubProvider is a deterministic decision provider that picks actions using
// a seeded xorshift64 RNG. Same seed -> same game trace.
// This is the default for tests and CI.
type StubProvider struct {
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
	you := view.You
	turn := view.Turn
	player := view.CurrentTurn

	// Always end turn if game is over (defensive).
	if view.Phase == "game_over" {
		return Decision{Turn: turn, Player: player, Type: "end_turn"}, nil
	}

	roll := s.rng.intn(10)
	switch {
	case roll < 3 && len(you.Hand) > 2:
		idx := s.rng.intn(len(you.Hand))
		return Decision{
			Turn:    turn,
			Player:  player,
			Type:    "discard_hand_card",
			Payload: map[string]any{"hand_index": idx},
		}, nil
	case roll < 7 && you.PlaysUsed < you.MaxPlays && len(you.Hand) > 0:
		idx := s.rng.intn(len(you.Hand))
		return Decision{
			Turn:    turn,
			Player:  player,
			Type:    "play_card",
			Payload: map[string]any{"hand_index": idx},
		}, nil
	default:
		return Decision{Turn: turn, Player: player, Type: "end_turn"}, nil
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
		return Decision{Turn: turn, Player: player, Type: "end_turn"}, nil
	}

	// If hand is full-ish and we prefer discard, discard
	if r.PreferDiscard && len(you.Hand) > 2 {
		idx := r.findCardToDiscard(you)
		if idx >= 0 {
			return Decision{
				Turn:    turn,
				Player:  player,
				Type:    "discard_hand_card",
				Payload: map[string]any{"hand_index": idx},
			}, nil
		}
	}

	// If we have plays and cards, play a card
	if you.PlaysUsed < you.MaxPlays && len(you.Hand) > 0 && r.PreferPlayCards {
		idx := r.findCardToPlay(you)
		if idx >= 0 {
			return Decision{
				Turn:    turn,
				Player:  player,
				Type:    "play_card",
				Payload: map[string]any{"hand_index": idx},
			}, nil
		}
	}

	// Default: end turn
	return Decision{Turn: turn, Player: player, Type: "end_turn"}, nil
}

func (r *RuleProvider) findCardToPlay(you SideView) int {
	if len(r.PreferredCardKeys) == 0 {
		// Play the first playable card
		for i := range you.Hand {
			return i
		}
	}
	// Find first preferred card
	for _, preferred := range r.PreferredCardKeys {
		for i, card := range you.Hand {
			if card.Key == preferred {
				return i
			}
		}
	}
	// Fallback: first card
	if len(you.Hand) > 0 {
		return 0
	}
	return -1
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