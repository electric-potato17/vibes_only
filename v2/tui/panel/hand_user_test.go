package panel

import (
	"reflect"
	"testing"
)

// TestUserScenario: select card B (index 1), move caret right, verify FocusedCard stays on B
func TestUserScenarioSelectThenMoveCaret(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)

	// Enter focus mode (tab) - in real app, this routes arrows to hand
	// User navigates to card B (display index 1) then presses space
	h.HandleKey(g, "tab")   // enter focus mode (no-op in Hand, but in app)
	h.HandleKey(g, "right") // move caret to index 1 (B)
	h.Toggle(g, 1)          // select B at display index 1

	// Verify B is selected
	if !h.sel["B"] {
		t.Fatal("B not selected")
	}
	if c := h.FocusedCard(g); c == nil || c.ID != "B" {
		t.Errorf("FocusedCard = %v, want B", c)
	}
	if h.caret != 1 {
		t.Errorf("caret = %d, want 1 (at B)", h.caret)
	}

	// User presses right arrow (in focus mode, this goes to hand.HandleKey)
	// With new behavior, right arrow ALWAYS moves caret, never shifts
	h.HandleKey(g, "right") // MoveCaret right

	// Caret should move to index 2
	if h.caret != 2 {
		t.Errorf("caret = %d, want 2", h.caret)
	}

	// B should still be at display index 1 (not shifted)
	// Selection is by ID, so FocusedCard should still return B
	if c := h.FocusedCard(g); c == nil || c.ID != "B" {
		t.Errorf("After MoveCaret, FocusedCard = %v, want B (selection by ID)", c)
	}

	// Selection indices should still be [1] (B's unchanged display position)
	if !reflect.DeepEqual(h.selectedIndices(g), []int{1}) {
		t.Errorf("selectedIndices = %v, want [1]", h.selectedIndices(g))
	}

	// Test shift with new key >
	h.HandleKey(g, ">") // Shift right
	if !reflect.DeepEqual(h.selectedIndices(g), []int{2}) {
		t.Errorf("After shift, selectedIndices = %v, want [2]", h.selectedIndices(g))
	}
}

// TestUserScenarioNoSelection: no selection, move caret, verify FocusedCard is nil
func TestUserScenarioNoSelectionMoveCaret(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)

	h.HandleKey(g, "tab") // enter focus mode
	// No space pressed - no selection

	h.HandleKey(g, "right") // MoveCaret (no selection)
	h.HandleKey(g, "right") // MoveCaret again

	// FocusedCard should be nil (no selection)
	if c := h.FocusedCard(g); c != nil {
		t.Errorf("No selection, FocusedCard = %v, want nil", c)
	}
}

// TestUserScenarioSelectFirstCard: select card A (index 0), move caret
func TestUserScenarioSelectFirstCard(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)

	h.HandleKey(g, "tab")
	h.Toggle(g, 0) // select A at index 0

	if c := h.FocusedCard(g); c == nil || c.ID != "A" {
		t.Errorf("FocusedCard = %v, want A", c)
	}

	h.HandleKey(g, "right") // MoveCaret right (new behavior: always moves caret)

	// Caret should move to index 1
	if h.caret != 1 {
		t.Errorf("caret = %d, want 1", h.caret)
	}

	// A should still be at display index 0 (not shifted)
	if c := h.FocusedCard(g); c == nil || c.ID != "A" {
		t.Errorf("After MoveCaret, FocusedCard = %v, want A", c)
	}
	if !reflect.DeepEqual(h.selectedIndices(g), []int{0}) {
		t.Errorf("selectedIndices = %v, want [0]", h.selectedIndices(g))
	}

	// Test shift with new key >
	h.HandleKey(g, ">") // Shift right
	if !reflect.DeepEqual(h.selectedIndices(g), []int{1}) {
		t.Errorf("After shift, selectedIndices = %v, want [1]", h.selectedIndices(g))
	}
}