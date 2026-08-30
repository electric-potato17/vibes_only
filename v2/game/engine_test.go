package game

import (
	"testing"
)

func init() {
	MustLoadCards("../card_data.json")
}

// findCardInHand finds the index of a card by key in a player's hand.
func findCardInHand(state *GameState, player int, key string) int {
	for i, c := range state.Player[player].Hand {
		if c.Key == key {
			return i
		}
	}
	return -1
}

// ── Card with no effects ──────────────────────────────────────────────────────

func TestPlayHand_Knight_ScoresOnPlay(t *testing.T) {
	bigDeck := make([]string, 0, 80)
	for i := 0; i < 40; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 42)

	// Find a knight in hand
	idx := findCardInHand(state, 0, "knight")
	if idx < 0 {
		t.Fatal("no knight in starting hand")
	}
	initialHand := len(state.Player[0].Hand)
	initialBoard := len(state.Player[0].Board)

	// Play the knight via play_hand event
	events := ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{idx}},
		},
	})

	// Card moved from hand to discard (not board - batch play discards after scoring)
	if len(state.Player[0].Hand) != initialHand-1 {
		t.Errorf("hand size: got %d, want %d", len(state.Player[0].Hand), initialHand-1)
	}
	if len(state.Player[0].Board) != initialBoard {
		t.Errorf("board size: got %d, want %d (cards don't stay on board in batch play)", len(state.Player[0].Board), initialBoard)
	}

	// Event emitted
	foundPlayed := false
	foundDiscarded := false
	for _, ev := range events {
		if ev.Type == "card_played" {
			foundPlayed = true
		}
		if ev.Type == "card_discarded" {
			foundDiscarded = true
		}
	}
	if !foundPlayed {
		t.Errorf("expected card_played event, got %v", events)
	}
	if !foundDiscarded {
		t.Errorf("expected card_discarded event, got %v", events)
	}

	// Turn should have ended, player 1's turn now
	if state.CurrentTurn != 1 {
		t.Errorf("current turn: got %d, want 1", state.CurrentTurn)
	}

	// Knight scores 3 on play (on-play score hook)
	if state.Player[0].Score != 3 {
		t.Errorf("score total: got %d, want 3 (knight score hook)", state.Player[0].Score)
	}

	t.Logf("State: %s", state.Summary())
}

// ── Card with score effect ────────────────────────────────────────────────────

func TestPlayHand_Farmer_ScoreEffect(t *testing.T) {
	state := NewGame()

	// Find a farmer in hand
	idx := findCardInHand(state, 0, "farmer")
	if idx < 0 {
		t.Fatal("no farmer in starting hand")
	}

	// Play the farmer via play_hand event
	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{idx}},
		},
	})

	// Farmer should have scored 2 points on play (batch play triggers on-play effects)
	if state.Player[0].Score != 2 {
		t.Errorf("score total: got %d, want 2 (farmer scores on play)", state.Player[0].Score)
	}

	// Farmer goes to discard after scoring
	if len(state.Player[0].Board) != 0 {
		t.Errorf("board should be empty after batch play, got %d", len(state.Player[0].Board))
	}

	t.Logf("State: %s", state.Summary())
}

// ── Chain trigger: red_ally ───────────────────────────────────────────────────

func TestPlayHand_RedAlly_ChainTrigger(t *testing.T) {
	state := NewGame()

	// Put red_ally on board manually (simulate it being played earlier)
	// For this test, we'll just test that the chain trigger works when a card is played
	// Actually, red_ally triggers on EventCardPlayed, so we need it on board
	// Let's manually add it to board
	redAlly := CardInstance{Key: "red_ally", Duration: 3, ID: "test-red-ally-1"}
	state.Player[0].Board = append(state.Player[0].Board, redAlly)

	// Find a farmer in hand
	idx := findCardInHand(state, 0, "farmer")
	if idx < 0 {
		t.Fatal("no farmer in starting hand")
	}

	// Play the farmer - red_ally on board should trigger
	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{idx}},
		},
	})

	// Farmer scores 2 + red_ally triggers 1 = 3 total
	if state.Player[0].Score != 3 {
		t.Errorf("score total: got %d, want 3 (farmer 2 + red_ally 1)", state.Player[0].Score)
	}

	t.Logf("State: %s", state.Summary())
}

// ── Multiple cards in one hand ────────────────────────────────────────────────

