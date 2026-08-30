package game

import (
	"testing"
)

// ─── Consolidated Stall Regression Tests ─────────────────────────────────
// All tests are table-driven. The economy stall is FIXED in current engine:
// subset hand_order now appends unmatched cards (not truncate), preventing
// zero-value cards that broke farmer/knight hooks.

// TestStall_EconomyReachesGameOver verifies economy deck reaches game_over
// with both stored-log (subset) and mover (full) hand_order shapes.
func TestStall_EconomyReachesGameOver(t *testing.T) {
	tests := []struct {
		name      string
		deckFn    func() []string
		buildFn   func([]string, int64, int) []Event
		maxTurns  int
		expectWin bool
	}{
		{
			name:      "economy_subset_hand_order",
			deckFn:    deckEconomy,
			buildFn:   buildStoredLogEvents,
			maxTurns:  60,
			expectWin: true,
		},
		{
			name:      "economy_full_hand_order",
			deckFn:    deckEconomy,
			buildFn:   buildMoverEvents,
			maxTurns:  100,
			expectWin: true,
		},
		{
			name:      "modifiers_subset_hand_order",
			deckFn:    deckModifiers,
			buildFn:   buildStoredLogEvents,
			maxTurns:  60,
			expectWin: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			seed := int64(12345)
			deck := tc.deckFn()
			events := tc.buildFn(deck, seed, tc.maxTurns)
			gs := replayOnFresh(deck, seed, events)

			if tc.expectWin {
				if gs.Phase != PhaseGameOver {
					t.Fatalf("REGRESSION: %s STALLS at turn %d (scores P0=%d P1=%d)",
						tc.name, gs.Turn, gs.Player[0].Score, gs.Player[1].Score)
				}
				t.Logf("%s: game_over at turn %d, winner=%d, scores P0=%d P1=%d",
					tc.name, gs.Turn, gs.Winner, gs.Player[0].Score, gs.Player[1].Score)
			}
		})
	}
}

// TestStall_HandOrderShapes tests the three hand_order shapes:
// A: full identity (moverEvent)
// B: subset = only played IDs (stored log)
// C: subset + held-card reorder (new TUI behavior)
func TestStall_HandOrderShapes(t *testing.T) {
	tests := []struct {
		name       string
		buildOrder func([]CardInstance, []int) []interface{}
		handIndices []int
	}{
		{
			name: "A_full_identity",
			buildOrder: func(hand []CardInstance, playedIndices []int) []interface{} {
				order := make([]interface{}, len(hand))
				for i, c := range hand {
					order[i] = c.ID
				}
				return order
			},
			handIndices: []int{0, 1, 2, 3, 4},
		},
		{
			name: "B_subset_played_only",
			buildOrder: func(hand []CardInstance, playedIndices []int) []interface{} {
				order := make([]interface{}, len(playedIndices))
				for i, idx := range playedIndices {
					order[i] = hand[idx].ID
				}
				return order
			},
			handIndices: []int{0, 1, 2, 3, 4},
		},
		{
			name: "C_subset_then_held_reorder",
			buildOrder: func(hand []CardInstance, playedIndices []int) []interface{} {
				playedSet := make(map[int]bool)
				for _, idx := range playedIndices {
					playedSet[idx] = true
				}
				var order []interface{}
				for _, idx := range playedIndices {
					order = append(order, hand[idx].ID)
				}
				for i, c := range hand {
					if !playedSet[i] {
						order = append(order, c.ID)
					}
				}
				return order
			},
			handIndices: []int{0, 1, 2, 3, 4},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			seed := int64(12345)
			deck := deckEconomy()
			gs := NewGameWithDeck(deck, seed)

			events := []Event{makeGameStartEvent(seed, deck)}

			player := gs.CurrentTurn
			hand := gs.Player[player].Hand
			preHandLen := len(hand)

			order := tc.buildOrder(hand, tc.handIndices)
			indices := make([]interface{}, len(tc.handIndices))
			for i, idx := range tc.handIndices {
				indices[i] = float64(idx)
			}

			ev := Event{
				Seq:     1,
				Type:    EventPlayHand,
				Player:  player,
				Detail:  "play_hand",
				Payload: map[string]any{"hand_indices": indices, "hand_order": order},
			}
			events = append(events, ev)

			_ = ProcessAll(gs, events)

			postHand := gs.Player[player].Hand

			// (i) no zero-value cards
			for i, c := range postHand {
				if c.Key == "" {
					t.Fatalf("ZERO-VALUE CARD at index %d: %+v", i, c)
				}
			}

			// (ii) all unplayed cards from original hand are present
			playedSet := make(map[int]bool)
			for _, idx := range tc.handIndices {
				if idx >= 0 && idx < preHandLen {
					playedSet[idx] = true
				}
			}
			for i := range preHandLen {
				if !playedSet[i] {
					found := false
					for _, c := range postHand {
						if c.ID == hand[i].ID {
							found = true
							break
						}
					}
					if !found {
						t.Fatalf("UNPLAYED CARD LOST: original hand[%d]=%s (ID=%s)", i, hand[i].Key, hand[i].ID)
					}
				}
			}

			// (iii) played cards in discard
			for _, idx := range tc.handIndices {
				if idx >= 0 && idx < preHandLen {
					foundInDiscard := false
					for _, key := range gs.Discard {
						if key == hand[idx].Key {
							foundInDiscard = true
							break
						}
					}
					if !foundInDiscard {
						t.Fatalf("PLAYED CARD NOT IN DISCARD: hand[%d]=%s", idx, hand[idx].Key)
					}
				}
			}

			// (iv) hand length accounting for draws
			coachCount := 0
			for _, idx := range tc.handIndices {
				if idx >= 0 && idx < preHandLen && hand[idx].Key == "coach" {
					coachCount++
				}
			}
			expectedLen := preHandLen - len(tc.handIndices) + coachCount
			if len(postHand) != expectedLen {
				t.Fatalf("HAND LENGTH MISMATCH: got %d, expected %d", len(postHand), expectedLen)
			}

			t.Logf("%s: OK - hand=%d, score=%d, discard=%d", tc.name, len(postHand), gs.Player[player].Score, len(gs.Discard))
		})
	}
}

