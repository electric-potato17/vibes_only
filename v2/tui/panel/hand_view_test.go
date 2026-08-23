package panel

import (
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/phil/cardgame/v2/tui/api"
)

// TestArrowsNavigate: no selection, right×3 moves caret 3.
func TestArrowsNavigate(t *testing.T) {
	g := handWorld("A", "B", "C", "D")
	h := NewHand(0)
	for i := 0; i < 3; i++ {
		if act := h.HandleKey(g, "right"); act != nil {
			t.Fatalf("right emitted %+v, want nil", act)
		}
	}
	if pmod(h.caret, 4) != 3 {
		t.Errorf("caret = %d, want 3", pmod(h.caret, 4))
	}
}

// TestShiftVsCaretModes: identical keypress, different behavior by sel count.
func TestShiftVsCaretModes(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.HandleKey(g, "right") // caret=1, nothing selected → caret mode
	h.HandleKey(g, "l")     // still caret mode
	if pmod(h.caret, 3) != 2 {
		t.Fatalf("caret = %d, want 2 in unselected mode", pmod(h.caret, 3))
	}

	h2 := NewHand(0)
	h2.Toggle(g, 0) // select A
	h2.HandleKey(g, "l")
	order, _ := dispIDs(h2, g)
	if !reflect.DeepEqual(order, []string{"B", "A", "C"}) {
		t.Errorf("shift mode order = %v, want [B A C]", order)
	}
	if pmod(h2.caret, 3) != 0 {
		t.Errorf("shift moved caret to %d, want 0", pmod(h2.caret, 3))
	}
}

// TestEnterEmits: valid state returns play_hand with display indices + order.
func TestEnterEmits(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.Toggle(g, 2) // select C
	h.Shift(g, -1) // C now displays at position 1
	act := h.HandleKey(g, "enter")
	if act == nil {
		t.Fatal("enter emitted nil, want play_hand")
	}
	if act.Type != "play_hand" || act.Player != 0 {
		t.Fatalf("action = %+v, want P0 play_hand", act)
	}
	idx := act.Payload["hand_indices"].([]int)
	order := act.Payload["hand_order"].([]string)
	if !reflect.DeepEqual(idx, []int{1}) {
		t.Errorf("hand_indices = %v, want [1] (C's current display spot)", idx)
	}
	if !reflect.DeepEqual(order, []string{"A", "C", "B"}) {
		t.Errorf("hand_order = %v, want [A C B]", order)
	}
}

// TestEnterBlockedOffTurn: nil action when opponent's turn or game over.
func TestEnterBlockedOffTurn(t *testing.T) {
	g := handWorld("A", "B")
	h := NewHand(0)
	h.Toggle(g, 0)

	blocked := *g
	blocked.CurrentTurn = 1
	if act := h.HandleKey(&blocked, "enter"); act != nil {
		t.Errorf("opponent's turn emitted %+v", act)
	}

	over := *g
	over.Phase = "game_over"
	if act := h.HandleKey(&over, "enter"); act != nil {
		t.Errorf("game_over emitted %+v", act)
	}
}

// TestDigitSelect: "3" toggles third card and parks the caret there.
func TestDigitSelect(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.HandleKey(g, "3")
	if pmod(h.caret, 3) != 2 {
		t.Errorf("caret = %d, want 2", pmod(h.caret, 3))
	}
	if !reflect.DeepEqual(h.live(g), []string{"C"}) {
		t.Errorf("sel = %v, want [C]", h.live(g))
	}
	// Digit beyond the hand size is ignored entirely.
	h9 := NewHand(0)
	if act := h9.HandleKey(handWorld("A"), "9"); act != nil || len(h9.live(handWorld("A"))) != 0 {
		t.Error("digit beyond hand size must be inert")
	}
}

// TestEndTurnEmit: e emits end_turn with ≤1 selected; not with 2.
func TestEndTurnEmit(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	act := h.HandleKey(g, "e")
	if act == nil || act.Type != "end_turn" {
		t.Fatalf("e with clean selection = %+v, want end_turn", act)
	}

	h.Toggle(g, 0)
	h.Toggle(g, 1)
	if act := h.HandleKey(g, "e"); act != nil {
		t.Errorf("e with two selected emitted %+v, want nil", act)
	}
}

// TestEmptyHandNoOps: with no cards every key except e is inert (e still
// ends the turn — that's how an empty hand draws).
func TestEmptyHandNoOps(t *testing.T) {
	g := &api.GameState{Phase: "play", CurrentTurn: 0}
	h := NewHand(0)
	for _, k := range []string{"left", "h", "right", "l", " ", "space", "x", "enter", "1"} {
		before := *h
		if act := h.HandleKey(g, k); act != nil {
			t.Errorf("%q on empty hand emitted %+v", k, act)
		}
		if !reflect.DeepEqual(before.sel, h.sel) || before.caret != h.caret {
			t.Errorf("%q on empty hand mutated state", k)
		}
	}
	out := ansi.Strip(h.View(g, 40, 4))
	if !strings.Contains(out, "(empty — end turn to draw)") {
		t.Errorf("empty-hand view = %q, want hint", out)
	}
	// e passes through to the guard and emits end_turn on my turn.
	if act := h.HandleKey(g, "e"); act == nil || act.Type != "end_turn" {
		t.Errorf("e on empty hand = %+v, want end_turn", act)
	}
}

// TestHandPanelInterfaces: Hand satisfies Panel + Activatable (compile-time
// assertions exist in hand_view.go; this exercises them dynamically).
func TestHandPanelInterfaces(t *testing.T) {
	var p Panel = NewHand(0)
	g := handWorld("A")
	if p.View(g, 40, 6) == "" { // non-empty render
		t.Error("View returned empty string for a non-empty hand")
	}
	type activatable interface{ Active(*api.GameState) bool }
	if a, ok := p.(activatable); !ok || !a.Active(g) {
		t.Error("Hand should be Activatable and active with cards")
	}
}
