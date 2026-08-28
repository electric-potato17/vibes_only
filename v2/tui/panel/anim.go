package panel

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/ui"
)

// MaxAge is how many rows the animation strip has — an event stays visible
// for this many steps behind the replay cursor (legacy floaterMaxAge).
const MaxAge = 4

// fadeLadder is the legacy float-up styling: age 0 brightest/boldest at the
// bottom row, fading upward as the event ages.
var fadeLadder = []lipgloss.Style{
	lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("226")), // age 0
	lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214")), // age 1
	lipgloss.NewStyle().Foreground(lipgloss.Color("243")),            // age 2
	lipgloss.NewStyle().Foreground(lipgloss.Color("238")),            // age 3
}

// AnimStrip renders the events BEFORE cursor as rising, fading lines — the
// pure, clock-free replacement for legacy floaters. Event i has age =
// cursor-1-i (the newest pre-cursor event is age 0) and lands on row
// MaxAge-1-age, so fresh text sits on the bottom row and drifts upward as
// the cursor advances past it. Events at age >= MaxAge are gone.
//
// Score deltas fold from the start of the passed log via AnimText's threaded
// total, so with the full log (the norm) shown deltas are exact. Content
// only — title and boxing are layout's job. Deterministic: same (events,
// cursor) → identical bytes, no time.Now anywhere.
func AnimStrip(events []api.Event, cursor, w int) []string {
	if cursor > len(events) {
		cursor = len(events)
	}
	if cursor < 0 {
		cursor = 0
	}
	rows := make([]string, MaxAge)
	var totals [2]int // per-player score folded forward by AnimText
	for i := 0; i < cursor; i++ {
		ev := events[i]
		var text string
		if ev.Type == "score_update" && ev.Player >= 0 && ev.Player < len(totals) {
			text, totals[ev.Player] = AnimText(ev, totals[ev.Player])
		} else {
			_, text = Format(ev)
		}
		if text == "" {
			continue
		}
		age := cursor - 1 - i
		if age >= MaxAge || age < 0 {
			continue
		}
		r := MaxAge - 1 - age
		if rows[r] != "" {
			rows[r] += "   "
		}
		rows[r] += fadeLadder[age].Render(text)
	}
	out := make([]string, MaxAge)
	for r, line := range rows {
		if line == "" {
			line = ui.Dim.Render("·")
		}
		if w > 0 {
			line = ansi.Truncate(line, w, "")
		}
		out[r] = line
	}
	return out
}