// TestStall_Float64Indices tests float64 indices (JSON-decoded) vs int.
func TestStall_Float64Indices(t *testing.T) {
	tests := []struct {
		name      string
		indicesFn func(int) []interface{}
	}{
		{
			name: "float64_indices",
			indicesFn: func(maxPlay int) []interface{} {
				indices := make([]interface{}, maxPlay)
				for i := 0; i < maxPlay; i++ {
					indices[i] = float64(i)
				}
				return indices
			},
		},
		{
			name: "int_indices",
			indicesFn: func(maxPlay int) []interface{} {
				indices := make([]interface{}, maxPlay)
				for i := 0; i < maxPlay; i++ {
					indices[i] = i
				}
				return indices
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			seed := int64(12345)
			deck := deckEconomy()
			gs := NewGameWithDeck(deck, seed)

			events := []Event{makeGameStartEvent(seed, deck)}

			player := gs.CurrentTurn
			hand := gs.Player[player].Hand
			maxPlay := min(5, len(hand))

			indices := tc.indicesFn(maxPlay)
			order := make([]interface{}, len(hand))
			for i, c := range hand {
				order[i] = c.ID
			}

			ev := Event{
				Seq:     1,
				Type:    EventPlayHand,
				Player:  player,
				Detail:  "play_hand",
				Payload: map[string]any{"hand_indices": indices, "hand_order": order},
			}
			events = append(events, ev)

			_ = ProcessAll(gs, events)

			if gs.Player[player].Score == 0 {
				t.Fatalf("%s: score is 0 after play_hand", tc.name)
			}
			expectedHandSize := len(hand) - maxPlay + 2 // 2 coaches draw
			if len(gs.Player[player].Hand) != expectedHandSize {
				t.Fatalf("%s: hand size %d, expected %d", tc.name, len(gs.Player[player].Hand), expectedHandSize)
			}
			t.Logf("%s: OK - score=%d, hand=%d", tc.name, gs.Player[player].Score, len(gs.Player[player].Hand))
		})
	}
}

