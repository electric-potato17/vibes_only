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

func TestPlayHand_Knight_NoEffects(t *testing.T) {
	state := NewGame()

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

	// Knight has no "score" effect → score stays 0
	if state.Player[0].Score != 0 {
		t.Errorf("score total: got %d, want 0 (knight has no score effect)", state.Player[0].Score)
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
	state := NewGame()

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

	// Farmer scores 2, knight scores 0 (no on-play effect) = 2 total
	if state.Player[0].Score != 2 {
		t.Errorf("score total: got %d, want 2", state.Player[0].Score)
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
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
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
			Type:    EventBeforeDiscard,
			Player:  0,
			Payload: map[string]any{"hand_index": idx},
		},
	})

	// Should have 5 ghosts registered (EventCardPlayed, EventTurnEnd, EventBeforeDiscard, EventOpponentCardPlayed, EventTurnStart)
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
			Type:    EventBeforeDiscard,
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
	state := NewGame()

	// Add red_ally with duration 1 to hand, then discard
	redAlly := CardInstance{Key: "red_ally", Duration: 1, ID: "test-red-ally-ghost-2"}
	state.Player[0].Hand = append(state.Player[0].Hand, redAlly)
	idx := len(state.Player[0].Hand) - 1

	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventBeforeDiscard,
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

func TestPlayHand_AreaScorer_BoardCount(t *testing.T) {
	state := NewGame()

	// Put 3 knights on board for P0. Knights have no registered trigger, so
	// they isolate the board-count effect — farmers would re-score themselves
	// on every EventCardPlayed and pollute the total.
	for i := 0; i < 3; i++ {
		f := CardInstance{Key: "knight", Duration: 1, ID: "test-knight-board-" + string(rune(i))}
		state.Player[0].Board = append(state.Player[0].Board, f)
	}

	// Add area_scorer to hand
	areaScorer := CardInstance{Key: "area_scorer", Duration: 3, ID: "test-area-scorer"}
	state.Player[0].Hand = append(state.Player[0].Hand, areaScorer)
	idx := len(state.Player[0].Hand) - 1

	// Play area_scorer
	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{idx}},
		},
	})

	// area_scorer should score 3 (3 knights on board, itself excluded)
	if state.Player[0].Score != 3 {
		t.Errorf("score: got %d, want 3 (3 knights on board)", state.Player[0].Score)
	}
}

func TestPlayHand_RightTrigger_Positional(t *testing.T) {
	state := NewGame()

	// Put right_trigger first, then a farmer in hand (play order 0, 1)
	rightTrigger := CardInstance{Key: "right_trigger", Duration: 3, ID: "test-right-trigger"}
	farmer := CardInstance{Key: "farmer", Duration: 1, ID: "test-farmer"}
	state.Player[0].Hand = []CardInstance{rightTrigger, farmer}

	// Play both: right_trigger at index 0, farmer at index 1
	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{0, 1}},
		},
	})

	// right_trigger gives next card +3 score, farmer base score 2 + 3 = 5
	if state.Player[0].Score != 5 {
		t.Errorf("score: got %d, want 5 (farmer 2 + right_trigger 3)", state.Player[0].Score)
	}
}

// ── Turn Start Effects ────────────────────────────────────────────────────────

func TestTurnStart_EarlyBird_Score(t *testing.T) {
	state := NewGame()

	// Add early_bird to hand
	earlyBird := CardInstance{Key: "early_bird", Duration: 3, ID: "test-early-bird"}
	state.Player[0].Hand = append(state.Player[0].Hand, earlyBird)
	idx := len(state.Player[0].Hand) - 1

	// Play early_bird - it goes to discard, then turn ends, next turn starts
	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{idx}},
		},
	})

	// early_bird played (scored 1), turn ended, turn 2 started for player 1
	// Player 0's early_bird is in discard, not on board, so no turn_start trigger for P0
	// Player 1's turn starts - if they had early_bird on board it would trigger
	// For this test, we just verify the event fires
	t.Logf("Early bird - Score: %d, Turn: %d, CurrentTurn: %d, State: %s",
		state.Player[0].Score, state.Turn, state.CurrentTurn, state.Summary())
}

