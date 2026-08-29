package panel

import (
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/ui"
)

// MaxAge is how many rows the SCRUB ladder has — an event stays visible for
// this many steps behind the replay cursor (legacy floaterMaxAge). Live play
// uses the taller time-based float instead (see Anim).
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
// deterministic, clock-free re-watch for SCRUBBING (cursor held behind the
// tail). Event i has age = cursor-1-i (the newest pre-cursor event is age 0)
// and lands on row MaxAge-1-age, so fresh text sits on the bottom row and
// drifts upward as the cursor advances past it. Events at age >= MaxAge are
// gone.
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

// ── Live float ────────────────────────────────────────────────────────────────

// FloatLife is how long a live event takes to rise from the bottom row to the
// top of the strip and expire. Slower than a blink so plays are readable.
const FloatLife = 2500 * time.Millisecond

// FloatStagger is the per-event entry delay inside one fresh batch, so a
// play_hand ack (play + discard + draws landing in one merge) floats up one
// event at a time instead of stacking on a single row.
const FloatStagger = 140 * time.Millisecond

// floatHeight is the strip's row count (mirrors the layout's FLOATING TEXT
// box height). Matches FloatLife × row time exactly — an event born at the
// bottom exits at the top.
const floatHeight = 8

// floatFade styles one float row: bottom (row h-1) boldest/brightest, fading
// through the mid rows to dim at the top — the time-based sibling of the
// scrub ladder. Fixed 8-row table; Strip picks by index, taller strips clamp.
var floatFade = []lipgloss.Style{
	lipgloss.NewStyle().Foreground(lipgloss.Color("237")), // row 0 top — dying
	lipgloss.NewStyle().Foreground(lipgloss.Color("238")), // row 1
	lipgloss.NewStyle().Foreground(lipgloss.Color("243")), // row 2
	lipgloss.NewStyle().Foreground(lipgloss.Color("208")), // row 3
	lipgloss.NewStyle().Foreground(lipgloss.Color("214")), // row 4
	lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("220")), // row 5
	lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("226")), // row 6
	lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("226")), // row 7 bottom — newborn
}

// Anim tracks per-event birth times for the live floating strip. It is the
// ONLY time-carrier in the panel layer; everything else stays pure. App owns
// one Anim and feeds it on every merge; Strip renders from it.
type Anim struct {
	born map[int]time.Time // events[i] birth time (live mode only)
}

// NewAnim returns an empty Anim.
func NewAnim() *Anim { return &Anim{born: map[int]time.Time{}} }

// Tail extends live births onto the tail of the (already deduped) log. Fresh
// events [prevLen:] are staggered by FloatStagger so multi-event batches
// (play_hand) float up one at a time; events still in view keep their birth;
// entries pruned from the log are dropped.
func (an *Anim) Tail(events []api.Event, prevLen int, now time.Time) {
	for i := range an.born {
		if i >= len(events) {
			delete(an.born, i)
		}
	}
	if prevLen < 0 {
		prevLen = 0
	}
	if prevLen > len(events) {
		prevLen = len(events)
	}
	for i := prevLen; i < len(events); i++ {
		if _, ok := an.born[i]; !ok {
			an.born[i] = now.Add(time.Duration(i-prevLen) * FloatStagger)
		}
	}
}

// Strip renders the live floating strip: each event's row is its age mapped
// over the strip height (bottom = newborn, rising, fading, exiting at top).
// For cursor < len (scrubbing) it falls back to the deterministic AnimStrip
// ladder, padded with dots to h rows — re-watch stays clock-free. Empty rows
// render "·" like the ladder.
func (an *Anim) Strip(events []api.Event, cursor, w, h int, now time.Time) []string {
	if h <= 0 {
		h = floatHeight
	}
	if cursor != len(events) {
		return scrubPadded(events, cursor, w, h)
	}

	rows := make([]string, h)
	var totals [2]int
	for i := 0; i < len(events); i++ {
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
		b, ok := an.born[i]
		if !ok {
			continue
		}
		age := now.Sub(b)
		if age < 0 || age > FloatLife {
			continue
		}
		// row maps age → height: newborn at h-1, expiring at 0.
		row := h - 1 - int(age*time.Duration(h)/FloatLife)
		if row < 0 || row >= h {
			continue
		}
		style := floatFade[min(row, len(floatFade)-1)]
		if rows[row] != "" {
			rows[row] += "   "
		}
		rows[row] += style.Render(text)
	}
	out := make([]string, h)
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

// scrubPadded pads the deterministic scrub ladder out to h rows (dots above).
func scrubPadded(events []api.Event, cursor, w, h int) []string {
	ladder := AnimStrip(events, cursor, w)
	if len(ladder) >= h {
		return ladder[:h]
	}
	out := make([]string, h)
	pad := h - len(ladder)
	for i := 0; i < pad; i++ {
		out[i] = ui.Dim.Render("·")
	}
	copy(out[pad:], ladder)
	return out
}