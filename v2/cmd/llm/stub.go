package main

import (
	"context"
)

// StubProvider is a deterministic decision provider that picks actions using
// a seeded xorshift64 RNG. Same seed → same game trace. This is the default
// for tests and CI; real LLM providers can be plugged in by satisfying the
// DecisionProvider interface.
//
// Action distribution:
//   - 30% discard a random hand card (if hand > 2)
//   - 40% play 1-5 cards from hand (if hand > 0)
//   - 30% end turn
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

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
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
		return Decision{Turn: turn, Player: player, Type: "end_turn"}, nil
	}
}

// xorShift64 is a tiny deterministic RNG. Same shape as in engine_test.go —
// kept here so this package has zero deps on the game package's test code.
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