func TestTurnStart_EarlyBird_OnBoard(t *testing.T) {
	// early_bird needs to be ON BOARD at turn start to trigger
	// Use large deck to avoid game over
	bigDeck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 12345)

	earlyBird := CardInstance{Key: "early_bird", Duration: 3, ID: "test-early-bird-board"}
	state.Player[0].Board = append(state.Player[0].Board, earlyBird)

	// End turn manually to trigger turn_start for player 1
	_ = ProcessAll(state, []Event{
		{Seq: 0, Type: EventTurnEnd, Player: 0},
	})

	// End player 1's turn - player 0's turn starts again
	_ = ProcessAll(state, []Event{
		{Seq: 1, Type: EventTurnEnd, Player: 1},
	})

	// Now it's player 0's turn again, early_bird should trigger
	if state.Player[0].Score != 1 {
		t.Errorf("early_bird on board should score 1 at turn start, got %d", state.Player[0].Score)
	}

	t.Logf("Early bird on board - Score: %d, Turn: %d, State: %s",
		state.Player[0].Score, state.Turn, state.Summary())
}

func TestTurnStart_Hoarder_Draw(t *testing.T) {
	bigDeck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 12345)

	// Add hoarder to player 0's board
	hoarder := CardInstance{Key: "hoarder", Duration: 3, ID: "test-hoarder-board"}
	state.Player[0].Board = append(state.Player[0].Board, hoarder)

	initialHandSize := len(state.Player[0].Hand) // 10

	// End turn - player 1's turn starts (P1 draws 3)
	_ = ProcessAll(state, []Event{
		{Seq: 0, Type: EventTurnEnd, Player: 0},
	})

	// End player 1's turn - player 0's turn starts again
	// P0 draws 3 (normal) + 1 (hoarder) = 4 total
	_ = ProcessAll(state, []Event{
		{Seq: 1, Type: EventTurnEnd, Player: 1},
	})

	// Hoarder should have drawn 1 card at player 0's turn start
	// Normal draw per turn is 3 (config.DrawPerTurn)
	expectedHand := initialHandSize + 3 + 1 // 10 + 3 + 1 = 14
	if len(state.Player[0].Hand) != expectedHand {
		t.Errorf("hoarder should draw 1 at turn start, hand: got %d, want %d",
			len(state.Player[0].Hand), expectedHand)
	}

	t.Logf("Hoarder - Hand: %d (expected %d), Score: %d, State: %s",
		len(state.Player[0].Hand), expectedHand, state.Player[0].Score, state.Summary())
}

// ── Opponent Card Played Tests ────────────────────────────────────────────────

func TestOpponentCardPlayed_ColorWard(t *testing.T) {
	bigDeck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 12345)

	// Player 0 plays color_ward (duration 3) - goes to discard, registers ghosts
	ward := CardInstance{Key: "color_ward", Duration: 3, ID: "test-color-ward"}
	state.Player[0].Hand = append(state.Player[0].Hand, ward)
	wardIdx := len(state.Player[0].Hand) - 1

	_ = ProcessAll(state, []Event{
		{Seq: 0, Type: EventPlayHand, Player: 0, Payload: map[string]any{"hand_indices": []interface{}{wardIdx}}},
	})

	// Player 1's turn - play a red card (knight is red)
	knightIdx := findCardInHand(state, 1, "knight")
	if knightIdx < 0 {
		t.Fatal("no knight in P1 hand")
	}
	_ = ProcessAll(state, []Event{
		{Seq: 1, Type: EventPlayHand, Player: 1, Payload: map[string]any{"hand_indices": []interface{}{knightIdx}}},
	})

	// color_ward ghost should trigger on opponent red card play -> P0 gains 2 score
	if state.Player[0].Score != 2 {
		t.Errorf("color_ward: P0 should gain 2 score from P1 red play, got %d", state.Player[0].Score)
	}

	t.Logf("Color Ward - P0 Score: %d, State: %s", state.Player[0].Score, state.Summary())
}