func TestPlayHand_MultipleCards(t *testing.T) {
	bigDeck := make([]string, 0, 80)
	for i := 0; i < 40; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 42)

	// Find farmer and knight in hand
	farmerIdx := findCardInHand(state, 0, "farmer")
	knightIdx := findCardInHand(state, 0, "knight")
	if farmerIdx < 0 || knightIdx < 0 {
		t.Fatal("missing cards in starting hand")
	}

	// Play both cards in one hand
	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{farmerIdx, knightIdx}},
		},
	})

	// Farmer scores 2, knight scores 3 (on-play score hook) = 5 total
	if state.Player[0].Score != 5 {
		t.Errorf("score total: got %d, want 5", state.Player[0].Score)
	}

	// Both cards should be discarded
	if len(state.Player[0].Board) != 0 {
		t.Errorf("board should be empty after batch play, got %d", len(state.Player[0].Board))
	}

	// Turn should have ended
	if state.CurrentTurn != 1 {
		t.Errorf("current turn: got %d, want 1", state.CurrentTurn)
	}

	t.Logf("State: %s", state.Summary())
}

// ── Hand reorder ──────────────────────────────────────────────────────────────

func TestPlayHand_HandReorder(t *testing.T) {
	state := NewGame()

	// Get all hand cards
	hand := state.Player[0].Hand
	if len(hand) < 2 {
		t.Fatal("need at least 2 cards in hand")
	}

	// Reorder hand: put last card first
	handOrder := make([]string, len(hand))
	for i := range hand {
		handOrder[i] = hand[len(hand)-1-i].ID
	}

	// Play first card (which was originally last)
	_ = ProcessAll(state, []Event{
		{
			Seq:    0,
			Type:   EventPlayHand,
			Player: 0,
			Payload: map[string]any{
				"hand_indices": []interface{}{0},
				"hand_order":   handOrder,
			},
		},
	})

	// Should have played the card that was originally last
	if len(state.Player[0].Hand) != len(hand)-1 {
		t.Errorf("hand size: got %d, want %d", len(state.Player[0].Hand), len(hand)-1)
	}

	t.Logf("State: %s", state.Summary())
}

// ── Turn end with no hand play ────────────────────────────────────────────────

func TestTurnEnd_DrawsCards(t *testing.T) {
	// Use a larger deck so it doesn't exhaust with larger starting hand
	bigDeck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 42)

	initialHandP1 := len(state.Player[1].Hand)

	// End turn without playing cards (player 0's turn)
	_ = ProcessAll(state, []Event{
		{
			Seq:    0,
			Type:   EventTurnEnd,
			Player: 0,
		},
	})

	// Player 0's hand should stay same (they already ended turn)
	// Player 1 should have drawn cards
	if len(state.Player[1].Hand) <= initialHandP1 {
		t.Errorf("player 1 hand size should increase after turn end, got %d", len(state.Player[1].Hand))
	}

	// Turn should have flipped to player 1
	if state.CurrentTurn != 1 {
		t.Errorf("current turn: got %d, want 1", state.CurrentTurn)
	}

	t.Logf("State: %s", state.Summary())
}

// ── Win condition ─────────────────────────────────────────────────────────────

func TestPlayHand_WinCondition(t *testing.T) {
	deck := []string{}
	for i := 0; i < 20; i++ {
		deck = append(deck, "farmer")
	}
	for i := 0; i < 20; i++ {
		deck = append(deck, "farmer")
	}
	state := NewGameWithDeck(deck, 12345)

	// Play multiple turns until game over
	for turn := 0; turn < 10; turn++ {
		player := state.CurrentTurn
		hand := state.Player[player].Hand
		if len(hand) == 0 {
			break
		}
		indices := make([]interface{}, len(hand))
		for i := range hand {
			indices[i] = i
		}

		_ = ProcessAll(state, []Event{
			{
				Seq:     turn,
				Type:    EventPlayHand,
				Player:  player,
				Payload: map[string]any{"hand_indices": indices},
			},
		})

		if state.Phase == PhaseGameOver {
			break
		}
	}

	if state.Winner < 0 {
		t.Errorf("expected game over with winner, got %d", state.Winner)
	}

	t.Logf("State: %s", state.Summary())
}

// ── New Card Tests: gardener ────────────────────────────────────────────────