// TestStall_NoZeroValueCards scans for zero-value cards during replay.
func TestStall_NoZeroValueCards(t *testing.T) {
	seed := int64(12345)
	deck := deckEconomy()
	events := buildStoredLogEvents(deck, seed, 60)
	gs := replayOnFresh(deck, seed, events)

	// Scan both players' Hand, Board for zero-value cards
	for p := 0; p < 2; p++ {
		for i, c := range gs.Player[p].Hand {
			if c.Key == "" {
				t.Fatalf("ZERO-VALUE CARD IN HAND: player %d, hand[%d] ID=%s", p, i, c.ID)
			}
		}
		for i, c := range gs.Player[p].Board {
			if c.Key == "" {
				t.Fatalf("ZERO-VALUE CARD ON BOARD: player %d, board[%d] ID=%s", p, i, c.ID)
			}
		}
	}
	t.Logf("NO ZERO-VALUE CARDS FOUND. Final: turn=%d, scores=%d/%d", gs.Turn, gs.Player[0].Score, gs.Player[1].Score)
}

// TestStall_DiscardReorderPlay tests the discard → reorder → play sequence.
func TestStall_DiscardReorderPlay(t *testing.T) {
	deck := make([]string, 0, 50)
	for i := 0; i < 25; i++ {
		deck = append(deck, "farmer", "knight")
	}
	seed := int64(42)
	gs := NewGameWithDeck(deck, seed)

	hand := gs.Player[0].Hand
	if len(hand) < 3 {
		t.Fatalf("need hand cards, got %d", len(hand))
	}

	// Capture expected values BEFORE ProcessAll modifies the underlying array
	expectedFirstAfterDiscardAndPlay := hand[2].ID
	discardIdx := 1
	discardedCard := hand[discardIdx]
	discardedKey := discardedCard.Key
	discardedID := discardedCard.ID
	playedCard := hand[0]
	playedKey := playedCard.Key
	preHandLen := len(hand)

	var order []interface{}
	for i, c := range hand {
		if i == discardIdx {
			continue
		}
		order = append(order, c.ID)
	}

	events := []Event{
		makeGameStartEvent(seed, deck),
		{
			Seq:    1,
			Type:   EventPlayHand,
			Player: 0,
			Payload: map[string]any{
				"discard_indices": []interface{}{float64(discardIdx)},
				"hand_order":      order,
				"hand_indices":    []interface{}{float64(0)},
			},
		},
	}

	_ = ProcessAll(gs, events)

	// (i) discarded card in discard pile
	foundInDiscard := false
	for _, key := range gs.Discard {
		if key == discardedKey {
			foundInDiscard = true
			break
		}
	}
	if !foundInDiscard {
		t.Fatalf("DISCARDED CARD NOT IN DISCARD: key=%s, discard=%v", discardedKey, gs.Discard)
	}

	// Check hand doesn't contain discarded card
	for _, c := range gs.Player[0].Hand {
		if c.ID == discardedID {
			t.Fatalf("DISCARDED CARD STILL IN HAND: %s", c.ID)
		}
	}

	// (ii) held card order preserved
	if len(gs.Player[0].Hand) > 0 {
		if gs.Player[0].Hand[0].ID != expectedFirstAfterDiscardAndPlay {
			t.Fatalf("HELD CARD ORDER WRONG: expected %s, got %s", expectedFirstAfterDiscardAndPlay, gs.Player[0].Hand[0].ID)
		}
	}

	// (iii) played card scored
	if gs.Player[0].Score == 0 {
		t.Fatalf("PLAYED CARD DID NOT SCORE: score=0 (played %s)", playedKey)
	}

	// (iv) hand length
	coachCount := 0
	if playedCard.Key == "coach" {
		coachCount = 1
	}
	expectedHandLen := preHandLen - 2 + coachCount
	if len(gs.Player[0].Hand) != expectedHandLen {
		t.Fatalf("HAND LENGTH WRONG: got %d, expected %d (pre=%d, coach=%d)", len(gs.Player[0].Hand), expectedHandLen, preHandLen, coachCount)
	}

	t.Logf("DISCARD+REORDER OK: score=%d, hand=%d, discard=%d", gs.Player[0].Score, len(gs.Player[0].Hand), len(gs.Discard))
}