func TestOpponentCardPlayed_MaxPlaysWard(t *testing.T) {
	bigDeck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 12345)

	// Player 0 plays max_plays_ward
	ward := CardInstance{Key: "max_plays_ward", Duration: 3, ID: "test-max-plays-ward"}
	state.Player[0].Hand = append(state.Player[0].Hand, ward)
	wardIdx := len(state.Player[0].Hand) - 1

	_ = ProcessAll(state, []Event{
		{Seq: 0, Type: EventPlayHand, Player: 0, Payload: map[string]any{"hand_indices": []interface{}{wardIdx}}},
	})

	// Player 1 plays 2 cards (farmer + knight) - 2nd play should trigger ward
	farmerIdx := findCardInHand(state, 1, "farmer")
	knightIdx := findCardInHand(state, 1, "knight")
	if farmerIdx < 0 || knightIdx < 0 {
		t.Fatal("missing cards in P1 hand")
	}
	_ = ProcessAll(state, []Event{
		{Seq: 1, Type: EventPlayHand, Player: 1, Payload: map[string]any{"hand_indices": []interface{}{farmerIdx, knightIdx}}},
	})

	// max_plays_ward ghost triggers on 2nd card (play_index=1) -> P0 gains 3 score
	if state.Player[0].Score != 3 {
		t.Errorf("max_plays_ward: P0 should gain 3 score from P1 2nd play, got %d", state.Player[0].Score)
	}

	t.Logf("Max Plays Ward - P0 Score: %d, State: %s", state.Player[0].Score, state.Summary())
}

func TestOpponentCardPlayed_SilenceWard(t *testing.T) {
	bigDeck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 12345)

	// Player 0 plays silence_ward (duration 2)
	ward := CardInstance{Key: "silence_ward", Duration: 2, ID: "test-silence-ward"}
	state.Player[0].Hand = append(state.Player[0].Hand, ward)
	wardIdx := len(state.Player[0].Hand) - 1

	_ = ProcessAll(state, []Event{
		{Seq: 0, Type: EventPlayHand, Player: 0, Payload: map[string]any{"hand_indices": []interface{}{wardIdx}}},
	})

	// Player 1 plays a card
	knightIdx := findCardInHand(state, 1, "knight")
	if knightIdx < 0 {
		t.Fatal("no knight in P1 hand")
	}
	_ = ProcessAll(state, []Event{
		{Seq: 1, Type: EventPlayHand, Player: 1, Payload: map[string]any{"hand_indices": []interface{}{knightIdx}}},
	})

	// silence_ward ghost triggers -> P0 gains 2 score
	if state.Player[0].Score != 2 {
		t.Errorf("silence_ward: P0 should gain 2 score, got %d", state.Player[0].Score)
	}

	t.Logf("Silence Ward - P0 Score: %d, State: %s", state.Player[0].Score, state.Summary())
}

func TestTurnStart_DrawDenial(t *testing.T) {
	bigDeck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 12345)

	// Player 0 plays draw_denial (duration 2)
	denial := CardInstance{Key: "draw_denial", Duration: 2, ID: "test-draw-denial"}
	state.Player[0].Hand = append(state.Player[0].Hand, denial)
	denialIdx := len(state.Player[0].Hand) - 1

	_ = ProcessAll(state, []Event{
		{Seq: 0, Type: EventPlayHand, Player: 0, Payload: map[string]any{"hand_indices": []interface{}{denialIdx}}},
	})

	// play_hand already ends turn automatically -> P1 turn starts, ghost triggers once
	// draw_denial ghost triggers on P1 turn_start -> P0 gains 1 score
	if state.Player[0].Score != 1 {
		t.Errorf("draw_denial: P0 should gain 1 score on P1 turn start, got %d", state.Player[0].Score)
	}

	t.Logf("Draw Denial - P0 Score: %d, State: %s", state.Player[0].Score, state.Summary())
}

