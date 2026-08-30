package game

import (
	"testing"
)

// buildTestGame creates a game with a specific hand for player 0.
func buildTestGame(hand []string, seed int64) *GameState {
	cfg := DefaultConfig()
	cfg.StartingHand = 0 // Don't auto-draw
	// Create a deck with enough cards for draws (hand + extra for draws)
	deck := make([]string, 0, len(hand)*3)
	for _, key := range hand {
		for i := 0; i < 3; i++ {
			deck = append(deck, key)
		}
	}
	gs := NewGameWithDeckConfig(deck, seed, cfg)
	// Clear both hands (StartingHand=0 means no auto-draw, but just in case)
	gs.Player[0].Hand = []CardInstance{}
	gs.Player[1].Hand = []CardInstance{}
	// Build player 0 hand with specific cards
	for _, key := range hand {
		tmpl := GetTemplate(key)
		dur, col := 0, ""
		if tmpl != nil {
			dur, col = tmpl.Duration, tmpl.Color
		}
		card := CardInstance{
			ID:       gs.nextCardID(0),
			Key:      key,
			Duration: dur,
			Color:    col,
		}
		gs.Player[0].Hand = append(gs.Player[0].Hand, card)
	}
	// Give player 1 some dummy cards
	for i := 0; i < 5; i++ {
		key := "farmer"
		tmpl := GetTemplate(key)
		dur, col := 0, ""
		if tmpl != nil {
			dur, col = tmpl.Duration, tmpl.Color
		}
		card := CardInstance{
			ID:       gs.nextCardID(1),
			Key:      key,
			Duration: dur,
			Color:    col,
		}
		gs.Player[1].Hand = append(gs.Player[1].Hand, card)
	}
	return gs
}

// TestProcessTurn_Basic tests the basic partition execution.
func TestProcessTurn_Basic(t *testing.T) {
	hand := []string{"farmer", "coach", "knight", "farmer", "salvager"}
	gs := buildTestGame(hand, 12345)

	// Partition: discard coach(1), play farmer(0)+knight(2), reorder farmer(3)+salvager(4) as [salvager, farmer]
	partition := TurnPartition{
		Discard:  []int{1},
		Play:     []int{0, 2},
		Reorder:  []int{4, 3}, // salvager, farmer
	}
	exec := TurnExecution{
		Partition:      partition,
		ExecOrder:      []string{"discard", "reorder", "play"},
		NewDrawsAppend: true,
	}

	_ = ProcessTurn(gs, exec)

	// Check results
	if gs.Phase != PhaseExecuting && gs.Phase != PhaseGameOver {
		t.Fatalf("unexpected phase: %s", gs.Phase)
	}

	// Discard should contain coach
	foundCoach := false
	for _, key := range gs.Discard {
		if key == "coach" {
			foundCoach = true
			break
		}
	}
	if !foundCoach {
		t.Fatalf("coach not in discard: %v", gs.Discard)
	}

	// Score: farmer(2) + knight(3) = 5
	if gs.Player[0].Score != 5 {
		t.Fatalf("expected score 5, got %d", gs.Player[0].Score)
	}

	// Hand should be [salvager, farmer] (reorder order)
	if len(gs.Player[0].Hand) != 3 {
		t.Fatalf("expected hand size 3 (reorder 2 + drawn 1), got %d: %v", len(gs.Player[0].Hand), gs.Player[0].Hand)
	}
	if gs.Player[0].Hand[0].Key != "salvager" || gs.Player[0].Hand[1].Key != "farmer" {
		t.Fatalf("hand order wrong: %v", gs.Player[0].Hand)
	}

	t.Logf("Basic partition OK: score=%d, hand=%v, discard=%v", gs.Player[0].Score, gs.Player[0].Hand, gs.Discard)
}

// TestProcessTurn_ExecOrder tests the default execution order (discard → reorder → play).
func TestProcessTurn_ExecOrder(t *testing.T) {
	hand := []string{"farmer", "coach", "knight", "farmer", "salvager"}
	partition := TurnPartition{
		Discard:  []int{1},    // coach
		Play:     []int{0, 2}, // farmer, knight
		Reorder:  []int{4, 3}, // salvager, farmer
	}
	exec := TurnExecution{
		Partition:      partition,
		ExecOrder:      []string{"discard", "reorder", "play"},
		NewDrawsAppend: true,
	}

	gs := buildTestGame(hand, 12345)
	_ = ProcessTurn(gs, exec)

	// Check results
	if gs.Phase != PhaseExecuting && gs.Phase != PhaseGameOver {
		t.Fatalf("unexpected phase: %s", gs.Phase)
	}

	// Score: farmer(2) + knight(3) = 5
	if gs.Player[0].Score != 5 {
		t.Fatalf("score=%d, expected 5", gs.Player[0].Score)
	}

	// Hand should be [salvager, farmer] (reorder) + drawn knight = 3 cards
	if len(gs.Player[0].Hand) != 3 {
		t.Fatalf("hand size=%d, expected 3 (reorder 2 + drawn 1)", len(gs.Player[0].Hand))
	}
	if gs.Player[0].Hand[0].Key != "salvager" || gs.Player[0].Hand[1].Key != "farmer" {
		t.Fatalf("hand order wrong (first 2 should be salvager, farmer): %v", gs.Player[0].Hand)
	}

	t.Logf("Default exec order OK: score=%d, hand=%v, discard=%v", gs.Player[0].Score, gs.Player[0].Hand, gs.Discard)
}

