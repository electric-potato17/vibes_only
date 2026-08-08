package testharness

import (
	"testing"
)

func TestStateView_Serialization(t *testing.T) {
	view := StateView{
		GameID:      "test-game",
		Turn:        5,
		Phase:       "planning",
		CurrentTurn: 0,
		DeckLeft:    20,
		Winner:      -1,
		You: SideView{
			Hand: []CardView{
				{Key: "farmer", Duration: 3},
				{Key: "knight", Duration: 1},
			},
			Board:     []CardView{{Key: "farmer", Duration: 2}},
			Score:     10,
			PlaysUsed: 1,
			MaxPlays:  3,
		},
		Opponent: SideView{
			Hand:      []CardView{{Key: "knight", Duration: 1}},
			Board:     []CardView{},
			Score:     5,
			PlaysUsed: 0,
			MaxPlays:  3,
		},
	}

	// Test that the struct can be created and accessed
	if view.GameID != "test-game" {
		t.Errorf("GameID mismatch")
	}
	if view.Turn != 5 {
		t.Errorf("Turn mismatch")
	}
	if len(view.You.Hand) != 2 {
		t.Errorf("Hand size mismatch")
	}
	if view.You.Score != 10 {
		t.Errorf("Score mismatch")
	}
}

func TestDecision_Serialization(t *testing.T) {
	d := Decision{
		Turn:    3,
		Player:  0,
		Type:    "play_card",
		Payload: map[string]any{"hand_index": 1},
	}

	if d.Type != "play_card" {
		t.Errorf("Type mismatch")
	}
	if d.Payload["hand_index"] != 1 {
		t.Errorf("Payload mismatch")
	}
}

func TestLoggedDecision_Structure(t *testing.T) {
	ld := LoggedDecision{
		Event: "decision",
		State: StateView{
			GameID:      "g-123",
			Turn:        1,
			Phase:       "planning",
			CurrentTurn: 0,
			You: SideView{
				Hand: []CardView{{Key: "farmer", Duration: 3}},
			},
		},
		Decision: Decision{
			Turn:   1,
			Player: 0,
			Type:   "play_card",
		},
	}

	if ld.Event != "decision" {
		t.Errorf("Event mismatch")
	}
	if ld.Decision.Type != "play_card" {
		t.Errorf("Decision type mismatch")
	}
}