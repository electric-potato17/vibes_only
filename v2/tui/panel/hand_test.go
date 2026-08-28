package panel

import (
	"reflect"
	"testing"

	"github.com/phil/cardgame/v2/tui/api"
)

// handWorld builds a 3-card hand (IDs h0,h1,h2) for player 0.
func handWorld(ids ...string) *api.GameState {
	g := &api.GameState{Phase: "play", CurrentTurn: 0}
	for _, id := range ids {
		g.Player[0].Hand = append(g.Player[0].Hand, api.Card{ID: id, Key: "farmer", Duration: 1})
	}
	return g
}

// TestShiftCaretStays: select card B, Shift(+1), caret index unchanged.
func TestShiftCaretStays(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.Toggle(g, 1) // select display idx 1 = B
	before := h.caret
	h.Shift(g, +1)
	if h.caret != before {
		t.Errorf("caret moved to %d, want %d", h.caret, before)
	}
	if got, _ := dispIDs(h, g); !reflect.DeepEqual(got, []string{"A", "C", "B"}) {
		t.Errorf("display order = %v, want [A C B]", got)
	}
	if !reflect.DeepEqual(h.live(g), []string{"B"}) {
		t.Errorf("selection = %v, want [B] (followed the card)", h.live(g))
	}
}

// TestSelectionSurvivesDraw: sel=[h0]; world grows a card; filtered sel still
// exactly [h0].
func TestSelectionSurvivesDraw(t *testing.T) {
	g := handWorld("h0", "h1")
	h := NewHand(0)
	h.Toggle(g, 0)
	g.Player[0].Hand = append(g.Player[0].Hand, api.Card{ID: "h2", Key: "farmer"})
	if got := h.live(g); !reflect.DeepEqual(got, []string{"h0"}) {
		t.Errorf("live sel = %v, want [h0]", got)
	}
}

// TestSelectionDropsPlayed: played ID vanishes from hand → gone from sel.
func TestSelectionDropsPlayed(t *testing.T) {
	g := handWorld("h0", "h1", "h2")
	h := NewHand(0)
	h.Toggle(g, 0)
	h.Toggle(g, 2)
	g.Player[0].Hand = g.Player[0].Hand[:1] // h0,h1 leave; only h2 remains? No:
	// simulate: h0 was played — remove it.
	g.Player[0].Hand = []api.Card{{ID: "h2", Key: "farmer"}}
	if got := h.live(g); len(got) != 1 || got[0] != "h2" {
		t.Errorf("live sel = %v, want [h2]", got)
	}
}

// TestSwapKeepsPin: two selected, SwapSel, lastSelID still names same CARD.
func TestSwapKeepsPin(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.Toggle(g, 0)
	h.Toggle(g, 2)
	pin := h.lastSelID // must be "C" (most recent)
	if pin != "C" {
		t.Fatalf("pin=%q, want C", pin)
	}
	h.SwapSel(g)
	if h.lastSelID != "C" {
		t.Errorf("pin moved to %q, want still C", h.lastSelID)
	}
	if got, _ := dispIDs(h, g); !reflect.DeepEqual(got, []string{"C", "B", "A"}) {
		t.Errorf("display order = %v, want [C B A]", got)
	}
}

// TestPermResetsOnSizeChange: shrink hand → perm becomes identity.
func TestPermResetsOnSizeChange(t *testing.T) {
	g := handWorld("A", "B", "C")
	h := NewHand(0)
	h.Toggle(g, 0)
	h.Shift(g, +1) // perm now non-identity: [B A C]
	if got, _ := dispIDs(h, g); reflect.DeepEqual(got, []string{"A", "B", "C"}) {
		t.Fatal("perm should be non-identity before shrink")
	}
	g.Player[0].Hand = g.Player[0].Hand[:2]
	if got, _ := dispIDs(h, g); !reflect.DeepEqual(got, []string{"A", "B"}) {
		t.Errorf("after shrink display = %v, want identity [A B]", got)
	}
}

// TestPlayPayloadTurnGuard: opponent's turn / game_over / empty sel /
// six-card sel → ok=false.
func TestPlayPayloadTurnGuard(t *testing.T) {
	base := handWorld("A", "B")
	mk := func() (*Hand, *api.GameState) {
		g := handWorld("A", "B")
		h := NewHand(0)
		h.Toggle(g, 0)
		return h, g
	}
	h, _ := mk()
	g := base
	g.CurrentTurn = 1 // opponent's turn
	if _, _, ok := h.PlayPayload(g); ok {
		t.Error("opponent's turn must not be playable")
	}

	h, g = mk()
	g.Phase = "game_over"
	if _, _, ok := h.PlayPayload(g); ok {
		t.Error("game_over must not be playable")
	}

	h, g = mk()
	h.sel = nil
	if _, _, ok := h.PlayPayload(g); ok {
		t.Error("empty selection must not be playable")
	}

	h, g = mk()
	g = handWorld("A", "B", "C", "D", "E", "F") // six live cards
	h.sel = []string{"A", "B", "C", "D", "E", "F"}
	if _, _, ok := h.PlayPayload(g); ok {
		t.Error("six-card selection must not be playable")
	}

	// Happy path: indices are CURRENT display indices, order is full ID order.
	h, g = mk()
	idx, order, ok := h.PlayPayload(g)
	if !ok {
		t.Fatal("single selection on my turn should play")
	}
	if !reflect.DeepEqual(idx, []int{0}) || !reflect.DeepEqual(order, []string{"A", "B"}) {
		t.Errorf("payload = %v %v, want [0] [A B]", idx, order)
	}
}

// TestCapFive: sixth toggle ignored.
func TestCapFive(t *testing.T) {
	var ids []string
	for i := 0; i < 6; i++ {
		ids = append(ids, string(rune('A'+i)))
	}
	g := handWorld(ids...)
	h := NewHand(0)
	for i := range ids {
		h.Toggle(g, i)
	}
	if len(h.live(g)) != maxHandPlay {
		t.Errorf("sel size = %d, want capped at %d", len(h.live(g)), maxHandPlay)
	}
}

// TestNilWorldNoOps: every op tolerates a nil world without panic.
func TestNilWorldNoOps(t *testing.T) {
	h := NewHand(0)
	h.Toggle(nil, 0)
	h.Shift(nil, 1)
	h.SwapSel(nil)
	h.MoveCaret(3)
	if c := h.FocusedCard(nil); c != nil {
		t.Errorf("FocusedCard(nil) = %+v, want nil", c)
	}
	if _, _, ok := h.PlayPayload(nil); ok {
		t.Error("PlayPayload(nil) must not report ok")
	}
}

// dispIDs renders the current display order as IDs (test helper).
func dispIDs(h *Hand, g *api.GameState) ([]string, []int) {
	hand := h.hand(g)
	order := h.order(g)
	out := make([]string, len(order))
	for disp, hi := range order {
		out[disp] = hand[hi].ID
	}
	return out, order
}
