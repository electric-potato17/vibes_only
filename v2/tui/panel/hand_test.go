package panel

import (
	"reflect"
	"testing"

	"github.com/phil/cardgame/v2/tui/api"
)

func handWorld(ids ...string) *api.GameState {
	g := &api.GameState{Phase: "play", CurrentTurn: 0}
	for _, id := range ids {
		g.Player[0].Hand = append(g.Player[0].Hand, api.Card{ID: id, Key: "farmer", Duration: 1})
	}
	return g
}

func TestToggleSelectsAndDeselectsByID(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)

	h.Toggle(g, 0) // select A
	if !reflect.DeepEqual(h.selectedIndices(g), []int{0}) {
		t.Errorf("sel = %v, want [0]", h.selectedIndices(g))
	}
	if !h.sel["A"] {
		t.Error("sel map missing A")
	}

	h.Toggle(g, 0) // deselect A
	if !reflect.DeepEqual(h.selectedIndices(g), []int{}) {
		t.Errorf("after deselect sel = %v, want []", h.selectedIndices(g))
	}
	if h.sel["A"] {
		t.Error("sel map still has A")
	}
}

// TestSelectionClearedOnNewHand: the turn-3 lockout regression — selections
// are per-turn intent; when the hand changes (played / drawn out / opponent
// effects), stale IDs must not survive and silently eat the 5-slot cap.
func TestSelectionClearedOnNewHand(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.Toggle(g, 0)
	h.Toggle(g, 1)
	if len(h.sel) != 2 {
		t.Fatalf("setup: sel = %v, want 2 selected", h.sel)
	}

	// Hand changes to a fresh set (new cards, possibly same IDs later).
	g.Player[0].Hand = []api.Card{{ID: "X", Key: "farmer"}, {ID: "Y", Key: "farmer"}}
	h.sync(g)
	if len(h.sel) != 0 {
		t.Errorf("sel not cleared on hand change: %v", h.sel)
	}

	// Selecting the new hand works at full capacity (was silently refused).
	h.Toggle(g, 0)
	h.Toggle(g, 1)
	if !reflect.DeepEqual(h.selectedIndices(g), []int{0, 1}) {
		t.Errorf("sel = %v, want [0 1]", h.selectedIndices(g))
	}
}

// TestSelectionSurvivesSameHand: within a turn the hand is stable, so
// selections survive re-syncs (shifts/swaps/draws into the same set).
func TestSelectionSurvivesSameHand(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.Toggle(g, 1)
	h.sync(g) // same IDs → no clear
	if len(h.sel) != 1 || !h.sel["B"] {
		t.Errorf("sel = %v, want [B] preserved", h.sel)
	}
}

func TestToggleRespectsCap(t *testing.T) {
	var ids []string
	for i := 0; i < 6; i++ {
		ids = append(ids, string(rune('A'+i)))
	}
	h := NewHand(0)
	g := handWorld(ids...)
	for i := range ids {
		h.Toggle(g, i)
	}
	if len(h.selectedIndices(g)) != maxHandPlay {
		t.Errorf("sel size = %d, want capped at %d", len(h.selectedIndices(g)), maxHandPlay)
	}
}

func TestMoveCaretClamped(t *testing.T) {
	h := NewHand(0)

	h.MoveCaret(5)
	h.clampCaret(3)
	if h.caret != 2 {
		t.Errorf("caret = %d, want 2 (clamped)", h.caret)
	}

	h.MoveCaret(-10)
	h.clampCaret(3)
	if h.caret != 0 {
		t.Errorf("caret = %d, want 0 (clamped)", h.caret)
	}
}

func TestCaretClampedOnEmptyHand(t *testing.T) {
	h := NewHand(0)
	h.MoveCaret(5)
	h.clampCaret(0)
	if h.caret != 0 {
		t.Errorf("empty hand caret = %d, want 0", h.caret)
	}
}

func TestDigitJumpAndToggle(t *testing.T) {
	h := NewHand(0)
	g := handWorld("A", "B", "C")
	h.HandleKey(g, "3")
	if h.caret != 2 || !h.sel["C"] {
		t.Errorf("caret=%d sel=%v, want caret=2 sel[C]=true", h.caret, h.sel)
	}
}

