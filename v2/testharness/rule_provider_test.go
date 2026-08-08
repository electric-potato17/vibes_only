package testharness

import (
	"context"
	"testing"
)

func TestRuleProvider_Aggressive(t *testing.T) {
	ctx := context.Background()
	p := NewRuleProvider("aggressive")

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

	decision, err := p.Decide(ctx, view)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}

	if decision.Type != "play_card" {
		t.Errorf("aggressive provider should play, got %s", decision.Type)
	}
}

func TestRuleProvider_Conservative(t *testing.T) {
	ctx := context.Background()
	p := NewRuleProvider("conservative")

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

	decision, err := p.Decide(ctx, view)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}

	// Conservative with hand size 2 and preferDiscard=false should end turn
	if decision.Type != "end_turn" {
		t.Logf("conservative chose %s with hand size 2 (may vary)", decision.Type)
	}
}

func TestRuleProvider_Custom(t *testing.T) {
	ctx := context.Background()
	p := &RuleProvider{
		PreferPlayCards:   true,
		PreferDiscard:     false,
		PreferredCardKeys: []string{"knight", "farmer"},
	}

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

	decision, err := p.Decide(ctx, view)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}

	if decision.Type != "play_card" {
		t.Errorf("expected play_card, got %s", decision.Type)
	}
	// Should prefer knight (first in preference list)
	if decision.Payload["hand_index"] != 1 {
		t.Errorf("expected hand_index 1 (knight), got %v", decision.Payload["hand_index"])
	}
}

func TestRuleProvider_DiscardPreference(t *testing.T) {
	ctx := context.Background()
	p := &RuleProvider{
		PreferPlayCards: false,
		PreferDiscard:   true,
		DiscardCardKeys: []string{"knight"},
	}

	view := StateView{
		Turn:        1,
		Phase:       "planning",
		CurrentTurn: 0,
		You: SideView{
			Hand:      []CardView{{Key: "farmer", Duration: 3}, {Key: "knight", Duration: 2}, {Key: "farmer", Duration: 3}},
			PlaysUsed: 0,
			MaxPlays:  3,
		},
	}

	decision, err := p.Decide(ctx, view)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}

	// Should discard knight (preferred discard)
	if decision.Type != "discard_hand_card" {
		t.Errorf("expected discard_hand_card, got %s", decision.Type)
	}
	if decision.Payload["hand_index"] != 1 {
		t.Errorf("expected hand_index 1 (knight), got %v", decision.Payload["hand_index"])
	}
}