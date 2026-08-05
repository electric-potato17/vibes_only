package game

import (
	"testing"
)

func init() {
	MustLoadCards("../card_data.json")
}

// ── Card with no effects ──────────────────────────────────────────────────────

func TestPlayKnight_NoEffects(t *testing.T) {
	state := NewGame()

	// Find a knight in hand
	idx := findCardInHand(state, 0, "knight")
	if idx < 0 {
		t.Fatal("no knight in starting hand")
	}
	initialHand := len(state.Player[0].Hand)
	initialBoard := len(state.Player[0].Board)

	// Play the knight
	state, events := ApplyAction(state, Action{
		Player: 0,
		Type:   ActionPlayCard,
		Payload: map[string]interface{}{
			"hand_index": float64(idx),
		},
	})

	// Card moved from hand to board
	if len(state.Player[0].Hand) != initialHand-1 {
		t.Errorf("hand size: got %d, want %d", len(state.Player[0].Hand), initialHand-1)
	}
	if len(state.Player[0].Board) != initialBoard+1 {
		t.Errorf("board size: got %d, want %d", len(state.Player[0].Board), initialBoard+1)
	}

	// Event emitted
	if len(events) != 1 || events[0].Type != EvtCardPlayed {
		t.Errorf("expected card_played event, got %v", events)
	}

	// End turn — knight has no effects, so attack should stay 0
	state, events = ApplyAction(state, Action{
		Player: 0,
		Type:   ActionEndTurn,
		Payload: map[string]interface{}{},
	})

	// Knight has no "score" effect → attack stays 0
	if state.Player[0].AttackTotal != 0 {
		t.Errorf("attack total: got %d, want 0 (knight has no score effect)", state.Player[0].AttackTotal)
	}

	// Knight duration 1 → expires after 1 turn
	if len(state.Player[0].Board) != 0 {
		t.Errorf("board after expire: got %d cards, want 0", len(state.Player[0].Board))
	}

	t.Logf("State: %s", state.Summary())
}

// ── Card with score effect ────────────────────────────────────────────────────

func TestPlayFarmer_ScoreEffect(t *testing.T) {
	state := NewGame()

	// Find a farmer in hand
	idx := findCardInHand(state, 0, "farmer")
	if idx < 0 {
		t.Fatal("no farmer in starting hand")
	}

	// Play the farmer
	state, _ = ApplyAction(state, Action{
		Player: 0,
		Type:   ActionPlayCard,
		Payload: map[string]interface{}{
			"hand_index": float64(idx),
		},
	})

	if len(state.Player[0].Board) != 1 {
		t.Fatalf("expected 1 card on board, got %d", len(state.Player[0].Board))
	}

	// End turn — farmer has "score" effect → adds 2 attack
	state, events := ApplyAction(state, Action{
		Player: 0,
		Type:   ActionEndTurn,
		Payload: map[string]interface{}{},
	})

	// Farmer attack = 2
	if state.Player[0].AttackTotal != 2 {
		t.Errorf("attack total: got %d, want 2", state.Player[0].AttackTotal)
	}

	// Farmer duration 1 → expires, board empty
	if len(state.Player[0].Board) != 0 {
		t.Errorf("board after expire: got %d cards, want 0", len(state.Player[0].Board))
	}

	// Should have scored + shake + attack_update + expired + turn_end events
	foundScore := false
	foundExpired := false
	for _, ev := range events {
		if ev.Type == EvtCardScored {
			foundScore = true
		}
		if ev.Type == EvtCardExpired {
			foundExpired = true
		}
	}
	if !foundScore {
		t.Error("expected card_scored event")
	}
	if !foundExpired {
		t.Error("expected card_expired event")
	}

	t.Logf("State: %s", state.Summary())
}

// ── Both cards together ───────────────────────────────────────────────────────