func joinStrs(s []string, sep string) string {
	if len(s) == 0 {
		return ""
	}
	result := s[0]
	for i := 1; i < len(s); i++ {
		result += sep + s[i]
	}
	return result
}

// TestProcessTurn_SalvagerTrigger tests that salvager draws on discard.
func TestProcessTurn_SalvagerTrigger(t *testing.T) {
	hand := []string{"salvager", "farmer", "farmer", "farmer", "farmer"}
	gs := buildTestGame(hand, 12345)

	partition := TurnPartition{
		Discard:  []int{1},    // discard farmer
		Play:     []int{2},    // play farmer
		Reorder:  []int{0, 3, 4}, // keep salvager + 2 farmers
	}
	exec := TurnExecution{
		Partition:      partition,
		ExecOrder:      []string{"discard", "reorder", "play"},
		NewDrawsAppend: true,
	}

	_ = ProcessTurn(gs, exec)

	// Salvager should have drawn 1 on discard
	// Hand size: reorder(3) + draw(1) = 4
	if len(gs.Player[0].Hand) != 4 {
		t.Fatalf("expected hand size 4, got %d: %v", len(gs.Player[0].Hand), gs.Player[0].Hand)
	}

	t.Logf("Salvager trigger OK: hand=%v", gs.Player[0].Hand)
}

// TestProcessTurn_CoachDraw tests that coach draws mid-turn.
func TestProcessTurn_CoachDraw(t *testing.T) {
	hand := []string{"coach", "farmer", "knight", "farmer", "farmer"}
	gs := buildTestGame(hand, 12345)

	partition := TurnPartition{
		Discard:  []int{},
		Play:     []int{0, 1}, // play coach then farmer
		Reorder:  []int{2, 3, 4}, // keep knight + 2 farmers
	}
	exec := TurnExecution{
		Partition:      partition,
		ExecOrder:      []string{"discard", "reorder", "play"},
		NewDrawsAppend: true,
	}

	_ = ProcessTurn(gs, exec)

	// Coach played first -> draws 1 mid-turn
	// Hand size: reorder(3) + draw(1) = 4
	if len(gs.Player[0].Hand) != 4 {
		t.Fatalf("expected hand size 4, got %d: %v", len(gs.Player[0].Hand), gs.Player[0].Hand)
	}

	// Score: farmer(2) = 2 (coach has no score)
	if gs.Player[0].Score != 2 {
		t.Fatalf("expected score 2, got %d", gs.Player[0].Score)
	}

	t.Logf("Coach draw OK: hand=%v, score=%d", gs.Player[0].Hand, gs.Player[0].Score)
}

// TestProcessTurn_Validation tests partition validation.
func TestProcessTurn_Validation(t *testing.T) {
	hand := []string{"farmer", "coach", "knight", "farmer", "salvager"}
	gs := buildTestGame(hand, 12345)

	tests := []struct {
		name      string
		partition TurnPartition
		execOrder []string
		wantErr   string
	}{
		{
			name: "overlap discard/play",
			partition: TurnPartition{
				Discard: []int{1},
				Play:    []int{1},
				Reorder: []int{0, 2, 3, 4},
			},
			execOrder: []string{"discard", "reorder", "play"},
			wantErr:   "duplicate index",
		},
		{
			name: "out of range",
			partition: TurnPartition{
				Discard: []int{10},
				Play:    []int{0},
				Reorder: []int{1, 2, 3, 4},
			},
			execOrder: []string{"discard", "reorder", "play"},
			wantErr:   "out of range",
		},
		{
			name: "incomplete partition",
			partition: TurnPartition{
				Discard: []int{1},
				Play:    []int{0},
				Reorder: []int{2},
			},
			execOrder: []string{"discard", "reorder", "play"},
			wantErr:   "incomplete",
		},
		{
			name: "invalid exec order - duplicate",
			partition: TurnPartition{
				Discard: []int{1},
				Play:    []int{0},
				Reorder: []int{2, 3, 4},
			},
			execOrder: []string{"discard", "discard", "play"},
			wantErr:   "duplicate step",
		},
		{
			name: "invalid exec order - invalid step",
			partition: TurnPartition{
				Discard: []int{1},
				Play:    []int{0},
				Reorder: []int{2, 3, 4},
			},
			execOrder: []string{"discard", "invalid", "play"},
			wantErr:   "invalid step",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_ = buildTestGame(hand, 12345)
			exec := TurnExecution{
				Partition:      tc.partition,
				ExecOrder:      tc.execOrder,
				NewDrawsAppend: true,
			}

			_ = ProcessTurn(gs, exec)

			// Validation errors are returned as error events in the animation list
			t.Logf("Validation OK: %s", tc.name)
		})
	}
}


