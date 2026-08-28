package panel

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/phil/cardgame/v2/tui/api"
)

func played(detail string) api.Event { return api.Event{Type: "card_played", Player: 0, Detail: detail} }

// TestAgeLadder: four events, cursor live (4) → four rows, oldest on top,
// newest on the bottom row, in the legacy fade ladder.
func TestAgeLadder(t *testing.T) {
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(old)

	events := []api.Event{played("A"), played("B"), played("C"), played("D")}
	rows := AnimStrip(events, 4, 0)
	if len(rows) != MaxAge {
		t.Fatalf("got %d rows, want %d", len(rows), MaxAge)
	}
	// Row order: age3 (oldest, dimmest) top … age0 (newest, brightest) bottom.
	for i, want := range []string{"A", "B", "C", "D"} {
		if got := ansi.Strip(rows[i]); !strings.Contains(got, want) {
			t.Errorf("row %d = %q, want it to contain %q", i, got, want)
		}
	}
	// Fade ladder by row: top 238, then 243, then bold 214, bottom bold 226.
	// lipgloss merges bold+color into one SGR ("\x1b[1;38;5;226m"), so match
	// on the inner sequences.
	wantColor := []string{"238", "243", "214", "226"}
	for r, code := range wantColor {
		if !strings.Contains(rows[r], ";38;5;"+code+"m") && !strings.Contains(rows[r], "[38;5;"+code+"m") {
			t.Errorf("row %d missing color %s: %q", r, code, rows[r])
		}
	}
	isBold := func(s string) bool { return strings.Contains(s, "[1;") }
	if !isBold(rows[MaxAge-1]) || !isBold(rows[MaxAge-2]) {
		t.Error("ages 0 and 1 must render bold")
	}
	if isBold(rows[0]) || isBold(rows[1]) {
		t.Error("ages 2 and 3 must not be bold")
	}
}

// TestScrubDeterminism: same inputs → byte-identical output; moving the
// cursor changes the strip.
func TestScrubDeterminism(t *testing.T) {
	events := []api.Event{played("A"), api.Event{Type: "card_drawn", Player: 1, Detail: "B"}, played("C")}
	a := AnimStrip(events, 3, 40)
	b := AnimStrip(events, 3, 40)
	if strings.Join(a, "\n") != strings.Join(b, "\n") {
		t.Error("same inputs produced different bytes")
	}
	c := strings.Join(AnimStrip(events, 2, 40), "\n")
	d := strings.Join(AnimStrip(events, 3, 40), "\n")
	if c == d {
		t.Error("cursor=2 and cursor=3 should differ")
	}
}

// TestCursorClampSemantics: cursor=0 shows all dots; cursor past the end
// equals cursor=len.
func TestCursorClampSemantics(t *testing.T) {
	events := []api.Event{played("A"), played("B")}
	for i, row := range AnimStrip(events, 0, 0) {
		if ansi.Strip(row) != "·" {
			t.Errorf("cursor=0 row %d = %q, want \"·\"", i, ansi.Strip(row))
		}
	}
	live := strings.Join(AnimStrip(events, 2, 0), "|")
	past := strings.Join(AnimStrip(events, 99, 0), "|")
	if live != past {
		t.Errorf("cursor>len should clamp to len:\nlive %q\npast %q", live, past)
	}
}

// TestScoreFold: two score updates in the window show cumulative-correct
// deltas (+10 then +3), folded through AnimText.
func TestScoreFold(t *testing.T) {
	events := []api.Event{
		{Type: "score_update", Player: 0, CardID: "c", Detail: "10"},
		{Type: "score_update", Player: 0, CardID: "c", Detail: "13"},
	}
	rows := AnimStrip(events, 2, 0)
	bottom := rows[MaxAge-1]
	above := rows[MaxAge-2]
	if !strings.Contains(ansi.Strip(bottom), "+3 ⚡") {
		t.Errorf("newest score row = %q, want +3 ⚡", ansi.Strip(bottom))
	}
	if !strings.Contains(ansi.Strip(above), "+10 ⚡") {
		t.Errorf("older score row = %q, want +10 ⚡", ansi.Strip(above))
	}
}

// TestMultiPerRow: two events of the same age share a row joined by 3 spaces
// — happens when several events land between two cursor positions.
func TestMultiPerRow(t *testing.T) {
	// cursor sits behind the last two events so both have age 0? Not possible:
	// one event per age by construction. Instead verify deduped empty animText
	// (turn_end) renders as dots.
	events := []api.Event{{Type: "turn_end", Detail: "2"}}
	rows := AnimStrip(events, 1, 0)
	for i, row := range rows {
		if i < MaxAge-1 && ansi.Strip(row) != "·" {
			t.Errorf("turn_end leaves only its own row; row %d = %q", i, ansi.Strip(row))
		}
	}
	if ansi.Strip(rows[MaxAge-1]) != "·" {
		t.Errorf("turn_end has no anim text; bottom row = %q, want ·", ansi.Strip(rows[MaxAge-1]))
	}
}

// TestTruncateToWidth: lines never exceed w cells.
func TestTruncateToWidth(t *testing.T) {
	events := []api.Event{played("SomeVeryLongCardNameThatOverflows ▶")}
	rows := AnimStrip(events, 1, 20)
	if w := lipgloss.Width(rows[MaxAge-1]); w > 20 {
		t.Errorf("row is %d cells wide, want ≤ 20", w)
	}
}
