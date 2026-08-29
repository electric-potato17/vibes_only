package panel

import (
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/phil/cardgame/v2/tui/api"
)

func TestArrowsNavigate(t *testing.T) {
	h := NewHand(0)
	g := handWorld("A", "B", "C", "D")
	for i := 0; i < 3; i++ {
		if act := h.HandleKey(g, "right"); act != nil {
			t.Fatalf("right emitted %+v, want nil", act)
		}
	}
	if h.caret != 3 {
		t.Errorf("caret = %d, want 3", h.caret)
	}
}

func TestShiftVsCaretModes(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.HandleKey(g, "right") // caret=1, nothing selected → caret mode
	h.HandleKey(g, "l")     // still caret mode
	if h.caret != 2 {
		t.Errorf("caret = %d, want 2 in unselected mode", h.caret)
	}

	h2 := NewHand(0)
	h2.Toggle(g, 0)      // select A
	h2.HandleKey(g, ">") // shift right with new key
	hand := h2.sortedHand()
	order := make([]string, len(hand))
	for i, c := range hand {
		order[i] = c.ID
	}
	if !reflect.DeepEqual(order, []string{"B", "A", "C"}) {
		t.Errorf("shift mode order = %v, want [B A C]", order)
	}
	if h2.caret != 0 {
		t.Errorf("shift moved caret to %d, want 0", h2.caret)
	}

	// Verify left/right/h/l still move caret even when selected
	h3 := NewHand(0)
	h3.Toggle(g, 0) // select A
	h3.HandleKey(g, "right")
	if h3.caret != 1 {
		t.Errorf("right with selection moved caret to %d, want 1", h3.caret)
	}
	hand = h3.sortedHand()
	order = make([]string, len(hand))
	for i, c := range hand {
		order[i] = c.ID
	}
	if !reflect.DeepEqual(order, []string{"A", "B", "C"}) {
		t.Errorf("right with selection changed order = %v, want [A B C]", order)
	}

	// Test shift left with < and [
	h4 := NewHand(0)
	h4.Toggle(g, 2) // select C
	h4.HandleKey(g, "<")
	hand = h4.sortedHand()
	order = make([]string, len(hand))
	for i, c := range hand {
		order[i] = c.ID
	}
	if !reflect.DeepEqual(order, []string{"A", "C", "B"}) {
		t.Errorf("shift left order = %v, want [A C B]", order)
	}
}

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

func TestDigitSelect(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.HandleKey(g, "3")
	if h.caret != 2 {
		t.Errorf("caret = %d, want 2", h.caret)
	}
	if !h.sel["C"] {
		t.Errorf("sel = %v, want C selected", h.sel)
	}
	// Digit beyond the hand size is ignored entirely.
	h9 := NewHand(0)
	if act := h9.HandleKey(handWorld("A"), "9"); act != nil || len(h9.sel) != 0 {
		t.Error("digit beyond hand size must be inert")
	}
}

func TestEndTurnEmit(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	act := h.HandleKey(g, "enter")
	if act == nil || act.Type != "play_hand" {
		t.Fatalf("enter with clean selection = %+v, want play_hand pass", act)
	}
	if idx := act.Payload["hand_indices"].([]int); len(idx) != 0 {
		t.Errorf("pass indices = %v, want []", idx)
	}

	h.Toggle(g, 0)
	h.Toggle(g, 1)
	act = h.HandleKey(g, "enter")
	if act == nil || act.Type != "play_hand" {
		t.Errorf("enter with two selected = %+v, want play_hand", act)
	}
}

func TestEmptyHandNoOps(t *testing.T) {
	g := &api.GameState{Phase: "play", CurrentTurn: 0}
	h := NewHand(0)
	for _, k := range []string{"left", "h", "right", "l", " ", "space", "1"} {
		before := *h
		if act := h.HandleKey(g, k); act != nil {
			t.Errorf("%q on empty hand emitted %+v", k, act)
		}
		if !reflect.DeepEqual(before.sel, h.sel) || before.caret != h.caret {
			t.Errorf("%q on empty hand mutated state", k)
		}
	}
	out := ansi.Strip(h.View(g, 40, 4))
	if !strings.Contains(out, "(empty — enter to pass)") {
		t.Errorf("empty-hand view = %q, want hint", out)
	}
	// enter passes via empty play_hand on my turn.
	if act := h.HandleKey(g, "enter"); act == nil || act.Type != "play_hand" {
		t.Errorf("enter on empty hand = %+v, want play_hand pass", act)
	}
	// e does nothing now (no separate end turn).
	if act := h.HandleKey(g, "e"); act != nil {
		t.Errorf("e on empty hand = %+v, want nil", act)
	}
}

func TestHandPanelInterfaces(t *testing.T) {
	var p Panel = NewHand(0)
	g := handWorld("A")
	if p.View(g, 40, 6) == "" {
		t.Error("View returned empty string for a non-empty hand")
	}
	type activatable interface{ Active(*api.GameState) bool }
	if a, ok := p.(activatable); !ok || !a.Active(g) {
		t.Error("Hand should be Activatable and active with cards")
	}
}
