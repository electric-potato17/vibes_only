package app

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/phil/cardgame/v2/tui/api"
)

func ascii(t *testing.T) {
	t.Helper()
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.Ascii)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
}

// stubBody fills every slot with a recognizable single line.
func stubBody() BodyFn {
	return func(r Region, w, h int) string {
		switch r {
		case YouBoard:
			return "B-you"
		case EnemyBoard:
			return "B-enemy"
		case Log:
			return "D-log"
		case Floaters:
			return "·"
		case Info:
			return "D-info"
		case Hand:
			return "H-hand"
		}
		return ""
	}
}

func stubKB(zoomed bool, focus int) *Keyboard {
	kb := NewKeyboard(nil, nil, nil)
	kb.zoomed = zoomed
	kb.focus = focus
	return kb
}

// TestPlaceGolden100 / 124 / 80: unzoomed Place structure per width.
func TestPlaceGoldenWidths(t *testing.T) {
	ascii(t)
	for _, w := range []int{80, 100, 124} {
		layout.Resize(w, 40)
		out := layout.Place(stubBody(), stubBody()(Floaters, 0, 0), stubKB(false, 0))
		lines := strings.Split(out, "\n")
		if len(lines) < 3 {
			t.Fatalf("w=%d: expected ≥3 bands (boards/middle/hand), got %d:\n%s", w, len(lines), out)
		}
		// Boxes are multi-line; assert on the whole frame plus per-line width.
		frame := ansi.Strip(out)
		for _, want := range []string{"🧑 YOU", "👾 ENEMY", "B-you", "B-enemy",
			"LOG", "FLOATING TEXT", "INFO", "H-hand"} {
			if !strings.Contains(frame, want) {
				t.Errorf("w=%d frame missing %q:\n%s", w, want, out)
			}
		}
		for i, line := range lines {
			if lw := lipgloss.Width(line); lw > w+2 { // +2 border slack
				t.Errorf("w=%d line %d is %d cells wide: %q", w, i, lw, line)
			}
		}	}
}

// TestZoomedStrips: zoomed on each leaf → other regions appear as single dim
// "▣" lines.
func TestZoomedStrips(t *testing.T) {
	ascii(t)
	layout.Resize(100, 40)
	for focus, name := range map[int]string{0: "boards", 1: "log", 2: "info", 3: "hand"} {
		out := ansi.Strip(layout.Place(stubBody(), stubBody()(Floaters, 0, 0), stubKB(true, focus)))
		n := strings.Count(out, "▣")
		if n < 2 {
			t.Errorf("%s zoomed: got %d ▣ strips, want ≥2:\n%s", name, n, out)
		}
	}
}

// TestFocusBorderFollowsKeyboard: moving kb.focus moves the focused chrome —
// the focused box's head renders bright (focus color 119 under TrueColor).
func TestFocusBorderFollowsKeyboard(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(old)
	layout.Resize(124, 40)

	focus0 := layout.Place(stubBody(), stubBody()(Floaters, 0, 0), stubKB(false, 0))
	focus3 := layout.Place(stubBody(), stubBody()(Floaters, 0, 0), stubKB(false, 3))

	// Focus marker lands on different bands: boards = first band, hand = last.
	first := func(out string) string { return strings.Split(out, "\n")[0] }
	last := func(out string) string {
		lines := strings.Split(out, "\n")
		return lines[len(lines)-1]
	}
	if !strings.Contains(first(focus0), "\x1b[38;5;119m") {
		t.Errorf("focus 0: boards row not focus-styled:\n%s", first(focus0))
	}
	if !strings.Contains(last(focus3), "\x1b[38;5;119m") {
		t.Errorf("focus 3: hand band not focus-styled:\n%s", last(focus3))
	}
}

// TestHeaderGameOver: phase=game_over + deck_exhausted event → exhaustion
// variant wins; a plain win does not.
func TestHeaderGameOver(t *testing.T) {
	ascii(t)
	g := &api.GameState{Phase: "game_over", Winner: 1, Turn: 9, CurrentTurn: 1}

	// Ported scan semantics: the tail scan stops at the LAST game_over event,
	// so the exhaustion variant shows when deck_exhausted trails it.
	exhausted := []api.Event{
		{Type: "game_over", Detail: "P1 wins"},
		{Type: "deck_exhausted", Detail: "deck ran dry"},
	}
	if got := Header(g, exhausted); !strings.Contains(got, "(deck exhausted)") {
		t.Errorf("header = %q, want deck-exhaustion variant", got)
	}

	plain := []api.Event{{Type: "turn_end", Detail: "9"}, {Type: "game_over", Detail: "P1"}}
	if got := Header(g, plain); strings.Contains(got, "(deck exhausted)") {
		t.Errorf("header = %q, plain win must not claim exhaustion", got)
	}
	if got := Header(nil, nil); got != "" {
		t.Errorf("nil world header = %q, want \"\"", got)
	}
}
