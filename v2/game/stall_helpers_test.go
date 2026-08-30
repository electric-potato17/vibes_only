package game

import (
	"strconv"
)

// ─── Shared Helpers for Stall Reproduction ───────────────────────────────
// These helpers are FROZEN after Phase 0. Later phases READ them but must NOT
// change them. If a phase needs a new helper, add it locally in its own file.

// deckEconomy returns the starter_economy deck composition (doubled to 52 cards)
// as defined in api/server.go presetCatalog:
//   "farmer": 14, "gardener": 4, "coach": 3, "salvager": 3, "veteran": 2
// Sum = 26 * 2 = 52
func deckEconomy() []string {
	return []string{
		"farmer", "farmer", "farmer", "farmer", "farmer",
		"farmer", "farmer", "farmer", "farmer", "farmer",
		"farmer", "farmer", "farmer", "farmer", // 14
		"gardener", "gardener", "gardener", "gardener", // 4
		"coach", "coach", "coach", // 3
		"salvager", "salvager", "salvager", // 3
		"veteran", "veteran", // 2
		// doubled
		"farmer", "farmer", "farmer", "farmer", "farmer",
		"farmer", "farmer", "farmer", "farmer", "farmer",
		"farmer", "farmer", "farmer", "farmer", // 14
		"gardener", "gardener", "gardener", "gardener", // 4
		"coach", "coach", "coach", // 3
		"salvager", "salvager", "salvager", // 3
		"veteran", "veteran", // 2
	}
}

// deckModifiers returns the starter_modifiers deck composition (doubled)
// as defined in api/server.go presetCatalog:
//   "knight": 8, "farmer": 6, "mod_plus1": 3, "mod_delete": 2,
//   "mod_copy": 2, "mod_reroll": 2
// Sum = 23 * 2 = 46
// Source: api/server.go lines ~550-560 (presetCatalog)
func deckModifiers() []string {
	return []string{
		"knight", "knight", "knight", "knight",
		"knight", "knight", "knight", "knight", // 8
		"farmer", "farmer", "farmer", "farmer", "farmer", "farmer", // 6
		"mod_plus1", "mod_plus1", "mod_plus1", // 3
		"mod_delete", "mod_delete", // 2
		"mod_copy", "mod_copy", // 2
		"mod_reroll", "mod_reroll", // 2
		// doubled
		"knight", "knight", "knight", "knight",
		"knight", "knight", "knight", "knight", // 8
		"farmer", "farmer", "farmer", "farmer", "farmer", "farmer", // 6
		"mod_plus1", "mod_plus1", "mod_plus1", // 3
		"mod_delete", "mod_delete", // 2
		"mod_copy", "mod_copy", // 2
		"mod_reroll", "mod_reroll", // 2
	}
}

// moverEvent constructs the exact play_hand payload the server mover sends:
// - hand_indices = [0..min(5,len(hand))-1] as []interface{} of float64
// - hand_order = ALL hand card IDs in current order (identity reorder)
// - detail = "play_hand"
func moverEvent(gs *GameState, player int) Event {
	hand := gs.Player[player].Hand
	maxPlay := min(5, len(hand))
	indices := make([]interface{}, maxPlay)
	for i := 0; i < maxPlay; i++ {
		indices[i] = float64(i)
	}
	order := make([]interface{}, len(hand))
	for i, c := range hand {
		order[i] = c.ID
	}
	return Event{
		Type:    EventPlayHand,
		Player:  player,
		Detail:  "play_hand",
		Payload: map[string]any{"hand_indices": indices, "hand_order": order},
	}
}

// min helper
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// makeGameStartEvent creates a game_start event with the given seed and deck.
// The shuffle_seed is a STRING (to preserve int64 precision in JSON).
func makeGameStartEvent(seed int64, deck []string) Event {
	return Event{
		Seq:     0,
		Type:    EventGameStart,
		Player:  -1,
		Detail:  "game started",
		Payload: map[string]any{"shuffle_seed": strconv.FormatInt(seed, 10), "deck": deck},
	}
}

// buildStoredLogEvents builds a stored-log shaped event sequence (subset hand_order).
func buildStoredLogEvents(deck []string, seed int64, maxTurns int) []Event {
	buildGS := NewGameWithDeck(deck, seed)
	_ = ProcessAll(buildGS, []Event{makeGameStartEvent(seed, deck)})

	var events []Event
	events = append(events, makeGameStartEvent(seed, deck))

	for turn := 1; turn <= maxTurns; turn++ {
		player := buildGS.CurrentTurn
		hand := buildGS.Player[player].Hand
		if len(hand) == 0 {
			ev := Event{
				Seq:     turn,
				Type:    EventPlayHand,
				Player:  player,
				Detail:  "play_hand",
				Payload: map[string]any{"hand_indices": []interface{}{}, "hand_order": []interface{}{}},
			}
			events = append(events, ev)
			_ = ProcessAll(buildGS, []Event{ev})
			continue
		}

		maxPlay := min(5, len(hand))
		playedIDs := make([]interface{}, maxPlay)
		for i := 0; i < maxPlay; i++ {
			playedIDs[i] = hand[i].ID
		}
		indices := make([]interface{}, maxPlay)
		for i := 0; i < maxPlay; i++ {
			indices[i] = float64(i)
		}

		ev := Event{
			Seq:     turn,
			Type:    EventPlayHand,
			Player:  player,
			Detail:  "play_hand",
			Payload: map[string]any{"hand_indices": indices, "hand_order": playedIDs},
		}
		events = append(events, ev)
		_ = ProcessAll(buildGS, []Event{ev})
	}
	return events
}

// buildMoverEvents builds a mover-shaped event sequence (full hand_order).
func buildMoverEvents(deck []string, seed int64, maxTurns int) []Event {
	buildGS := NewGameWithDeck(deck, seed)
	_ = ProcessAll(buildGS, []Event{makeGameStartEvent(seed, deck)})

	var events []Event
	events = append(events, makeGameStartEvent(seed, deck))

	for turn := 1; turn <= maxTurns; turn++ {
		player := buildGS.CurrentTurn
		ev := moverEvent(buildGS, player)
		ev.Seq = turn
		events = append(events, ev)
		_ = ProcessAll(buildGS, []Event{ev})
		if buildGS.Phase == PhaseGameOver {
			break
		}
	}
	return events
}

// replayOnFresh replays events on a fresh game state.
func replayOnFresh(deck []string, seed int64, events []Event) *GameState {
	gs := NewGameWithDeck(deck, seed)
	_ = ProcessAll(gs, events)
	return gs
}