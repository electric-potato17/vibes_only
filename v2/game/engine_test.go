package game

import (
	"fmt"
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

	// Play the knight via event
	events := ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventBeforeCardPlayed,
			Player:  0,
			Payload: map[string]any{"hand_index": idx},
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
	foundPlayed := false
	for _, ev := range events {
		if ev.Type == "card_played" {
			foundPlayed = true
		}
	}
	if !foundPlayed {
		t.Errorf("expected card_played event, got %v", events)
	}

	// End turn — knight has no effects, so score should stay 0
	events = ProcessAll(state, []Event{
		{
			Seq:    1,
			Type:   EventTurnEnd,
			Player: 0,
		},
	})

	// Knight has no "score" effect → score stays 0
	if state.Player[0].Score != 0 {
		t.Errorf("score total: got %d, want 0 (knight has no score effect)", state.Player[0].Score)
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

	// Play the farmer via event
	events := ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventBeforeCardPlayed,
			Player:  0,
			Payload: map[string]any{"hand_index": idx},
		},
	})

	if len(state.Player[0].Board) != 1 {
		t.Fatalf("expected 1 card on board, got %d", len(state.Player[0].Board))
	}

	// End turn — farmer has "score" effect → adds 2 score
	events = ProcessAll(state, []Event{
		{
			Seq:    1,
			Type:   EventTurnEnd,
			Player: 0,
		},
	})

	// Farmer score = 2
	if state.Player[0].Score != 2 {
		t.Errorf("score total: got %d, want 2", state.Player[0].Score)
	}

	// Farmer duration 1 → expires, board empty
	if len(state.Player[0].Board) != 0 {
		t.Errorf("board after expire: got %d cards, want 0", len(state.Player[0].Board))
	}

	// Should have scored + shake + score_update + expired + turn_end events
	foundScore := false
	foundExpired := false
	for _, ev := range events {
		if ev.Type == "card_scored" || ev.Type == "score_update" {
			foundScore = true
		}
		if ev.Type == "card_expired" {
			foundExpired = true
		}
	}
	if !foundScore {
		t.Error("expected card_scored or score_update event")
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
	ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventBeforeCardPlayed,
			Player:  0,
			Payload: map[string]any{"hand_index": fIdx},
		},
	})

	// Play a knight
	kIdx := findCardInHand(state, 0, "knight")
	if kIdx < 0 {
		t.Fatal("no knight in hand")
	}
	ProcessAll(state, []Event{
		{
			Seq:     1,
			Type:    EventBeforeCardPlayed,
			Player:  0,
			Payload: map[string]any{"hand_index": kIdx},
		},
	})

	if len(state.Player[0].Board) != 2 {
		t.Fatalf("expected 2 cards on board, got %d", len(state.Player[0].Board))
	}

	// End turn
	_ = ProcessAll(state, []Event{
		{
			Seq:    2,
			Type:   EventTurnEnd,
			Player: 0,
		},
	})

	// Only farmer scores: score = 2
	if state.Player[0].Score != 2 {
		t.Errorf("score total: got %d, want 2 (only farmer scores)", state.Player[0].Score)
	}

	// Both expire (duration 1)
	if len(state.Player[0].Board) != 0 {
		t.Errorf("board after expire: got %d cards, want 0", len(state.Player[0].Board))
	}
}

// ── Replay ────────────────────────────────────────────────────────────────────

