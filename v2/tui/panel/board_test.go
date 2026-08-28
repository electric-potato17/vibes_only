package panel

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/phil/cardgame/v2/tui/api"
)

func boardWorld(you, enemy int) *api.GameState {
	g := &api.GameState{}
	mk := func(n, off int) []api.Card {
		var b []api.Card
		for i := 0; i < n; i++ {
			b = append(b, api.Card{ID: "c", Key: "farmer", Duration: 2 + i})
		}
		return b
	}
	g.Player[0].Board = mk(you, 0)
	g.Player[1].Board = mk(enemy, 0)
	return g
}

// TestHoverWrap: hover wraps both directions on a 3-card board.
func TestHoverWrap(t *testing.T) {
	b := NewBoard()
	g := boardWorld(3, 1)
	for i := 0; i < 3; i++ {
		b.HandleKey(g, "right")
		if b.hover != (i+1)%3 {
			t.Fatalf("after %d rights hover=%d, want %d", i+1, b.hover, (i+1)%3)
		}
	}
	b.HandleKey(g, "left")
	if b.hover != 2 {
		t.Errorf("wrap-left from 0 gave hover=%d, want 2", b.hover)
	}
}

// TestSideToggleKeepsClampedHover: switching to a shorter/empty board clamps
// the hover so the description shows that side's card (or empty note).
func TestSideToggleKeepsClampedHover(t *testing.T) {
	b := NewBoard()
	g := boardWorld(3, 0)
	b.HandleKey(g, "right")
	b.HandleKey(g, "right") // hover=2 on your 3-card board
	out := ansi.Strip(b.View(g, 60, 10))
	if !strings.Contains(out, "⌛ 4") { // desc meta line, spaced
		t.Errorf("pre-toggle desc should show the third farmer (dur 4):\n%s", out)
	}
	b.HandleKey(g, "up") // → enemy side, 0 cards
	if b.side != 1 {
		t.Fatalf("side=%d, want 1", b.side)
	}
	out = ansi.Strip(b.View(g, 60, 10))
	if strings.Contains(out, "⌛ 4") {
		t.Errorf("enemy desc must not show your board's card:\n%s", out)
	}
	if !strings.Contains(out, "no cards on this board") {
		t.Errorf("empty enemy board missing its note:\n%s", out)
	}
}

// TestActiveTruthiness: both boards empty → false; any card → true.
func TestActiveTruthiness(t *testing.T) {
	b := NewBoard()
	if b.Active(nil) {
		t.Error("nil world must be inactive")
	}
	if b.Active(boardWorld(0, 0)) {
		t.Error("two empty boards must be inactive")
	}
	if !b.Active(boardWorld(0, 1)) {
		t.Error("one card anywhere must be active")
	}
}

// TestEmitsNothing: every key returns a nil action.
func TestEmitsNothing(t *testing.T) {
	b := NewBoard()
	g := boardWorld(2, 2)
	for _, k := range []string{"up", "k", "down", "j", "left", "h", "right", "l", "enter", " ", "x"} {
		if act := b.HandleKey(g, k); act != nil {
			t.Errorf("%q emitted %+v, want nil", k, act)
		}
	}
}

// TestNilWorldBoard: nil world renders two dim "(no game)" rows.
func TestNilWorldBoard(t *testing.T) {
	b := NewBoard()
	out := ansi.Strip(b.View(nil, 40, 6))
	if n := strings.Count(out, "(no game)"); n != 2 {
		t.Errorf("got %d \"(no game)\" rows, want 2:\n%s", n, out)
	}
}
