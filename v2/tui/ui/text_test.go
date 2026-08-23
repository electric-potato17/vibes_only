package ui

import (
	"reflect"
	"testing"
)

// TestPadEmoji covers the reason the whole package exists: wide characters.
// "🃏 x" is 2+1+1 = 4 cells, not 4 bytes/rune-mess; Pad("🃏 x", 8) must
// measure exactly 8 cells.
func TestPadEmoji(t *testing.T) {
	got := Pad("🃏 x", 8)
	if width(got) != 8 {
		t.Fatalf("Pad(🃏 x, 8) = %q (%d cells), want 8 cells", got, width(got))
	}
	want := "🃏 x    "
	if got != want {
		t.Fatalf("Pad(🃏 x, 8) = %q, want %q", got, want)
	}
}

// TestPadNoShrink: input wider than w is hard-truncated to exactly w cells
// (no ellipsis), never left to overflow the box.
func TestPadNoShrink(t *testing.T) {
	tests := []struct {
		in   string
		w    int
		want string
	}{
		{"abcdefghij", 5, "abcde"}, // plain: cut to w
		{"🃏🃏🃏🃏", 6, "🃏🃏🃏"},         // 8 cells → 6: cut on a grapheme boundary
		{"🃏abcde", 5, "🃏abc"},      // 7 cells → 5: cut stops mid-text on the grapheme
		{"abc", 3, "abc"},          // exact fit: untouched
		{"ab", 5, "ab   "},         // under: right-padded to w
		{"", 4, "    "},            // empty still pads to w
		{"abc", 0, ""},             // w <= 0 → empty (rule 4)
		{"🃏 x", -2, ""},            // negative w → empty (rule 4)
	}
	for _, tt := range tests {
		got := Pad(tt.in, tt.w)
		if got != tt.want {
			t.Errorf("Pad(%q, %d) = %q, want %q", tt.in, tt.w, got, tt.want)
		}
		if w := width(got); w > tt.w && tt.w > 0 {
			t.Errorf("Pad(%q, %d) is %d cells wide, exceeds w=%d", tt.in, tt.w, w, tt.w)
		}
	}
}

// TestWrapGreedy pins the D01 example: greedy word fill, single-space
// join, lines of at most w cells.
func TestWrapGreedy(t *testing.T) {
	got := Wrap("one two three four", 7)
	want := []string{"one two", "three", "four"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Wrap = %q, want %q", got, want)
	}
	// Whitespace runs collapse; a word ending exactly at the margin fits.
	if got := Wrap("a  b   c", 10); !reflect.DeepEqual(got, []string{"a b c"}) {
		t.Errorf("Wrap(%q, 10) = %q, want [a b c]", "a  b   c", got)
	}
	if got := Wrap("ab cd", 5); !reflect.DeepEqual(got, []string{"ab cd"}) {
		t.Errorf(`Wrap("ab cd", 5) = %q, want ["ab cd"] (exact fit stays on one line)`, got)
	}
	// Wide chars count double: "🃏 🃏" is 5 cells, so it fills w=5 and the
	// third emoji wraps.
	if got := Wrap("🃏 🃏 🃏", 5); !reflect.DeepEqual(got, []string{"🃏 🃏", "🃏"}) {
		t.Errorf("Wrap(3 jokers, 5) = %q, want [🃏 🃏 / 🃏]", got)
	}
}

// TestWrapLongWord: a word longer than w sits on its own line; words are
// never split.
func TestWrapLongWord(t *testing.T) {
	got := Wrap("abcdefgh", 3)
	want := []string{"abcdefgh"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Wrap(abcdefgh, 3) = %q, want %q (unsplit)", got, want)
	}
	// Long word embedded in text: it keeps its own line, neighbors wrap
	// around it.
	if got := Wrap("ab abcdefgh cd", 5); !reflect.DeepEqual(got, []string{"ab", "abcdefgh", "cd"}) {
		t.Errorf("Wrap = %q, want [ab / abcdefgh / cd]", got)
	}
}

// TestTruncateTailOnlyOnCut: tail appears only when a cut actually happened;
// the result (content + tail) always fits in w.
func TestTruncateTailOnlyOnCut(t *testing.T) {
	tests := []struct {
		in   string
		w    int
		tail string
		want string
	}{
		{"abc", 10, "...", "abc"},          // fits under: no tail
		{"abc", 3, "...", "abc"},           // fits exactly: no tail
		{"abcdefgh", 5, "...", "ab..."},    // cut: tail counts against w (2+3)
		{"abcdefghij", 8, "…", "abcdefg…"}, // wide-char tail counts: 7+1 cells
		{"abcdefgh", 2, "toolong", ""},     // tail alone exceeds w → empty
		{"", 5, "...", ""},                 // empty input never cut
		{"abc", 0, "...", ""},              // w <= 0 → empty (rule 4)
		{"abc", -1, "...", ""},             // negative w → empty (rule 4)
	}
	for _, tt := range tests {
		got := Truncate(tt.in, tt.w, tt.tail)
		if got != tt.want {
			t.Errorf("Truncate(%q, %d, %q) = %q, want %q", tt.in, tt.w, tt.tail, got, tt.want)
		}
		if w := width(got); w > tt.w && tt.w > 0 {
			t.Errorf("Truncate(%q, %d, %q) is %d cells, exceeds w=%d", tt.in, tt.w, tt.tail, w, tt.w)
		}
	}
}
