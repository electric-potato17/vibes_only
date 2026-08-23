package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

// TestScrollerClamp: off is clamped into [0, len-h] — negative offsets pin to
// the top, offsets past the end pin to the bottom, and the window is always
// exactly h lines.
func TestScrollerClamp(t *testing.T) {
	lines := []string{"a", "b", "c", "d", "e"}
	for _, tt := range []struct {
		off, h int
		want   []string
	}{
		{0, 2, []string{"a", "b"}},
		{-5, 2, []string{"a", "b"}},
		{3, 2, []string{"d", "e"}},
		{99, 2, []string{"d", "e"}},
	} {
		got := Scroller(lines, tt.off, tt.h)
		if len(got) != tt.h {
			t.Fatalf("Scroller(off=%d, h=%d) returned %d lines, want %d", tt.off, tt.h, len(got), tt.h)
		}
		for i := range tt.want {
			if got[i] != tt.want[i] {
				t.Errorf("Scroller(off=%d, h=%d)[%d] = %q, want %q", tt.off, tt.h, i, got[i], tt.want[i])
			}
		}
	}
	if got := Scroller(lines, 0, 0); got != nil {
		t.Errorf("Scroller with h=0 = %v, want nil", got)
	}
	// Viewport taller than the content: all lines, then blank padding.
	if got := Scroller(lines, 0, 8); len(got) != 8 || got[0] != "a" || got[4] != "e" || got[7] != "" {
		t.Errorf("Scroller(h=8) = %q, want a..e + 3 blanks", got)
	}
}

// TestScrollerPad: fewer lines than the viewport pads to exactly h.
func TestScrollerPad(t *testing.T) {
	got := Scroller([]string{"a", "b", "c"}, 0, 6)
	if len(got) != 6 {
		t.Fatalf("got %d lines, want 6", len(got))
	}
	want := []string{"a", "b", "c", "", "", ""}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

// TestCardDescScroll: a body that wraps to 10 distinct lines in a 5-line
// window — off 0 and off 5 show disjoint windows, and off 99 clamps to the
// last window (Scroller rule 1).
func TestCardDescScroll(t *testing.T) {
	var words []string
	for i := 1; i <= 20; i++ {
		words = append(words, fmt.Sprintf("w%02d", i))
	}
	d := Desc{Icon: "🃏", Name: "Long", Meta: "score 1", Body: strings.Join(words, " ")}
	const h = 5 // title + meta + 3 body lines
	// Sanity: the body really wraps to 10 lines at this width.
	if n := len(Wrap(d.Body, 10)); n != 10 {
		t.Fatalf("setup: body wraps to %d lines, want 10", n)
	}
	top := strings.Split(CardDesc(d, 14, h, 0), "\n")
	bot := strings.Split(CardDesc(d, 14, h, 5), "\n")
	if len(top) != h || len(bot) != h {
		t.Fatalf("rendered heights: top %d, bot %d, want %d each", len(top), len(bot), h)
	}
	seen := map[string]bool{}
	for i := 2; i < h; i++ { // body lines start after title+meta
		if top[i] != "" {
			seen[top[i]] = true
		}
		if bot[i] != "" && seen[bot[i]] {
			t.Errorf("off 0 and off 5 overlap at line %d: %q", i, bot[i])
		}
	}
	// off 99 clamps to the bottom window: same as off = len(wrapped)-bodyH.
	last := CardDesc(d, 14, h, 7)
	if got := CardDesc(d, 14, h, 99); got != last {
		t.Errorf("off 99 =\n%s\nwant clamped bottom window:\n%s", got, last)
	}
}

// TestCardDescHeightStable: same w/h, different bodies → identical rendered
// line counts, so the layout never jumps as descriptions change.
func TestCardDescHeightStable(t *testing.T) {
	bodies := []string{"", "short", strings.Repeat("word ", 50), "🃏 emoji 🏆 wide"}
	for _, b := range bodies {
		d := Desc{Icon: "x", Name: "n", Meta: "m", Body: b}
		if got := strings.Count(CardDesc(d, 20, 8, 0), "\n") + 1; got != 8 {
			t.Errorf("body %q rendered %d lines, want 8", b, got)
		}
	}
}

// TestChromeFocusColor: focused and unfocused chrome differ ONLY in border
// color codes — same geometry, same content bytes once ANSI is stripped.
// The color profile is bumped to TrueColor for this test (TestMain pins Ascii
// for golden stability) and restored on the way out.
func TestChromeFocusColor(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(old)

	plain := Chrome("T", false, "hello", 20, 3)
	focus := Chrome("T", true, "hello", 20, 3)

	if ansi.Strip(plain) != ansi.Strip(focus) {
		t.Errorf("focused chrome changed content:\nplain %q\nfocus %q", ansi.Strip(plain), ansi.Strip(focus))
	}
	if plain == focus {
		t.Error("focused chrome should differ in styling")
	}
	if !strings.Contains(focus, "\x1b[38;5;119m") {
		t.Errorf("focused chrome missing focus color 119: %q", focus)
	}
	if strings.Contains(plain, "\x1b[38;5;119m") {
		t.Errorf("unfocused chrome must not use focus color: %q", plain)
	}
}

// TestChromeTitleLayout: the title renders as its own first line followed by
// one blank line (the legacy regionHead + "\n\n" look), inside the border.
func TestChromeTitleLayout(t *testing.T) {
	got := ansi.Strip(Chrome("LOG", false, "body line", 20, 0))
	lines := strings.Split(got, "\n")
	if len(lines) < 4 {
		t.Fatalf("expected ≥4 lines (border, title, blank, body, border), got %d: %q", len(lines), got)
	}
	if !strings.Contains(lines[1], "LOG") {
		t.Errorf("line 1 = %q, want title", lines[1])
	}
	if inner := strings.Trim(lines[2], "│ "); inner != "" {
		t.Errorf("line 2 = %q, want blank spacing line", lines[2])
	}
	if !strings.Contains(lines[3], "body line") {
		t.Errorf("line 3 = %q, want content", lines[3])
	}
}

// TestChromeNoTitle: empty title → content starts right under the border, no
// blank filler line.
func TestChromeNoTitle(t *testing.T) {
	got := ansi.Strip(Chrome("", false, "body", 20, 0))
	lines := strings.Split(got, "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3 (border, body, border): %q", len(lines), got)
	}
	if !strings.Contains(lines[1], "body") {
		t.Errorf("line 1 = %q, want content", lines[1])
	}
}

// TestChromeHeight: h pads the content to a stable height.
func TestChromeHeight(t *testing.T) {
	got := ansi.Strip(Chrome("", false, "one", 20, 5))
	if n := strings.Count(got, "\n") + 1; n != 7 { // 5 content + 2 border
		t.Errorf("chrome h=5 rendered %d lines, want 7: %q", n, got)
	}
	if w := lipgloss.Width(got); w != 22 { // w 20 + 2 border cells
		t.Errorf("chrome w=20 is %d cells wide, want 22", w)
	}
}