func TestFocusedCardReturnsFirstSelected(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)

	if h.FocusedCard(g) != nil {
		t.Error("empty sel → nil")
	}

	h.Toggle(g, 1) // select B
	c := h.FocusedCard(g)
	if c == nil || c.ID != "B" {
		t.Errorf("sel=[B] → %v, want B", c)
	}

	h.Toggle(g, 0) // select A too
	c = h.FocusedCard(g)
	if c == nil || c.ID != "A" {
		t.Errorf("sel=[A,B] → %v, want A (first in sorted order)", c)
	}
}

func TestFocusedCardFollowsIDNotIndex(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.Toggle(g, 1) // select B

	// Hand mutates: B removed
	g.Player[0].Hand = []api.Card{{ID: "A", Key: "farmer"}, {ID: "C", Key: "farmer"}}

	// Selection follows CARD ID, B is gone → nil
	c := h.FocusedCard(g)
	if c != nil {
		t.Errorf("selected card gone → %v, want nil", c)
	}
}

func TestShiftMovesCardInDisplayOrder(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.Toggle(g, 1) // select B

	h.Shift(g, +1) // B swaps with C

	// B moved to display index 2
	if !reflect.DeepEqual(h.selectedIndices(g), []int{2}) {
		t.Errorf("selectedIndices = %v, want [2] (B's new position)", h.selectedIndices(g))
	}
	// Selection still on B (by ID)
	if !h.sel["B"] || h.sel["C"] {
		t.Errorf("sel = %v, want [B]", h.sel)
	}
}

func TestShiftWraps(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.Toggle(g, 2) // select C

	h.Shift(g, +1) // wrap to index 0

	if !reflect.DeepEqual(h.selectedIndices(g), []int{0}) {
		t.Errorf("selectedIndices = %v, want [0]", h.selectedIndices(g))
	}
}

func TestSwapSelExchangesTwoSelected(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.Toggle(g, 0) // sel A
	h.Toggle(g, 2) // sel C

	h.SwapSel(g) // swap display positions

	// A and C exchanged in display order
	if !reflect.DeepEqual(h.selectedIndices(g), []int{0, 2}) {
		t.Errorf("selectedIndices = %v, want [0 2]", h.selectedIndices(g))
	}
	// Selections still A and C (by ID)
	if !h.sel["A"] || !h.sel["C"] || h.sel["B"] {
		t.Errorf("sel = %v, want [A C]", h.sel)
	}
}

func TestPlayPayloadReturnsOrder(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.Toggle(g, 1) // select B

	idx, order, ok := h.PlayPayload(g)
	if !ok {
		t.Fatal("play payload ok=false")
	}
	if !reflect.DeepEqual(idx, []int{1}) {
		t.Errorf("indices = %v, want [1]", idx)
	}
	if !reflect.DeepEqual(order, []string{"A", "B", "C"}) {
		t.Errorf("order = %v, want [A B C]", order)
	}
}

func TestPlayPayloadReturnsCustomOrderAfterShift(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.Toggle(g, 1) // select B
	h.Shift(g, +1) // B moves to display position 2

	idx, order, ok := h.PlayPayload(g)
	if !ok {
		t.Fatal("play payload ok=false")
	}
	if !reflect.DeepEqual(idx, []int{2}) {
		t.Errorf("indices = %v, want [2]", idx)
	}
	if !reflect.DeepEqual(order, []string{"A", "C", "B"}) {
		t.Errorf("order = %v, want [A C B]", order)
	}
}

