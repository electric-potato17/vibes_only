package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// TestMain pins lipgloss to the Ascii color profile for the whole package:
// golden strings must be byte-stable whether the tests run piped, in CI, or
// inside a real terminal. Style rendering is then always the identity map
// (padding survives, colors/bold are dropped).
func TestMain(m *testing.M) {
	lipgloss.SetColorProfile(termenv.Ascii)
	os.Exit(m.Run())
}

// legacyChip / legacySelChip mirror the two chip styles in tui/view.go, so
// the golden test compares against bytes the legacy handView actually emits.
var (
	legacyChip   = lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Padding(0, 1)
	legacySelChip = lipgloss.NewStyle().Background(lipgloss.Color("57")).Foreground(lipgloss.Color("15")).Bold(true).Padding(0, 1)
)

// TestPerRow pins the fit math: at least one chip always fits, and the count
// is the floor of inner/stride.
func TestPerRow(t *testing.T) {
	tests := []struct {
		inner, stride, want int
	}{
		{85, 17, 5},  // legacy hand box: 5 chips per row
		{84, 17, 4},  // one cell short of a 5th
		{16, 17, 1},  // a chip wider than the row still yields 1
		{0, 17, 1},   // zero width → 1 (never zero)
		{-3, 17, 1},  // negative → 1
		{100, 0, 1},  // bad stride → 1, no divide-by-zero
		{100, -5, 1}, // negative stride → 1
	}
	for _, tt := range tests {
		if got := PerRow(tt.inner, tt.stride); got != tt.want {
			t.Errorf("PerRow(%d, %d) = %d, want %d", tt.inner, tt.stride, got, tt.want)
		}
	}
}

// TestRowsWrapCount: 7 chips at perRow 3 wrap to 3 rows of 3/3/1, joined
// with single spaces, in order.
func TestRowsWrapCount(t *testing.T) {
	var chips []Chip
	for i := 0; i < 7; i++ {
		chips = append(chips, Chip{Label: string(rune('a' + i))})
	}
	got := Rows(chips, 3)
	want := []string{"a b c", "d e f", "g"}
	if len(got) != 3 {
		t.Fatalf("7 chips, perRow 3 → %d rows, want 3: %q", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, got[i], want[i])
		}
	}
	// perRow is clamped, never zero or negative.
	if got := Rows(chips, 0); len(got) != 7 {
		t.Errorf("perRow 0 should clamp to 1 → 7 rows, got %d", len(got))
	}
}

// TestRowsEmpty: an empty chip list yields zero rows (the caller renders its
// own "(empty)" note).
func TestRowsEmpty(t *testing.T) {
	if got := Rows(nil, 5); len(got) != 0 {
		t.Errorf("Rows(nil, 5) = %q, want zero rows", got)
	}
}

// TestCaretColumn pins the caret math against the legacy handView formula
// ((caret-start)*stride+1): a global index maps to its column via pos%perRow.
func TestCaretColumn(t *testing.T) {
	// pos 4 in a 3-wide layout sits in the last row, column 1:
	// (4%3)*17+1 = 18 spaces, then the caret.
	got := CaretRow(4, 3, ChipStride)
	want := strings.Repeat(" ", 18) + "▲"
	if got != want {
		t.Errorf("CaretRow(4, 3, 17) = %q, want %q", got, want)
	}
	// pos 4 in a 5-wide layout (single row) → the doc's 4*17+1 = 69.
	got = CaretRow(4, 5, ChipStride)
	want = strings.Repeat(" ", 69) + "▲"
	if got != want {
		t.Errorf("CaretRow(4, 5, 17) = %q, want %q", got, want)
	}
	if w := lipgloss.Width(CaretRow(4, 3, ChipStride)); w != 19 {
		t.Errorf("caret row is %d cells wide, want 19", w)
	}
}

// TestNoCaret: pos < 0 means "no caret" → empty string.
func TestNoCaret(t *testing.T) {
	if got := CaretRow(-1, 3, ChipStride); got != "" {
		t.Errorf("CaretRow(-1, 3, 17) = %q, want \"\"", got)
	}
}

// TestGoldenHandRow is the byte-identical port check: 5 hand chips (the
// second selected), one caret under it — the exact bytes the legacy
// handView(85) renders for this input, captured from tui/view.go.
func TestGoldenHandRow(t *testing.T) {
	const golden = " 1 🌾 Farmer      2 ⚔️ Knight      3 🃏 Gardener    4 🃏 Coach       5 🃏 Salvager  \n                  ▲"

	names := []string{"1 🌾 Farmer", "2 ⚔️ Knight", "3 🃏 Gardener", "4 🃏 Coach", "5 🃏 Salvager"}
	var chips []Chip
	for i, n := range names {
		style := legacyChip
		if i == 1 { // sel = [1]
			style = legacySelChip
		}
		chips = append(chips, Chip{Label: Pad(n, ChipWidth), Style: style})
	}

	const inner = 85 // legacy hand box content width
	perRow := PerRow(inner, ChipStride)
	if perRow != len(chips) {
		t.Fatalf("setup: PerRow(%d, %d) = %d, want %d (single row)", inner, ChipStride, perRow, len(chips))
	}

	var s string
	rows := Rows(chips, perRow)
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1: %q", len(rows), rows)
	}
	s = rows[0]
	const caretPos = 1 // caret under the selected chip
	if c := CaretRow(caretPos, perRow, ChipStride); c != "" {
		s += "\n" + c
	}
	if s != golden {
		t.Errorf("render != legacy handView golden:\n got %q\nwant %q", s, golden)
	}
	if w := lipgloss.Width(rows[0]); w != 84 { // 5 chips × 16 cells + 4 gaps
		t.Errorf("chip row is %d cells wide, want 84", w)
	}
}