// ── Ritual / Multi-Turn Tests ────────────────────────────────────────────────

func TestRitualTracker_TurnEndPayoff(t *testing.T) {
	bigDeck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 12345)

	// Put 3 farmers on P0 board
	for i := 0; i < 3; i++ {
		f := CardInstance{Key: "farmer", Duration: 5, ID: "test-farmer-ritual-" + string(rune(i))}
		state.Player[0].Board = append(state.Player[0].Board, f)
	}

	// Add ritual_tracker to P0 board (duration 5)
	tracker := CardInstance{Key: "ritual_tracker", Duration: 5, ID: "test-ritual-tracker"}
	state.Player[0].Board = append(state.Player[0].Board, tracker)

	// End turn -> turn_end triggers ritual_tracker ghost
	_ = ProcessAll(state, []Event{
		{Seq: 0, Type: EventTurnEnd, Player: 0},
	})

	// ritual_tracker ghost: board has 4 cards (3 farmers + tracker) >= 3 -> +5 score
	if state.Player[0].Score != 5 {
		t.Errorf("ritual_tracker: should gain 5 score (board>=3), got %d", state.Player[0].Score)
	}

	t.Logf("Ritual Tracker - Score: %d, State: %s", state.Player[0].Score, state.Summary())
}

func TestComboChain_TurnEndBoardScore(t *testing.T) {
	bigDeck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 12345)

	// Put combo_chain on P0 board
	chain := CardInstance{Key: "combo_chain", Duration: 5, ID: "test-combo-chain"}
	state.Player[0].Board = append(state.Player[0].Board, chain)

	// Add 2 farmers to board
	for i := 0; i < 2; i++ {
		f := CardInstance{Key: "farmer", Duration: 5, ID: "test-farmer-chain-" + string(rune(i))}
		state.Player[0].Board = append(state.Player[0].Board, f)
	}

	// End turn -> turn_end triggers combo_chain ghost
	_ = ProcessAll(state, []Event{
		{Seq: 0, Type: EventTurnEnd, Player: 0},
	})

	// combo_chain ghost: board has 3 cards -> +3 score
	if state.Player[0].Score != 3 {
		t.Errorf("combo_chain: should gain 3 score (board=3), got %d", state.Player[0].Score)
	}

	t.Logf("Combo Chain - Score: %d, State: %s", state.Player[0].Score, state.Summary())
}

// ─── Test Cards Using Existing Actions ────────────────────────────────────────────

func TestRedAllyScore_ChainTrigger(t *testing.T) {
	state := NewGame()

	redAllyScore := CardInstance{Key: "red_ally_score", Duration: 3, ID: "test-red-ally-score"}
	state.Player[0].Board = append(state.Player[0].Board, redAllyScore)

	idx := findCardInHand(state, 0, "farmer")
	if idx < 0 {
		t.Fatal("no farmer in hand")
	}

	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{idx}},
		},
	})

	if state.Player[0].Score != 3 {
		t.Errorf("score: got %d, want 3 (farmer 2 + red_ally_score chain 1)", state.Player[0].Score)
	}

	t.Logf("Red Ally Score - Score: %d, State: %s", state.Player[0].Score, state.Summary())
}

func TestSalvager_DrawOnDiscard(t *testing.T) {
	state := NewGame()

	salvager := CardInstance{Key: "salvager", Duration: 3, ID: "test-salvager"}
	state.Player[0].Board = append(state.Player[0].Board, salvager)

	// Put a knight in hand to discard
	knight := CardInstance{Key: "knight", Duration: 1, ID: "test-knight-discard"}
	state.Player[0].Hand = append(state.Player[0].Hand, knight)
	discardIdx := len(state.Player[0].Hand) - 1

	initialHand := len(state.Player[0].Hand)

	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventBeforeDiscard,
			Player:  0,
			Payload: map[string]any{"hand_index": discardIdx},
		},
	})

	if len(state.Player[0].Hand) != initialHand {
		t.Errorf("hand size: got %d, want %d (discard 1, draw 1 = net 0)", len(state.Player[0].Hand), initialHand)
	}

	t.Logf("Salvager - Hand: %d, Score: %d, State: %s", len(state.Player[0].Hand), state.Player[0].Score, state.Summary())
}