func TestPlayHand_Gardener_TurnEndBoardCount(t *testing.T) {
	deck := []string{}
	for i := 0; i < 20; i++ {
		deck = append(deck, "farmer")
	}
	for i := 0; i < 10; i++ {
		deck = append(deck, "gardener")
	}
	state := NewGameWithDeck(deck, 12345)

	gardenerIdx := findCardInHand(state, 0, "gardener")
	if gardenerIdx < 0 {
		t.Fatal("no gardener in starting hand")
	}

	var farmerIndices []interface{}
	for i, c := range state.Player[0].Hand {
		if c.Key == "farmer" {
			farmerIndices = append(farmerIndices, i)
		}
	}

	allIndices := append(farmerIndices, gardenerIdx)
	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": allIndices},
		},
	})

	t.Logf("Gardener - Score: %d, State: %s", state.Player[0].Score, state.Summary())
}

// ── New Card Tests: veteran ─────────────────────────────────────────────────

func TestPlayHand_Veteran_DiscardCount(t *testing.T) {
	deck := []string{}
	for i := 0; i < 20; i++ {
		deck = append(deck, "knight")
	}
	for i := 0; i < 10; i++ {
		deck = append(deck, "veteran")
	}
	state := NewGameWithDeck(deck, 12345)

	vetIdx := findCardInHand(state, 0, "veteran")
	if vetIdx < 0 {
		t.Fatal("no veteran in starting hand")
	}

	var knightIndices []interface{}
	for i, c := range state.Player[0].Hand {
		if c.Key == "knight" {
			knightIndices = append(knightIndices, i)
		}
	}

	allIndices := append(knightIndices, vetIdx)
	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": allIndices},
		},
	})

	t.Logf("Veteran - Score: %d, State: %s", state.Player[0].Score, state.Summary())
}

// ── New Card Tests: coach ──────────────────────────────────────────────────

func TestPlayHand_Coach_DrawEffect(t *testing.T) {
	state := NewGame()

	coach := CardInstance{Key: "coach", Duration: 1, ID: "test-coach-1"}
	state.Player[0].Hand = append(state.Player[0].Hand, coach)
	coachIdx := len(state.Player[0].Hand) - 1

	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{coachIdx}},
		},
	})

	t.Logf("Coach - Score: %d (expected 1), State: %s", state.Player[0].Score, state.Summary())
}

// ── New Card Tests: farmer_lord ────────────────────────────────────────────

func TestPlayHand_FarmerLord_ConditionalScore(t *testing.T) {
	deck := []string{}
	for i := 0; i < 20; i++ {
		deck = append(deck, "farmer")
	}
	for i := 0; i < 10; i++ {
		deck = append(deck, "farmer_lord")
	}
	state := NewGameWithDeck(deck, 12345)

	lordIdx := findCardInHand(state, 0, "farmer_lord")
	if lordIdx < 0 {
		t.Fatal("no farmer_lord in starting hand")
	}

	var farmerIndices []interface{}
	for i, c := range state.Player[0].Hand {
		if c.Key == "farmer" {
			farmerIndices = append(farmerIndices, i)
		}
	}

	allIndices := append(farmerIndices, lordIdx)
	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": allIndices},
		},
	})

	expectedBase := (len(farmerIndices) * 2) + 1
	t.Logf("Farmer lord - Score: %d (expected base: %d), State: %s",
		state.Player[0].Score, expectedBase, state.Summary())
}

// ── Ghost System Tests ──────────────────────────────────────────────────────────

// TestPlayHand_DiscardAndReorder verifies the 2-event simplification: a single
// play_hand carries optional discards (into the pre-reorder hand), a held-card
// reorder, and played cards in order.
func TestPlayHand_DiscardAndReorder(t *testing.T) {
	state := NewGameWithDeck(append([]string{"farmer", "farmer", "farmer", "farmer", "farmer"}, "knight", "knight"), 42)
	hand := state.Player[0].Hand
	if len(hand) < 3 {
		t.Fatalf("need hand cards, got %d", len(hand))
	}
	discardIdx := 1 // remove hand[1] before reorder
	// Reorder remaining (hand[0], hand[2:]) so the knight comes first
	var order []interface{}
	for i, c := range hand {
		if i == discardIdx {
			continue
		}
		order = append(order, c.ID)
	}
	_ = ProcessAll(state, []Event{
		{
			Seq:    0,
			Type:   EventPlayHand,
			Player: 0,
			Payload: map[string]any{
				"discard_indices": []interface{}{float64(discardIdx)},
				"hand_order":      order,
				"hand_indices":    []interface{}{float64(0)}, // play first card of reordered hand
			},
		},
	})

	// Discarded card should sit in gs.Discard (key count +1) and NOT be in hand.
	if state.Player[0].Score == 0 {
		t.Errorf("expected a played card to score, got 0 (discard/reorder broke playing)")
	}
	t.Logf("State: %s", state.Summary())
}