// TestStall_SalvagerChainBug documents the EventDiscard hook bug in play_hand.
func TestStall_SalvagerChainBug(t *testing.T) {
	deck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		deck = append(deck, "farmer", "salvager")
	}
	seed := int64(123)
	gs := NewGameWithDeck(deck, seed)

	salvagerIdx := -1
	for i, c := range gs.Player[0].Hand {
		if c.Key == "salvager" {
			salvagerIdx = i
			break
		}
	}
	if salvagerIdx == -1 {
		t.Fatalf("No salvager in hand: %v", gs.Player[0].Hand)
	}

	farmerIdx := -1
	for i, c := range gs.Player[0].Hand {
		if c.Key == "farmer" && i != salvagerIdx {
			farmerIdx = i
			break
		}
	}
	if farmerIdx == -1 {
		t.Fatalf("No farmer to discard")
	}

	initialHandLen := len(gs.Player[0].Hand)

	var order []interface{}
	order = append(order, gs.Player[0].Hand[salvagerIdx].ID)
	for i, c := range gs.Player[0].Hand {
		if i != salvagerIdx && i != farmerIdx && len(order) < 5 {
			order = append(order, c.ID)
		}
	}

	events := []Event{
		makeGameStartEvent(seed, deck),
		{
			Seq:    1,
			Type:   EventPlayHand,
			Player: 0,
			Payload: map[string]any{
				"discard_indices": []interface{}{float64(farmerIdx)},
				"hand_order":      order,
				"hand_indices":    []interface{}{float64(0)},
			},
		},
	}

	_ = ProcessAll(gs, events)

	// BUG: salvager draw doesn't fire because runCardTriggers uses play_hand event type,
	// not EventDiscard. The salvager hook is registered for EventDiscard but never triggers.
	actualLen := len(gs.Player[0].Hand)
	expectedLenWorking := initialHandLen - 1
	expectedLenBuggy := initialHandLen - 2

	if actualLen == expectedLenBuggy {
		t.Logf("SALVAGER CHAIN BUG CONFIRMED: hand len %d (expected %d with working salvager, got %d without)",
			actualLen, expectedLenWorking, expectedLenBuggy)
		t.Log("Known bug: EventDiscard hooks don't fire in play_hand because runCardTriggers uses play_hand event type")
	} else if actualLen == expectedLenWorking {
		t.Logf("SALVAGER CHAIN WORKING: hand len %d", actualLen)
	} else {
		t.Fatalf("UNEXPECTED HAND LEN: got %d, expected %d (working) or %d (buggy)", actualLen, expectedLenWorking, expectedLenBuggy)
	}

	t.Logf("Discard: %v, Score: %d", gs.Discard, gs.Player[0].Score)
}

// TestStall_GhostRegistration tests ghost registration on discard.
func TestStall_GhostRegistration(t *testing.T) {
	deck := make([]string, 0, 40)
	for i := 0; i < 20; i++ {
		deck = append(deck, "farmer", "knight")
	}
	seed := int64(42)
	gs := NewGameWithDeck(deck, seed)

	testCard := CardInstance{Key: "farmer", Duration: 2, ID: "test-farmer-ghost"}
	gs.Player[0].Hand = append(gs.Player[0].Hand, testCard)
	idx := len(gs.Player[0].Hand) - 1

	events := []Event{
		{Seq: 0, Type: EventGameStart, Player: -1, Detail: "game started"},
		{
			Seq:     1,
			Type:    EventDiscard,
			Player:  0,
			Payload: map[string]any{"hand_index": idx},
		},
	}

	_ = ProcessAll(gs, events)

	farmerGhosts := 0
	for _, g := range gs.Ghosts {
		if g.CardKey == "farmer" && g.Player == 0 {
			farmerGhosts++
		}
	}
	if farmerGhosts != 5 {
		t.Fatalf("Expected 5 farmer ghosts, got %d", farmerGhosts)
	}

	farmerIdx := -1
	for i, c := range gs.Player[0].Hand {
		if c.Key == "farmer" {
			farmerIdx = i
			break
		}
	}
	if farmerIdx == -1 {
		t.Fatal("no farmer in hand")
	}

	playEv := Event{
		Seq:     2,
		Type:    EventPlayHand,
		Player:  0,
		Detail:  "play_hand",
		Payload: map[string]any{"hand_indices": []interface{}{float64(farmerIdx)}, "hand_order": []interface{}{}},
	}
	events = append(events, playEv)
	_ = ProcessAll(gs, []Event{playEv})

	t.Logf("GHOST REGISTRATION: %d ghosts after discard", len(gs.Ghosts))
}