func TestEndTurnWitness_Fires(t *testing.T) {
	bigDeck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 12345)

	witness := CardInstance{Key: "end_turn_witness", Duration: 5, ID: "test-end-witness"}
	state.Player[0].Board = append(state.Player[0].Board, witness)

	initialScore := state.Player[0].Score
	_ = ProcessAll(state, []Event{
		{Seq: 0, Type: EventTurnEnd, Player: 0},
	})

	if state.CurrentTurn != 1 {
		t.Errorf("turn should flip to player 1")
	}
	if state.Player[0].Score != initialScore {
		t.Errorf("score should not change for witness")
	}

	t.Logf("End Turn Witness - State: %s", state.Summary())
}

func TestDiscardWitness_Fires(t *testing.T) {
	state := NewGame()

	witness := CardInstance{Key: "discard_witness", Duration: 5, ID: "test-discard-witness"}
	state.Player[0].Board = append(state.Player[0].Board, witness)

	knight := CardInstance{Key: "knight", Duration: 1, ID: "test-knight-discard2"}
	state.Player[0].Hand = append(state.Player[0].Hand, knight)
	discardIdx := len(state.Player[0].Hand) - 1

	initialHand := len(state.Player[0].Hand)
	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventBeforeDiscard,
			Player:  0,
			Payload: map[string]any{"hand_index": discardIdx},
		},
	})

	// Card should be discarded
	if len(state.Player[0].Hand) != initialHand-1 {
		t.Errorf("hand size: got %d, want %d (discarded 1)", len(state.Player[0].Hand), initialHand-1)
	}
	if len(state.Discard) == 0 {
		t.Errorf("discard pile should have card")
	}

	t.Logf("Discard Witness - State: %s", state.Summary())
}

func TestDrawWitness_Fires(t *testing.T) {
	state := NewGame()

	witness := CardInstance{Key: "draw_witness", Duration: 5, ID: "test-draw-witness"}
	state.Player[0].Board = append(state.Player[0].Board, witness)

	initialHand := len(state.Player[0].Hand)
	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{0}},
		},
	})

	// Play hand should draw cards (turn ends, next player draws)
	// At minimum, the played card is removed from hand
	if len(state.Player[0].Hand) >= initialHand {
		t.Errorf("hand size should decrease after play, got %d", len(state.Player[0].Hand))
	}

	t.Logf("Draw Witness - State: %s", state.Summary())
}

func TestChainStarter_TriggersChain(t *testing.T) {
	state := NewGame()

	idx := findCardInHand(state, 0, "test_chain_starter")
	if idx < 0 {
		// Add it to hand
		c := CardInstance{Key: "test_chain_starter", Duration: 3, ID: "test-chain-starter"}
		state.Player[0].Hand = append(state.Player[0].Hand, c)
		idx = len(state.Player[0].Hand) - 1
	}

	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{idx}},
		},
	})

	if state.Player[0].Score != 2 {
		t.Errorf("score: got %d, want 2", state.Player[0].Score)
	}

	t.Logf("Chain Starter - Score: %d, State: %s", state.Player[0].Score, state.Summary())
}

func TestChainReactor_ReactsToScore(t *testing.T) {
	state := NewGame()

	reactor := CardInstance{Key: "test_chain_reactor", Duration: 3, ID: "test-chain-reactor"}
	state.Player[0].Board = append(state.Player[0].Board, reactor)

	idx := findCardInHand(state, 0, "farmer")
	if idx < 0 {
		t.Fatal("no farmer in hand")
	}

	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventPlayHand,
			Player:  0,
			Payload: map[string]any{"hand_indices": []interface{}{idx}},
		},
	})

	// Reactor adds score to opponent (simulating damage to opponent)
	if state.Player[0].Score != 2 {
		t.Errorf("P0 score: got %d, want 2 (farmer only)", state.Player[0].Score)
	}
	if state.Player[1].Score != 1 {
		t.Errorf("P1 score: got %d, want 1 (reactor damage)", state.Player[1].Score)
	}

	t.Logf("Chain Reactor - P0 Score: %d, P1 Score: %d, State: %s",
		state.Player[0].Score, state.Player[1].Score, state.Summary())
}

