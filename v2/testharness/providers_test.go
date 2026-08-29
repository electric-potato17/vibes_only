package testharness

import (
	"context"
	"testing"
)

func TestNewStubProvider(t *testing.T) {
	p := NewStubProvider(42)
	if p == nil {
		t.Fatal("NewStubProvider returned nil")
	}
	if p.seed != 42 {
		t.Errorf("seed not set correctly")
	}
	if p.Rng == nil {
		t.Error("Rng not initialized")
	}
}

func TestStubProvider_Deterministic(t *testing.T) {
	ctx := context.Background()
	p1 := NewStubProvider(42)
	p2 := NewStubProvider(42)

	view := StateView{
		Turn:        1,
		Phase:       "planning",
		CurrentTurn: 0,
		You: SideView{
			Hand:      []CardView{{Key: "farmer", Duration: 3}, {Key: "knight", Duration: 2}},
			PlaysUsed: 0,
			MaxPlays:  3,
		},
	}

	d1, err := p1.Decide(ctx, view)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	d2, err := p2.Decide(ctx, view)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}

	if d1.Type != d2.Type {
		t.Errorf("decisions differ: p1=%s, p2=%s", d1.Type, d2.Type)
	}
	if d1.Payload["hand_index"] != d2.Payload["hand_index"] {
		t.Errorf("hand_index differs: p1=%v, p2=%v", d1.Payload["hand_index"], d2.Payload["hand_index"])
	}
}

func TestStubProvider_DifferentSeeds_Diverge(t *testing.T) {
	ctx := context.Background()
	p1 := NewStubProvider(1)
	p2 := NewStubProvider(999)

	view := StateView{
		Turn:        1,
		Phase:       "planning",
		CurrentTurn: 0,
		You: SideView{
			Hand:      []CardView{{Key: "farmer", Duration: 3}, {Key: "knight", Duration: 2}},
			PlaysUsed: 0,
			MaxPlays:  3,
		},
	}

	d1, _ := p1.Decide(ctx, view)
	d2, _ := p2.Decide(ctx, view)

	if d1.Type == d2.Type && d1.Payload["hand_index"] == d2.Payload["hand_index"] {
		t.Logf("Warning: different seeds produced same decision (can happen by chance)")
	}
}

func TestStubProvider_GameOver_OnlyEndTurn(t *testing.T) {
	ctx := context.Background()
	p := NewStubProvider(42)

	view := StateView{
		Phase:       "game_over",
		CurrentTurn: 0,
	}

	d, err := p.Decide(ctx, view)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if d.Type != "end_turn" {
		t.Errorf("expected turn_end, got %s", d.Type)
	}
}

func TestStubProvider_EmptyHand_OnlyEndTurn(t *testing.T) {
	ctx := context.Background()
	p := NewStubProvider(42)

	view := StateView{
		Phase:       "planning",
		CurrentTurn: 0,
		You: SideView{
			Hand:      []CardView{},
			PlaysUsed: 0,
			MaxPlays:  3,
		},
	}

	d, err := p.Decide(ctx, view)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if d.Type != "end_turn" {
		t.Errorf("expected turn_end with empty hand, got %s", d.Type)
	}
}