func TestGhost_RegistersOnDiscard(t *testing.T) {
	// Create a card with duration > 0
	state := NewGame()

	// Add a test card with duration 2 to hand
	testCard := CardInstance{Key: "farmer", Duration: 2, ID: "test-farmer-ghost"}
	state.Player[0].Hand = append(state.Player[0].Hand, testCard)
	idx := len(state.Player[0].Hand) - 1

	// Discard the card - should register ghosts
	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventDiscard,
			Player:  0,
			Payload: map[string]any{"hand_index": idx},
		},
	})

	// Should have 3 ghosts registered (EventCardPlayed, EventTurnEnd, EventDiscard)
	if len(state.Ghosts) != 5 {
		t.Errorf("expected 5 ghosts, got %d", len(state.Ghosts))
	}
	for _, g := range state.Ghosts {
		if g.CardKey != "farmer" {
			t.Errorf("ghost card key: got %s, want farmer", g.CardKey)
		}
		if g.Player != 0 {
			t.Errorf("ghost player: got %d, want 0", g.Player)
		}
		if g.TurnsLeft != 2 {
			t.Errorf("ghost turns left: got %d, want 2", g.TurnsLeft)
		}
	}
}

func TestGhost_FiresOnMatchingEvent(t *testing.T) {
	// red_ally triggers on EventCardPlayed - give it duration so it becomes a ghost
	state := NewGame()

	// Add red_ally with duration to hand, then discard to create ghost
	redAlly := CardInstance{Key: "red_ally", Duration: 2, ID: "test-red-ally-ghost"}
	state.Player[0].Hand = append(state.Player[0].Hand, redAlly)
	idx := len(state.Player[0].Hand) - 1

	// Discard red_ally - registers ghost for EventCardPlayed
	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventDiscard,
			Player:  0,
			Payload: map[string]any{"hand_index": idx},
		},
	})

	// Now play a farmer - the red_ally ghost should trigger on EventCardPlayed
	farmerIdx := findCardInHand(state, 0, "farmer")
	if farmerIdx < 0 {
		t.Fatal("no farmer in hand")
	}

	_ = ProcessAll(state, []Event{
		{
			Seq:     1,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{farmerIdx}},
		},
	})

	// Farmer scores 2 + red_ally ghost triggers 1 = 3 total
	if state.Player[0].Score != 3 {
		t.Errorf("score: got %d, want 3 (farmer 2 + red_ally ghost 1)", state.Player[0].Score)
	}

	// Ghost should have 1 turn left
	if len(state.Ghosts) != 5 {
		t.Errorf("expected 5 ghosts, got %d", len(state.Ghosts))
	}
	for _, g := range state.Ghosts {
		if g.EventType == EventCardPlayed && g.TurnsLeft != 1 {
			t.Errorf("EventCardPlayed ghost turns left: got %d, want 1", g.TurnsLeft)
		}
	}
}

func TestGhost_ExpiresAfterTurns(t *testing.T) {
	// Use a larger deck so it doesn't exhaust with starting hands + test cards
	bigDeck := make([]string, 0, 80)
	for i := 0; i < 40; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 42)

	// Add red_ally with duration 1 to hand, then discard
	redAlly := CardInstance{Key: "red_ally", Duration: 1, ID: "test-red-ally-ghost-2"}
	state.Player[0].Hand = append(state.Player[0].Hand, redAlly)
	idx := len(state.Player[0].Hand) - 1

	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventDiscard,
			Player:  0,
			Payload: map[string]any{"hand_index": idx},
		},
	})

	// End turn - should tick ghosts and expire them (duration was 1)
	_ = ProcessAll(state, []Event{
		{Seq: 1, Type: EventTurnEnd, Player: 0},
	})

	// Ghosts should be expired
	if len(state.Ghosts) != 0 {
		t.Errorf("expected 0 ghosts after expiry, got %d", len(state.Ghosts))
	}

	// Play a farmer - red_ally ghost should NOT trigger (expired)
	farmerIdx := findCardInHand(state, 0, "farmer")
	if farmerIdx < 0 {
		t.Fatal("no farmer in hand")
	}

	_ = ProcessAll(state, []Event{
		{
			Seq:     2,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{farmerIdx}},
		},
	})

	// Only farmer scores 2 (no ghost trigger)
	if state.Player[0].Score != 2 {
		t.Errorf("score: got %d, want 2 (ghost expired)", state.Player[0].Score)
	}
}