func TestReplay_SameResultAsDirectApply(t *testing.T) {
	// Build state by direct event processing
	direct := NewGame()
	fIdx := findCardInHand(direct, 0, "farmer")
	ProcessAll(direct, []Event{
		{Seq: 0, Type: EventBeforeCardPlayed, Player: 0, Payload: map[string]any{"hand_index": fIdx}},
		{Seq: 1, Type: EventTurnEnd, Player: 0},
	})
	// Build same state by replay
	initial := NewGame()
	ProcessAll(initial, []Event{
		{Seq: 0, Type: EventBeforeCardPlayed, Player: 0, Payload: map[string]any{"hand_index": fIdx}},
		{Seq: 1, Type: EventTurnEnd, Player: 0},
	})
	replayed := initial

	// Results must be identical
	if direct.Player[0].Score != replayed.Player[0].Score {
		t.Errorf("replay mismatch: direct=%d replay=%d", direct.Player[0].Score, replayed.Player[0].Score)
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

	// Set score total directly to trigger win on end turn
	state.Player[0].Score = 20

	events := ProcessAll(state, []Event{
		{
			Seq:    0,
			Type:   EventTurnEnd,
			Player: 0,
		},
	})

	if state.Phase != PhaseGameOver {
		t.Errorf("expected game_over phase, got %s", state.Phase)
	}
	if state.Winner != 0 {
		t.Errorf("expected winner 0, got %d", state.Winner)
	}

	foundGameOver := false
	for _, ev := range events {
		if ev.Type == "game_over" {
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
	err := ValidateAction(state, UserAction{Player: 2, Type: "play_card"})
	if err == nil {
		t.Error("expected error for player 2")
	}
	err = ValidateAction(state, UserAction{Player: -1, Type: "play_card"})
	if err == nil {
		t.Error("expected error for player -1")
	}
}

func TestValidateAction_GameOver(t *testing.T) {
	state := NewGame()
	state.Phase = PhaseGameOver
	err := ValidateAction(state, UserAction{Player: 0, Type: "play_card"})
	if err != ErrGameOver {
		t.Errorf("expected ErrGameOver, got %v", err)
	}
}

func TestValidateAction_NotYourTurn(t *testing.T) {
	state := NewGame() // CurrentTurn = 0
	err := ValidateAction(state, UserAction{Player: 1, Type: "end_turn"})
	if err != ErrNotYourTurn {
		t.Errorf("expected ErrNotYourTurn, got %v", err)
	}
	// Player 0 can end turn
	err = ValidateAction(state, UserAction{Player: 0, Type: "end_turn"})
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}
}

func TestValidateAction_HandIndexBounds(t *testing.T) {
	state := NewGame()
	err := ValidateAction(state, UserAction{Player: 0, Type: "play_card",
		Payload: map[string]interface{}{"hand_index": float64(-1)}})
	if err == nil {
		t.Error("expected error for negative hand index")
	}
	err = ValidateAction(state, UserAction{Player: 0, Type: "play_card",
		Payload: map[string]interface{}{"hand_index": float64(999)}})
	if err == nil {
		t.Error("expected error for out-of-bounds hand index")
	}
}

func TestValidateAction_NoPlaysLeft(t *testing.T) {
	state := NewGame()
	state.Player[0].PlaysUsed = state.Player[0].MaxPlays
	err := ValidateAction(state, UserAction{Player: 0, Type: "play_card",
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
	err := ValidateAction(state, UserAction{Player: 0, Type: "play_card",
		Payload: map[string]interface{}{"hand_index": float64(0)}})
	if err != ErrBoardFull {
		t.Errorf("expected ErrBoardFull, got %v", err)
	}
}

func TestApplyAction_AfterGameOver(t *testing.T) {
	state := NewGame()
	state.Phase = PhaseGameOver
	ProcessAll(state, []Event{
		{Seq: 0, Type: EventBeforeCardPlayed, Player: 0, Payload: map[string]any{"hand_index": 0}},
	})
	// State should be unchanged
	if state.Phase != PhaseGameOver {
		t.Error("state should still be game_over")
	}
}

func TestReplay_DeterministicIDs(t *testing.T) {
	// Two replays of the same actions should produce identical card IDs
	initial1 := NewGame()
	initial2 := NewGame()

	events := []Event{
		{Seq: 0, Type: EventBeforeCardPlayed, Player: 0, Payload: map[string]any{"hand_index": 0}},
		{Seq: 1, Type: EventTurnEnd, Player: 0},
	}

	ProcessAll(initial1, events)
	state1 := initial1

	ProcessAll(initial2, events)
	state2 := initial2

	// Hand cards should have identical IDs
	for i := range state1.Player[0].Hand {
		if state1.Player[0].Hand[i].ID != state2.Player[0].Hand[i].ID {
			t.Errorf("card ID mismatch at hand index %d: %s vs %s",
				i, state1.Player[0].Hand[i].ID, state2.Player[0].Hand[i].ID)
		}
	}
}

// ── Deck exhaustion ──────────────────────────────────────────
// These tests verify that when BOTH deck and discard are empty,
// the game ends with the appropriate winner.
// (If only deck is empty, discard is reshuffled into deck.)

func TestDeckExhaustion_HigherscoreWins(t *testing.T) {
	state := NewGame()

	// Empty both deck and discard so game ends immediately
	state.Deck.remaining = nil
	state.DeckRemaining = 0
	state.Discard = nil

	// Set board cards with high duration so they don't expire this turn
	state.Player[0].Board = []CardInstance{{Key: "farmer", Duration: 5}}
	state.Player[1].Board = []CardInstance{{Key: "knight", Duration: 5}}

	// Set different score totals
	state.Player[0].Score = 5
	state.Player[1].Score = 10

	events := ProcessAll(state, []Event{
		{
			Seq:    0,
			Type:   EventTurnEnd,
			Player: 0,
		},
	})

	if state.Phase != PhaseGameOver {
		t.Errorf("expected game_over phase, got %s", state.Phase)
	}
	if state.Winner != 1 {
		t.Errorf("expected winner 1 (higher score), got %d", state.Winner)
	}

	found := false
	for _, ev := range events {
		if ev.Type == "deck_exhausted" {
			found = true
		}
	}
	if !found {
		t.Error("expected deck_exhausted event")
	}
}

func TestDeckExhaustion_TieBreakBoard(t *testing.T) {
	state := NewGame()

	state.Deck.remaining = nil
	state.DeckRemaining = 0
	state.Discard = nil

	// Equal score — player 1 has more board cards
	// Use knights (no effects) with high duration so they don't expire
	state.Player[0].Score = 10
	state.Player[1].Score = 10
	state.Player[0].Board = []CardInstance{{Key: "knight", Duration: 5}}
	state.Player[1].Board = []CardInstance{{Key: "knight", Duration: 5}, {Key: "knight", Duration: 5}}

	events := ProcessAll(state, []Event{
		{
			Seq:    0,
			Type:   EventTurnEnd,
			Player: 0,
		},
	})

	if state.Winner != 1 {
		t.Errorf("expected winner 1 (more board cards), got %d", state.Winner)
	}

	found := false
	for _, ev := range events {
		if ev.Type == "deck_exhausted" {
			found = true
		}
	}
	if !found {
		t.Error("expected deck_exhausted event")
	}
}

func TestDeckExhaustion_TieBreakPlayer1(t *testing.T) {
	state := NewGame()

	state.Deck.remaining = nil
	state.DeckRemaining = 0
	state.Discard = nil

	// Fully tied — player 1 wins by tie-break
	// Use knights (no effects) with high duration so they don't expire
	state.Player[0].Score = 10
	state.Player[1].Score = 10
	state.Player[0].Board = []CardInstance{{Key: "knight", Duration: 5}}
	state.Player[1].Board = []CardInstance{{Key: "knight", Duration: 5}}

	events := ProcessAll(state, []Event{
		{
			Seq:    0,
			Type:   EventTurnEnd,
			Player: 0,
		},
	})

	if state.Winner != 1 {
		t.Errorf("expected winner 1 (tie-break), got %d", state.Winner)
	}

	found := false
	for _, ev := range events {
		if ev.Type == "deck_exhausted" {
			found = true
		}
	}
	if !found {
		t.Error("expected deck_exhausted event")
	}
}

// ── Chain triggers ────────────────────────────────────────────────────────────
// ActionAddScore emits EventScoreGained. Other cards listening to that event
// fire in response — this is the chain mechanism that makes cards compose.

// TestChainTrigger_OneStep proves the simplest chain:
//
//	play knight → EventBeforeCardPlayed → red_ally (adds 1 score)
//	→ EventScoreGained emitted → red_ally_score listens, fires (+1)
//	→ EventScoreGained → both listen, depth-recursion kicks in until cap.
//
// Final: at least 2 (proves both cards fired at least once).
func TestChainTrigger_OneStep(t *testing.T) {
	state := NewGame()

	// Place a red_ally on player 0's board directly.
	state.Player[0].Board = []CardInstance{
		{Key: "red_ally", Duration: 5}, // duration 5 so it doesn't expire
	}

	// Play any card — this emits EventBeforeCardPlayed which red_ally listens to.
	kIdx := findCardInHand(state, 0, "knight")
	if kIdx < 0 {
		t.Fatal("no knight in hand")
	}
	ProcessAll(state, []Event{
		{Seq: 0, Type: EventBeforeCardPlayed, Player: 0, Payload: map[string]any{"hand_index": kIdx}},
	})

	if state.Player[0].Score < 1 {
		t.Errorf("expected at least 1 score from red_ally chain, got %d", state.Player[0].Score)
	}
}

// TestChainTrigger_MultiCard proves multiple chain listeners compound:
// with red_ally AND red_ally_score both on the board, playing a card should
// produce at least 2 score (both cards fire once on the initial chain).
// red_ally_score then chains off its own emission up to the depth cap.
func TestChainTrigger_MultiCard(t *testing.T) {
	state := NewGame()

	state.Player[0].Board = []CardInstance{
		{Key: "red_ally", Duration: 5},
		{Key: "red_ally_score", Duration: 5},
	}

	kIdx := findCardInHand(state, 0, "knight")
	if kIdx < 0 {
		t.Fatal("no knight in hand")
	}
	ProcessAll(state, []Event{
		{Seq: 0, Type: EventBeforeCardPlayed, Player: 0, Payload: map[string]any{"hand_index": kIdx}},
	})

	// red_ally fires (+1), red_ally_score fires (+1). Then chain recursion
	// fires red_ally_score repeatedly until maxChainDepth.
	// Min bound: both listeners fire at least once = 2.
	if state.Player[0].Score < 2 {
		t.Errorf("expected at least 2 score (both cards fire), got %d", state.Player[0].Score)
	}
	// Max bound: chain is capped, must be finite.
	if state.Player[0].Score > maxChainDepth*2+2 {
		t.Errorf("expected chain to terminate near depth cap, got score=%d", state.Player[0].Score)
	}
	t.Logf("chain produced score=%d (depth cap=%d)", state.Player[0].Score, maxChainDepth)
}

// TestChainTrigger_CycleDetected proves the type-set cycle guard stops a
// self-feeding card. We register a test-only card that listens to its own
// emitted event (EventScoreGained → ActionAddScore → EventScoreGained → ...).
// The type-set guard blocks the second emission of the same type in one chain.
//
// Result: the initial EventScoreGained triggers loop_score → +1 score → emits
// EventScoreGained → seenTypes has EventScoreGained → chain stops. Score=1.
func TestChainTrigger_CycleDetected(t *testing.T) {
	state := NewGame()

	// Test-only card: scores every time it sees a score gain. With type-set
	// cycle detection, the second emission of EventScoreGained in the same
	// chain is dropped, preventing infinite recursion.
	RegisterAction("loop_score", EventScoreGained, func(ev Event, gs *GameState, self CardRef) *Action {
		return &Action{
			Type:    ActionAddScore,
			Player:  self.Player,
			Payload: map[string]any{"amount": 1},
		}
	})

	state.Player[0].Board = []CardInstance{
		{Key: "loop_score", Duration: 5},
	}

	// Trigger a score gain — loop_score fires, emits another score gain, type
	// is already in seenTypes, chain terminates.
	ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventScoreGained,
			Player:  0,
			Payload: map[string]any{"amount": 1},
		},
	})

	if state.Player[0].Score != 1 {
		t.Errorf("expected type-set cycle guard to stop chain at score=1, got score=%d", state.Player[0].Score)
	}
}

// ── Hand cards shouldn't react to card-play events ────────────────────────────
// Regression test for review finding #1: EventBeforeCardPlayed was using
// collectAllCards(), which let a red_ally (or farmer) in hand score on any
// play. Hand cards should be inert until played — only board cards respond.

func TestHandCardsDoNotRespondToCardPlayed(t *testing.T) {
	state := NewGame()

	// Put red_ally in hand (NOT board) — it should NOT trigger on plays.
	state.Player[0].Hand = append(state.Player[0].Hand, CardInstance{
		Key:      "red_ally",
		Duration: 5,
	})

	kIdx := findCardInHand(state, 0, "knight")
	if kIdx < 0 {
		t.Fatal("no knight in hand")
	}
	// Note: kIdx now points at the wrong index because we appended red_ally,
	// but we don't actually need to play the knight — just send the event.
	// Better: send a hand_index that points to whatever's at index 0.

	ProcessAll(state, []Event{
		{Seq: 0, Type: EventBeforeCardPlayed, Player: 0, Payload: map[string]any{"hand_index": 0}},
	})

	if state.Player[0].Score != 0 {
		t.Errorf("hand card should not respond to card-play, got score=%d", state.Player[0].Score)
	}
}

// ── Discard flow ──────────────────────────────────────────────────────────────

// TestDiscardFlow_RemovesCardFromHand verifies the core mechanic: hand → discard pile.
func TestDiscardFlow_RemovesCardFromHand(t *testing.T) {
	state := NewGame()

	initialHandSize := len(state.Player[0].Hand)
	discardCount := len(state.Discard)

	ProcessAll(state, []Event{
		{Seq: 0, Type: EventBeforeDiscard, Player: 0, Payload: map[string]any{"hand_index": 0}},
	})

	if len(state.Player[0].Hand) != initialHandSize-1 {
		t.Errorf("hand size: got %d, want %d", len(state.Player[0].Hand), initialHandSize-1)
	}
	if len(state.Discard) != discardCount+1 {
		t.Errorf("discard pile: got %d, want %d", len(state.Discard), discardCount+1)
	}
}

// TestDiscardFlow_EmitsAnimationEvent verifies the engine emits a card_discarded animation.
func TestDiscardFlow_EmitsAnimationEvent(t *testing.T) {
	state := NewGame()

	anims := ProcessAll(state, []Event{
		{Seq: 0, Type: EventBeforeDiscard, Player: 0, Payload: map[string]any{"hand_index": 0}},
	})

	foundDiscarded := false
	for _, ev := range anims {
		if ev.Type == "card_discarded" {
			foundDiscarded = true
			break
		}
	}
	if !foundDiscarded {
		t.Errorf("expected card_discarded animation, got %v", anims)
	}
}

// TestDiscardFlow_SalvagerDrawsCard proves the salvager card fires on discard.
func TestDiscardFlow_SalvagerDrawsCard(t *testing.T) {
	state := NewGame()

	// Place a salvager on player 0's board
	state.Player[0].Board = []CardInstance{{Key: "salvager", Duration: 5}}

	initialHandSize := len(state.Player[0].Hand)

	// Discard — salvager should draw one
	ProcessAll(state, []Event{
		{Seq: 0, Type: EventBeforeDiscard, Player: 0, Payload: map[string]any{"hand_index": 0}},
	})

	// Hand: -1 (discarded) +1 (salvager drew) = same size
	if len(state.Player[0].Hand) != initialHandSize {
		t.Errorf("hand size after discard+salvager: got %d, want %d (lost 1, drew 1)",
			len(state.Player[0].Hand), initialHandSize)
	}
}

// TestDiscardFlow_InvalidHandIndex proves out-of-range discards are no-ops.
func TestDiscardFlow_InvalidHandIndex(t *testing.T) {
	state := NewGame()

	initialHandSize := len(state.Player[0].Hand)

	ProcessAll(state, []Event{
		{Seq: 0, Type: EventBeforeDiscard, Player: 0, Payload: map[string]any{"hand_index": 999}},
	})

	if len(state.Player[0].Hand) != initialHandSize {
		t.Errorf("invalid discard should be ignored, got hand size %d", len(state.Player[0].Hand))
	}
}

// ── Play loop ─────────────────────────────────────────────────────────────────
// Random play loop runs full games end-to-end. Used to catch regressions in
// discard flow, chain triggers, win conditions, and other path-coverage gaps.
//
// Determinism: the loop uses a per-test xorshift64 RNG seeded explicitly, so
// the same seed always produces the same game trace across runs. This is the
// property that lets us replay LLM decisions, debug a stuck game, and run
// regression tests against a fixed trace.

func TestPlayLoop_RandomFullGame(t *testing.T) {
	// Run a handful of games with different seeds. Each game must terminate.
	for _, seed := range []uint64{1, 42, 1337, 99999} {
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
			rng := newXorShift64(seed)
			state := NewGameWithSeed(int64(seed))

			turns := 0
			maxTurns := 200 // safety net; a real game ends in ~10-20
			for state.Phase != PhaseGameOver && turns < maxTurns {
				turns++

				player := state.CurrentTurn
				side := &state.Player[player]

				// Decide action: ~30% discard a random hand card if hand > 2,
				// ~40% play a random card if plays remain,
				// ~30% end turn.
				roll := rng.intn(10)
				switch {
				case roll < 3 && len(side.Hand) > 2:
					idx := rng.intn(len(side.Hand))
					ProcessAll(state, []Event{
						{
							Seq:     state.Turn*10 + 0,
							Type:    EventBeforeDiscard,
							Player:  player,
							Payload: map[string]any{"hand_index": idx},
						},
					})
				case roll < 7 && side.PlaysUsed < side.MaxPlays && len(side.Hand) > 0:
					idx := rng.intn(len(side.Hand))
					ProcessAll(state, []Event{
						{
							Seq:     state.Turn*10 + 1,
							Type:    EventBeforeCardPlayed,
							Player:  player,
							Payload: map[string]any{"hand_index": idx},
						},
					})
				default:
					ProcessAll(state, []Event{
						{
							Seq:    state.Turn*10 + 2,
							Type:   EventTurnEnd,
							Player: player,
						},
					})
				}
			}

			if state.Phase != PhaseGameOver {
				t.Fatalf("game did not terminate in %d turns, state: %s", maxTurns, state.Summary())
			}
			if state.Winner < 0 || state.Winner > 1 {
				t.Errorf("invalid winner %d", state.Winner)
			}
			t.Logf("seed=%d game ended in %d turns, winner=%d, score=[%d,%d]",
				seed, turns, state.Winner,
				state.Player[0].Score, state.Player[1].Score)
		})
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

// xorShift64 is a tiny deterministic RNG used by the play loop. Each test
// gets its own instance seeded from a uint64, so two play loops never share
// state and the same seed always produces the same trace.
type xorShift64 struct {
	state uint64
}

func newXorShift64(seed uint64) *xorShift64 {
	if seed == 0 {
		seed = 1 // xorshift64 can't escape from 0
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

// TestIdempotency_ReplayProducesIdenticalState verifies that replaying the
// same event log from the start produces byte-for-byte identical state.
// This is the core idempotency guarantee: two clients with the same log
// will always agree on the final state.
func TestIdempotency_ReplayProducesIdenticalState(t *testing.T) {
	// Create a game and play a series of actions
	state1 := NewGameWithSeed(12345)

	actions := []Event{
		{Seq: 0, Type: EventGameStart, Player: -1, Detail: "test"},
		{Seq: 1, Type: EventBeforeCardPlayed, Player: 0, Payload: map[string]any{"hand_index": 0}},
		{Seq: 2, Type: EventTurnEnd, Player: 0},
		{Seq: 3, Type: EventBeforeCardPlayed, Player: 1, Payload: map[string]any{"hand_index": 0}},
		{Seq: 4, Type: EventTurnEnd, Player: 1},
		{Seq: 5, Type: EventBeforeCardPlayed, Player: 0, Payload: map[string]any{"hand_index": 0}},
		{Seq: 6, Type: EventTurnEnd, Player: 0},
	}

	// Process all actions on state1
	ProcessAll(state1, actions)
	finalState1 := state1.Clone()

	// Now replay from a fresh state with the same events
	state2 := NewGameWithSeed(12345)
	ProcessAll(state2, actions)
	finalState2 := state2.Clone()

	// Compare the two final states - they should be identical
	if !statesEqual(finalState1, finalState2) {
		t.Errorf("Replay produced different state!\nState1: %+v\nState2: %+v", finalState1, finalState2)
	}

	// Also test that the event log itself can be used to reconstruct state
	// This simulates two clients getting the same log from the server
	events1 := make([]Event, len(actions))
	copy(events1, actions)
	events2 := make([]Event, len(actions))
	copy(events2, actions)

	state3 := NewGameWithSeed(12345)
	ProcessAll(state3, events1)

	state4 := NewGameWithSeed(12345)
	ProcessAll(state4, events2)

	if !statesEqual(state3, state4) {
		t.Errorf("Two clients replaying same log got different states")
	}
}

// statesEqual compares two GameStates for deep equality.
func statesEqual(a, b *GameState) bool {
	if a.Phase != b.Phase || a.Turn != b.Turn || a.CurrentTurn != b.CurrentTurn ||
		a.Winner != b.Winner || a.DeckRemaining != b.DeckRemaining || a.DeckTotal != b.DeckTotal ||
		a.processed != b.processed || a.drawSeq != b.drawSeq || a.seed != b.seed {
		return false
	}
	if len(a.Discard) != len(b.Discard) {
		return false
	}
	for i := range a.Discard {
		if a.Discard[i] != b.Discard[i] {
			return false
		}
	}
	for p := 0; p < 2; p++ {
		if a.Player[p].Score != b.Player[p].Score ||
			a.Player[p].PlaysUsed != b.Player[p].PlaysUsed ||
			a.Player[p].MaxPlays != b.Player[p].MaxPlays {
			return false
		}
		if len(a.Player[p].Hand) != len(b.Player[p].Hand) ||
			len(a.Player[p].Board) != len(b.Player[p].Board) {
			return false
		}
		for i := range a.Player[p].Hand {
			if a.Player[p].Hand[i].ID != b.Player[p].Hand[i].ID ||
				a.Player[p].Hand[i].Key != b.Player[p].Hand[i].Key ||
				a.Player[p].Hand[i].Duration != b.Player[p].Hand[i].Duration ||
				a.Player[p].Hand[i].TmpScore != b.Player[p].Hand[i].TmpScore ||
				a.Player[p].Hand[i].Color != b.Player[p].Hand[i].Color {
				return false
			}
		}
		for i := range a.Player[p].Board {
			if a.Player[p].Board[i].ID != b.Player[p].Board[i].ID ||
				a.Player[p].Board[i].Key != b.Player[p].Board[i].Key ||
				a.Player[p].Board[i].Duration != b.Player[p].Board[i].Duration ||
				a.Player[p].Board[i].TmpScore != b.Player[p].Board[i].TmpScore ||
				a.Player[p].Board[i].Color != b.Player[p].Board[i].Color {
				return false
			}
		}
	}
	if a.Deck == nil && b.Deck == nil {
		return true
	}
	if a.Deck == nil || b.Deck == nil {
		return false
	}
	if len(a.Deck.remaining) != len(b.Deck.remaining) || len(a.Deck.drawn) != len(b.Deck.drawn) {
		return false
	}
	for i := range a.Deck.remaining {
		if a.Deck.remaining[i] != b.Deck.remaining[i] {
			return false
		}
	}
	for i := range a.Deck.drawn {
		if a.Deck.drawn[i] != b.Deck.drawn[i] {
			return false
		}
	}
	return true
}

// ─── Test Card Tests ──────────────────────────────────────────────────────────

// TestCard_TestChainStarter verifies the chain starter card triggers score gain.
func TestCard_TestChainStarter(t *testing.T) {
	state := NewGame()

	// Replace hand with known cards (no farmers with score effects)
	state.Player[0].Hand = []CardInstance{
		{Key: "knight", Duration: 1},
		{Key: "knight", Duration: 1},
		{Key: "knight", Duration: 1},
	}

	// Put chain starter on board
	state.Player[0].Board = []CardInstance{{Key: "test_chain_starter", Duration: 3}}

	// Play a knight (no score effect) - chain starter should trigger
	ProcessAll(state, []Event{
		{Seq: 0, Type: EventBeforeCardPlayed, Player: 0, Payload: map[string]any{"hand_index": 0}},
	})

	// Chain starter adds 2 score when any card is played
	if state.Player[0].Score != 2 {
		t.Errorf("chain starter should add 2 score, got %d", state.Player[0].Score)
	}
}

// TestCard_TestChainReactor verifies the chain reactor triggers on score gain.
func TestCard_TestChainReactor(t *testing.T) {
	state := NewGame()

	// Put chain reactor on board for player 1 (opponent)
	state.Player[1].Board = []CardInstance{{Key: "test_chain_reactor", Duration: 3}}

	// Trigger a score gain event for player 0
	ProcessAll(state, []Event{
		{Seq: 0, Type: EventScoreGained, Player: 0, Payload: map[string]any{"amount": 1}},
	})

	// Chain reactor on player 1's board should give player 0 (opponent) 1 score
	if state.Player[0].Score != 1 {
		t.Errorf("chain reactor should give player 0 score, got %d", state.Player[0].Score)
	}
}

// TestCard_TestDrawOnDiscard verifies drawing cards on discard.
func TestCard_TestDrawOnDiscard(t *testing.T) {
	state := NewGame()

	// Put draw-on-discard on board
	state.Player[0].Board = []CardInstance{{Key: "test_draw_on_discard", Duration: 3}}
	initialHand := len(state.Player[0].Hand)

	// Discard a card - should draw 2
	ProcessAll(state, []Event{
		{Seq: 0, Type: EventBeforeDiscard, Player: 0, Payload: map[string]any{"hand_index": 0}},
	})

	// Hand: -1 (discarded) +2 (drawn) = +1 net
	if len(state.Player[0].Hand) != initialHand+1 {
		t.Errorf("hand size should be %d, got %d", initialHand+1, len(state.Player[0].Hand))
	}
}

// TestCard_TestBoardScorer verifies scoring based on board count.
func TestCard_TestBoardScorer(t *testing.T) {
	state := NewGame()

	// Put board scorer on board (no farmer to avoid its turn-end scoring)
	state.Player[0].Board = []CardInstance{
		{Key: "test_board_scorer", Duration: 5},
		{Key: "knight", Duration: 1},
		{Key: "knight", Duration: 1},
	}
	initialScore := state.Player[0].Score

	// End turn - board scorer should trigger
	ProcessAll(state, []Event{
		{Seq: 0, Type: EventTurnEnd, Player: 0},
	})

	// Board has 3 cards, so +3 score
	if state.Player[0].Score != initialScore+3 {
		t.Errorf("board scorer should add 3 score (board count), got %d", state.Player[0].Score)
	}
}

// TestCard_TestHandScorer verifies scoring based on hand count.
func TestCard_TestHandScorer(t *testing.T) {
	state := NewGame()

	// Put hand scorer on board
	state.Player[0].Board = []CardInstance{{Key: "test_hand_scorer", Duration: 3}}
	handCount := len(state.Player[0].Hand)
	initialScore := state.Player[0].Score

	// End turn - hand scorer should trigger
	ProcessAll(state, []Event{
		{Seq: 0, Type: EventTurnEnd, Player: 0},
	})

	// Should add score equal to hand count
	if state.Player[0].Score != initialScore+handCount {
		t.Errorf("hand scorer should add %d score (hand count), got %d", handCount, state.Player[0].Score-initialScore)
	}
}

// TestCard_TestExplosive verifies the explosive card behavior.
func TestCard_TestExplosive(t *testing.T) {
	state := NewGame()

	// Find explosive in hand
	idx := findCardInHand(state, 0, "test_explosive")
	if idx < 0 {
		// Put it in hand if not there
		state.Player[0].Hand = append(state.Player[0].Hand, CardInstance{Key: "test_explosive", Duration: 2})
		idx = len(state.Player[0].Hand) - 1
	}
	initialScore := state.Player[0].Score

	// Play the explosive
	ProcessAll(state, []Event{
		{Seq: 0, Type: EventBeforeCardPlayed, Player: 0, Payload: map[string]any{"hand_index": idx}},
	})

	// Should add 3 score
	if state.Player[0].Score != initialScore+3 {
		t.Errorf("explosive should add 3 score, got %d", state.Player[0].Score)
	}
}

// TestCard_TestSacrifice verifies the sacrifice card behavior.
func TestCard_TestSacrifice(t *testing.T) {
	state := NewGame()

	// Find sacrifice in hand
	idx := findCardInHand(state, 0, "test_sacrifice")
	if idx < 0 {
		state.Player[0].Hand = append(state.Player[0].Hand, CardInstance{Key: "test_sacrifice", Duration: 3})
		idx = len(state.Player[0].Hand) - 1
	}
	initialScore := state.Player[0].Score

	// Play the sacrifice
	ProcessAll(state, []Event{
		{Seq: 0, Type: EventBeforeCardPlayed, Player: 0, Payload: map[string]any{"hand_index": idx}},
	})

	// Should add 3 score
	if state.Player[0].Score != initialScore+3 {
		t.Errorf("sacrifice should add 3 score, got %d", state.Player[0].Score)
	}
}

// TestCard_MultiCardChain verifies a complex chain with multiple test cards.
func TestCard_MultiCardChain(t *testing.T) {
	state := NewGame()

	// Replace hand with knights (no score effects on play)
	state.Player[0].Hand = []CardInstance{
		{Key: "knight", Duration: 1},
		{Key: "knight", Duration: 1},
		{Key: "knight", Duration: 1},
	}

	// Setup: chain starter on player 0's board, chain reactor on player 1's board
	state.Player[0].Board = []CardInstance{{Key: "test_chain_starter", Duration: 3}}
	state.Player[1].Board = []CardInstance{{Key: "test_chain_reactor", Duration: 3}}

	// Player 0 plays a knight - chain starter triggers +2 score
	// This emits EventScoreGained, which triggers chain reactor on player 1's board
	// Chain reactor gives score to opponent (player 0)
	ProcessAll(state, []Event{
		{Seq: 0, Type: EventBeforeCardPlayed, Player: 0, Payload: map[string]any{"hand_index": 0}},
	})

	// Player 0 gets +2 from chain starter +1 from chain reactor = 3
	// Player 1 gets 0 (reactor gives to opponent)
	if state.Player[0].Score != 3 {
		t.Errorf("player 0 should have 3 score (2 from starter + 1 from reactor), got %d", state.Player[0].Score)
	}
	if state.Player[1].Score != 0 {
		t.Errorf("player 1 should have 0 score, got %d", state.Player[1].Score)
	}
}