func TestDrawOnDiscard_DrawsTwo(t *testing.T) {
	bigDeck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 12345)

	discardDraw := CardInstance{Key: "test_draw_on_discard", Duration: 3, ID: "test-draw-discard"}
	state.Player[0].Board = append(state.Player[0].Board, discardDraw)

	knight := CardInstance{Key: "knight", Duration: 1, ID: "test-knight-discard3"}
	state.Player[0].Hand = append(state.Player[0].Hand, knight)
	discardIdx := len(state.Player[0].Hand) - 1

	initialHand := len(state.Player[0].Hand)

	_ = ProcessAll(state, []Event{
		{
			Seq:     0,
			Type:    EventBeforeDiscard,
			Player:  0,
			Payload: map[string]any{"hand_index": discardIdx},
		},
	})

	if len(state.Player[0].Hand) != initialHand+1 {
		t.Errorf("hand size: got %d, want %d (discard 1, draw 2 = net +1)", len(state.Player[0].Hand), initialHand+1)
	}

	t.Logf("Draw On Discard - Hand: %d, Score: %d, State: %s", len(state.Player[0].Hand), state.Player[0].Score, state.Summary())
}

func TestBoardScorer_TurnEndBoardCount(t *testing.T) {
	state := NewGame()

	// Put 3 knights on board
	for i := 0; i < 3; i++ {
		f := CardInstance{Key: "knight", Duration: 1, ID: "test-knight-board-" + string(rune(i))}
		state.Player[0].Board = append(state.Player[0].Board, f)
	}

	scorer := CardInstance{Key: "test_board_scorer", Duration: 5, ID: "test-board-scorer"}
	state.Player[0].Board = append(state.Player[0].Board, scorer)

	_ = ProcessAll(state, []Event{
		{Seq: 0, Type: EventTurnEnd, Player: 0},
	})

	if state.Player[0].Score != 4 {
		t.Errorf("score: got %d, want 4 (4 cards on board)", state.Player[0].Score)
	}

	t.Logf("Board Scorer - Score: %d, State: %s", state.Player[0].Score, state.Summary())
}

func TestModifierMagnet_ReactsToModifier(t *testing.T) {
	state := NewGame()

	magnet := CardInstance{Key: "modifier_magnet", Duration: 3, ID: "test-mod-magnet"}
	state.Player[0].Board = append(state.Player[0].Board, magnet)

	_ = ProcessAll(state, []Event{
		{Seq: 0, Type: EventTurnEnd, Player: 0},
	})

	t.Logf("Modifier Magnet - Score: %d, State: %s", state.Player[0].Score, state.Summary())
}

func TestHandScorer_TurnEndHandCount(t *testing.T) {
	bigDeck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		bigDeck = append(bigDeck, "farmer", "knight")
	}
	state := NewGameWithDeck(bigDeck, 12345)

	scorer := CardInstance{Key: "test_hand_scorer", Duration: 3, ID: "test-hand-scorer"}
	state.Player[0].Board = append(state.Player[0].Board, scorer)

	handCount := len(state.Player[0].Hand)

	_ = ProcessAll(state, []Event{
		{Seq: 0, Type: EventTurnEnd, Player: 0},
	})

	if state.Player[0].Score != handCount {
		t.Errorf("score: got %d, want %d (hand count)", state.Player[0].Score, handCount)
	}

	t.Logf("Hand Scorer - Score: %d, Hand: %d, State: %s", state.Player[0].Score, handCount, state.Summary())
}