// TestStall_ModCards tests modifier cards (no hooks, score 0).
func TestStall_ModCards(t *testing.T) {
	deck := []string{"mod_plus1", "farmer", "farmer", "farmer", "farmer", "farmer", "farmer", "farmer", "farmer", "farmer"}
	fullDeck := append([]string{}, deck...)
	fullDeck = append(fullDeck, deck...)
	seed := int64(123)
	gs := NewGameWithDeck(fullDeck, seed)

	modIdx := -1
	for i, c := range gs.Player[0].Hand {
		if c.Key == "mod_plus1" {
			modIdx = i
			break
		}
	}
	if modIdx == -1 {
		t.Fatalf("No mod_plus1 in hand: %v", gs.Player[0].Hand)
	}

	initialScore := gs.Player[0].Score
	initialHandLen := len(gs.Player[0].Hand)

	var order []interface{}
	for _, c := range gs.Player[0].Hand {
		order = append(order, c.ID)
	}

	events := []Event{
		makeGameStartEvent(seed, fullDeck),
		{
			Seq:    1,
			Type:   EventPlayHand,
			Player: 0,
			Payload: map[string]any{
				"hand_indices": []interface{}{float64(modIdx)},
				"hand_order":   order,
			},
		},
	}

	_ = ProcessAll(gs, events)

	if len(gs.Player[0].Hand) != initialHandLen-1 {
		t.Fatalf("Mod card not removed from hand: got %d, expected %d", len(gs.Player[0].Hand), initialHandLen-1)
	}
	if gs.Player[0].Score != initialScore {
		t.Fatalf("Mod card changed score: got %d, expected %d", gs.Player[0].Score, initialScore)
	}
	if gs.Phase != PhaseExecuting {
		t.Fatalf("Game phase changed: got %s, expected executing", gs.Phase)
	}

	t.Logf("MOD CARD PLAY OK: score unchanged (%d), hand=%d, phase=%s", gs.Player[0].Score, len(gs.Player[0].Hand), gs.Phase)
}

// TestStall_PassForever tests infinite passes with no win condition.
func TestStall_PassForever(t *testing.T) {
	deck := deckEconomy()
	seed := int64(12345)
	gs := NewGameWithDeck(deck, seed)
	_ = ProcessAll(gs, []Event{makeGameStartEvent(seed, deck)})

	// Play a few turns
	for turn := 1; turn <= 5; turn++ {
		player := gs.CurrentTurn
		hand := gs.Player[player].Hand
		maxPlay := min(5, len(hand))
		playedIDs := make([]interface{}, maxPlay)
		for i := 0; i < maxPlay; i++ {
			playedIDs[i] = hand[i].ID
		}
		indices := make([]interface{}, maxPlay)
		for i := 0; i < maxPlay; i++ {
			indices[i] = float64(i)
		}
		ev := Event{Seq: turn, Type: EventPlayHand, Player: player, Detail: "play_hand", Payload: map[string]any{"hand_indices": indices, "hand_order": playedIDs}}
		_ = ProcessAll(gs, []Event{ev})
	}

	// 50 empty passes
	for turn := 6; turn <= 55; turn++ {
		player := gs.CurrentTurn
		ev := Event{Seq: turn, Type: EventPlayHand, Player: player, Detail: "play_hand", Payload: map[string]any{"hand_indices": []interface{}{}, "hand_order": []interface{}{}}}
		_ = ProcessAll(gs, []Event{ev})

		if gs.Phase == PhaseGameOver {
			t.Fatalf("UNEXPECTED: game_over on pass at turn %d", turn)
		}
	}

	if gs.Phase != PhaseExecuting {
		t.Fatalf("Expected phase=executing, got %s", gs.Phase)
	}
	if gs.Player[0].Score+gs.Player[1].Score == 0 {
		t.Fatalf("Scores should not be zero after initial play")
	}
	t.Log("PASS-FOREVER CONFIRMED: game spins indefinitely with no win condition")
}

// TestStall_PolicyProposal documents the proposed game-over policy.
func TestStall_PolicyProposal(t *testing.T) {
	t.Log("POLICY ANALYSIS:")
	t.Log("  - Deck exhaustion: NOT a terminal condition (reshuffle exists in handleTurnEnd)")
	t.Log("  - Pass-forever: POSSIBLE - no max turns, no consecutive-pass limit")
	t.Log("  - Modifiers deck: CAN reach 20 (72 potential) but may stall due to mod cards")
	t.Log("  - Economy deck: CAN reach 20 but stalls with subset hand_order")

	proposal := "Add MaxTurns config (default 100) - game_over when turn >= MaxTurns, highest score wins"
	t.Logf("PROPOSAL: %s", proposal)
}