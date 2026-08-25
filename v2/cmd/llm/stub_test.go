package main

import (
	"context"
	"testing"
)

// TestStubProvider_Deterministic proves the same seed produces the same
// decision sequence. This is the property that lets us replay games and
// trust our test fixtures.
func TestStubProvider_Deterministic(t *testing.T) {
	view := StateView{
		Turn:        1,
		CurrentTurn: 0,
		You: SideView{
			Hand: []CardView{
				{Key: "farmer"}, {Key: "knight"}, {Key: "farmer"}, {Key: "knight"},
			},
			MaxPlays:  3,
			PlaysUsed: 0,
		},
	}

	a := NewStubProvider(42)
	b := NewStubProvider(42)

	for i := 0; i < 20; i++ {
		da, _ := a.Decide(context.Background(), view)
		db, _ := b.Decide(context.Background(), view)
		if da.Type != db.Type || da.Payload["hand_index"] != db.Payload["hand_index"] {
			t.Fatalf("decisions diverged at i=%d: a=%+v b=%+v", i, da, db)
		}
	}
}

// TestStubProvider_DifferentSeeds_Diverge proves different seeds produce
// different traces (sanity check that the RNG isn't being misused).
func TestStubProvider_DifferentSeeds_Diverge(t *testing.T) {
	view := StateView{
		Turn:        1,
		CurrentTurn: 0,
		You: SideView{
			Hand:     []CardView{{Key: "farmer"}, {Key: "knight"}, {Key: "farmer"}},
			MaxPlays: 3,
		},
	}

	a := NewStubProvider(1)
	b := NewStubProvider(2)

	diverged := false
	for i := 0; i < 10; i++ {
		da, _ := a.Decide(context.Background(), view)
		db, _ := b.Decide(context.Background(), view)
		if da.Type != db.Type || da.Payload["hand_index"] != db.Payload["hand_index"] {
			diverged = true
			break
		}
	}
	if !diverged {
		t.Error("expected different seeds to produce different traces")
	}
}

// TestStubProvider_EmptyHand_OnlyEndTurn proves the provider handles the
// edge case where the player has no hand cards: only "turn_end" is legal.
func TestStubProvider_EmptyHand_OnlyEndTurn(t *testing.T) {
	p := NewStubProvider(42)
	view := StateView{
		Turn:        1,
		CurrentTurn: 0,
		You:         SideView{Hand: []CardView{}, MaxPlays: 3},
	}

	for i := 0; i < 20; i++ {
		d, err := p.Decide(context.Background(), view)
		if err != nil {
			t.Fatalf("decide: %v", err)
		}
		if d.Type != "turn_end" {
			t.Errorf("expected turn_end with empty hand, got %s", d.Type)
		}
	}
}

// TestStubProvider_GameOver_OnlyEndTurn covers the post-game state.
func TestStubProvider_GameOver_OnlyEndTurn(t *testing.T) {
	p := NewStubProvider(42)
	view := StateView{
		Phase:       "game_over",
		CurrentTurn: 0,
	}

	d, err := p.Decide(context.Background(), view)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if d.Type != "turn_end" {
		t.Errorf("expected turn_end after game over, got %s", d.Type)
	}
}