func TestPlayPayloadGuards(t *testing.T) {
	mk := func() (*Hand, *api.GameState) {
		g := handWorld("A", "B")
		h := NewHand(0)
		h.Toggle(g, 0)
		return h, g
	}

	h, g := mk()
	g.CurrentTurn = 1
	if _, _, ok := h.PlayPayload(g); ok {
		t.Error("opponent turn → not ok")
	}

	h, g = mk()
	g.Phase = "game_over"
	if _, _, ok := h.PlayPayload(g); ok {
		t.Error("game_over → not ok")
	}

	h, g = mk()
	h.sel = map[string]bool{}
	if idx, order, ok := h.PlayPayload(g); !ok {
		t.Error("empty sel → not ok (pass must be allowed)")
	} else if len(idx) != 0 || len(order) == 0 {
		t.Errorf("empty sel pass → idx=%v order=%v", idx, order)
	}

	h, g = mk()
	g = handWorld("A", "B", "C", "D", "E", "F")
	h.sync(g) // adopt the 6-card hand first (sync clears stale selections)
	for _, id := range []string{"A", "B", "C", "D", "E", "F"} {
		h.sel[id] = true
	}
	if _, _, ok := h.PlayPayload(g); ok {
		t.Error("6 cards → not ok")
	}

	h, g = mk()
	idx, order, ok := h.PlayPayload(g)
	if !ok || !reflect.DeepEqual(idx, []int{0}) || !reflect.DeepEqual(order, []string{"A", "B"}) {
		t.Errorf("happy path idx=%v order=%v ok=%v, want [0] [A B] true", idx, order, ok)
	}
}

func TestEnterEmitsPlayAction(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.Toggle(g, 1)
	act := h.HandleKey(g, "enter")
	if act == nil || act.Type != "play_hand" {
		t.Fatalf("act = %+v, want play_hand", act)
	}
	idx := act.Payload["hand_indices"].([]int)
	order := act.Payload["hand_order"].([]string)
	if !reflect.DeepEqual(idx, []int{1}) {
		t.Errorf("indices = %v, want [1]", idx)
	}
	if !reflect.DeepEqual(order, []string{"A", "B", "C"}) {
		t.Errorf("order = %v, want [A B C]", order)
	}
}

func TestEnterPassOrPlay(t *testing.T) {
	g := handWorld("A", "B")
	h := NewHand(0)

	act := h.HandleKey(g, "enter")
	if act == nil || act.Type != "play_hand" {
		t.Fatalf("zero sel → %+v, want play_hand pass", act)
	}
	if idx := act.Payload["hand_indices"].([]int); len(idx) != 0 {
		t.Errorf("zero sel pass indices = %v, want []", idx)
	}

	h.Toggle(g, 0)
	act = h.HandleKey(g, "enter")
	if act == nil || act.Type != "play_hand" {
		t.Errorf("one sel → %+v, want play_hand", act)
	}
	if idx := act.Payload["hand_indices"].([]int); len(idx) != 1 {
		t.Errorf("one sel indices = %v, want [1]", idx)
	}

	// Two selected still plays (≤ maxHandPlay); no end_turn exists.
	h.Toggle(g, 1)
	if act := h.HandleKey(g, "enter"); act == nil || act.Type != "play_hand" {
		t.Errorf("two sel → %+v, want play_hand", act)
	}
}

func TestEmptyHandEnterPasses(t *testing.T) {
	g := &api.GameState{Phase: "play", CurrentTurn: 0}
	h := NewHand(0)
	for _, k := range []string{"left", "h", "right", "l", " ", "space", "1"} {
		beforeSel := map[string]bool{}
		for k, v := range h.sel {
			beforeSel[k] = v
		}
		beforeCaret := h.caret
		if act := h.HandleKey(g, k); act != nil {
			t.Errorf("%q on empty hand emitted %+v", k, act)
		}
		if !reflect.DeepEqual(h.sel, beforeSel) || h.caret != beforeCaret {
			t.Errorf("%q on empty hand mutated state", k)
		}
	}
	// enter on empty hand = pass (empty play_hand ends the turn).
	act := h.HandleKey(g, "enter")
	if act == nil || act.Type != "play_hand" {
		t.Errorf("enter on empty hand = %+v, want play_hand pass", act)
	}
	// e no longer does anything (no separate end turn).
	if act := h.HandleKey(g, "e"); act != nil {
		t.Errorf("e on empty hand = %+v, want nil", act)
	}
}

func TestNilWorldNoPanic(t *testing.T) {
	h := NewHand(0)
	h.Toggle(nil, 0)
	h.MoveCaret(3)
	h.Shift(nil, 1)
	h.SwapSel(nil)
	if c := h.FocusedCard(nil); c != nil {
		t.Errorf("FocusedCard(nil) = %+v, want nil", c)
	}
	if _, _, ok := h.PlayPayload(nil); ok {
		t.Error("PlayPayload(nil) must not report ok")
	}
}