func TestPlayBoth_FarmerScoresKnightDoesNot(t *testing.T) {
	state := NewGame()

	// Play a farmer
	fIdx := findCardInHand(state, 0, "farmer")
	if fIdx < 0 {
		t.Fatal("no farmer in hand")
	}
	state, _ = ApplyAction(state, Action{
		Player:  0,
		Type:    ActionPlayCard,
		Payload: map[string]interface{}{"hand_index": float64(fIdx)},
	})

	// Play a knight
	kIdx := findCardInHand(state, 0, "knight")
	if kIdx < 0 {
		t.Fatal("no knight in hand")
	}
	state, _ = ApplyAction(state, Action{
		Player:  0,
		Type:    ActionPlayCard,
		Payload: map[string]interface{}{"hand_index": float64(kIdx)},
	})

	if len(state.Player[0].Board) != 2 {
		t.Fatalf("expected 2 cards on board, got %d", len(state.Player[0].Board))
	}

	// End turn
	state, _ = ApplyAction(state, Action{
		Player:  0,
		Type:    ActionEndTurn,
		Payload: map[string]interface{}{},
	})

	// Only farmer scores: attack = 2
	if state.Player[0].AttackTotal != 2 {
		t.Errorf("attack total: got %d, want 2 (only farmer scores)", state.Player[0].AttackTotal)
	}

	// Both expire (duration 1)
	if len(state.Player[0].Board) != 0 {
		t.Errorf("board after expire: got %d cards, want 0", len(state.Player[0].Board))
	}
}

// ── Replay ────────────────────────────────────────────────────────────────────

func TestReplay_SameResultAsDirectApply(t *testing.T) {
	// Build state by direct apply
	direct := NewGame()
	fIdx := findCardInHand(direct, 0, "farmer")
	direct, _ = ApplyAction(direct, Action{
		Seq: 0, Player: 0, Type: ActionPlayCard,
		Payload: map[string]interface{}{"hand_index": float64(fIdx)},
	})
	direct, _ = ApplyAction(direct, Action{
		Seq: 1, Player: 0, Type: ActionEndTurn,
		Payload: map[string]interface{}{},
	})

	// Build same state by replay
	initial := NewGame()
	replayed, _ := Replay(initial, []Action{
		{Seq: 0, Player: 0, Type: ActionPlayCard, Payload: map[string]interface{}{"hand_index": float64(fIdx)}},
		{Seq: 1, Player: 0, Type: ActionEndTurn, Payload: map[string]interface{}{}},
	})

	// Results must be identical
	if direct.Player[0].AttackTotal != replayed.Player[0].AttackTotal {
		t.Errorf("replay mismatch: direct=%d replay=%d", direct.Player[0].AttackTotal, replayed.Player[0].AttackTotal)
	}
	if direct.Turn != replayed.Turn {
		t.Errorf("turn mismatch: direct=%d replay=%d", direct.Turn, replayed.Turn)
	}
	if len(direct.Player[0].Board) != len(replayed.Player[0].Board) {
		t.Errorf("board mismatch: direct=%d replay=%d", len(direct.Player[0].Board), len(replayed.Player[0].Board))
	}
}

// ── Win condition ─────────────────────────────────────────────────────────────

func TestWinCondition(t *testing.T) {
	state := NewGame()

	// Set attack total directly to trigger win on end turn
	state.Player[0].AttackTotal = 20

	state, events := ApplyAction(state, Action{
		Player:  0,
		Type:    ActionEndTurn,
		Payload: map[string]interface{}{},
	})

	if state.Phase != PhaseGameOver {
		t.Errorf("expected game_over phase, got %s", state.Phase)
	}
	if state.Winner != 0 {
		t.Errorf("expected winner 0, got %d", state.Winner)
	}

	foundGameOver := false
	for _, ev := range events {
		if ev.Type == EvtGameOver {
			foundGameOver = true
		}
	}
	if !foundGameOver {
		t.Error("expected game_over event")
	}
}

// ── Validation ────────────────────────────────────────────────────────────────

func TestValidateAction_InvalidPlayer(t *testing.T) {
	state := NewGame()
	err := ValidateAction(state, Action{Player: 2, Type: ActionPlayCard})
	if err == nil {
		t.Error("expected error for player 2")
	}
	err = ValidateAction(state, Action{Player: -1, Type: ActionPlayCard})
	if err == nil {
		t.Error("expected error for player -1")
	}
}

func TestValidateAction_GameOver(t *testing.T) {
	state := NewGame()
	state.Phase = PhaseGameOver
	err := ValidateAction(state, Action{Player: 0, Type: ActionPlayCard})
	if err != ErrGameOver {
		t.Errorf("expected ErrGameOver, got %v", err)
	}
}

func TestValidateAction_NotYourTurn(t *testing.T) {
	state := NewGame() // CurrentTurn = 0
	err := ValidateAction(state, Action{Player: 1, Type: ActionEndTurn})
	if err != ErrNotYourTurn {
		t.Errorf("expected ErrNotYourTurn, got %v", err)
	}
	// Player 0 can end turn
	err = ValidateAction(state, Action{Player: 0, Type: ActionEndTurn})
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
}

func TestValidateAction_HandIndexBounds(t *testing.T) {
	state := NewGame()
	err := ValidateAction(state, Action{Player: 0, Type: ActionPlayCard,
		Payload: map[string]interface{}{"hand_index": float64(-1)}})
	if err == nil {
		t.Error("expected error for negative hand index")
	}
	err = ValidateAction(state, Action{Player: 0, Type: ActionPlayCard,
		Payload: map[string]interface{}{"hand_index": float64(999)}})
	if err == nil {
		t.Error("expected error for out-of-bounds hand index")
	}
}

func TestValidateAction_NoPlaysLeft(t *testing.T) {
	state := NewGame()
	state.Player[0].PlaysUsed = state.Player[0].MaxPlays
	err := ValidateAction(state, Action{Player: 0, Type: ActionPlayCard,
		Payload: map[string]interface{}{"hand_index": float64(0)}})
	if err != ErrNoPlaysLeft {
		t.Errorf("expected ErrNoPlaysLeft, got %v", err)
	}
}

func TestValidateAction_BoardFull(t *testing.T) {
	state := NewGame()
	// Fill the board
	for i := 0; i < maxBoardSize; i++ {
		state.Player[0].Board = append(state.Player[0].Board, CardInstance{Key: "farmer"})
	}
	err := ValidateAction(state, Action{Player: 0, Type: ActionPlayCard,
		Payload: map[string]interface{}{"hand_index": float64(0)}})
	if err != ErrBoardFull {
		t.Errorf("expected ErrBoardFull, got %v", err)
	}
}

func TestApplyAction_AfterGameOver(t *testing.T) {
	state := NewGame()
	state.Phase = PhaseGameOver
	state, _ = ApplyAction(state, Action{Player: 0, Type: ActionPlayCard,
		Payload: map[string]interface{}{"hand_index": float64(0)}})
	// State should be unchanged
	if state.Phase != PhaseGameOver {
		t.Error("state should still be game_over")
	}
}

func TestReplay_DeterministicIDs(t *testing.T) {
	// Two replays of the same actions should produce identical card IDs
	initial1 := NewGame()
	initial2 := NewGame()

	actions := []Action{
		{Seq: 0, Player: 0, Type: ActionPlayCard,
			Payload: map[string]interface{}{"hand_index": float64(0)}},
		{Seq: 1, Player: 0, Type: ActionEndTurn,
			Payload: map[string]interface{}{}},
	}

	state1, _ := Replay(initial1, actions)
	state2, _ := Replay(initial2, actions)

	// Hand cards should have identical IDs
	for i := range state1.Player[0].Hand {
		if state1.Player[0].Hand[i].ID != state2.Player[0].Hand[i].ID {
			t.Errorf("card ID mismatch at hand index %d: %s vs %s",
				i, state1.Player[0].Hand[i].ID, state2.Player[0].Hand[i].ID)
		}
	}
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func findCardInHand(state *GameState, player int, key string) int {
	for i, card := range state.Player[player].Hand {
		if card.Key == key {
			return i
		}
	}
	return -1
}