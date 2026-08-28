package panel

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/ui"
)

// Log is the history panel: the event stream grouped into per-turn bubbles.
// Each turn is one row; Enter/right opens it in place to list that turn's
// events (cards played, results, what animation fired). The newest turn is
// half-populated by design — it is still being written while the game runs,
// so a player who acts second can re-read its first half before playing.
//
// The event list is App-shared state (CONTRACT state budget), so it arrives
// through an injected pure reader — wiring, not messaging, exactly like
// Info's Lens. The single-goroutine rule makes the read race-free.
type Log struct {
	sel      int           // cursor over derived rows (headers + expanded events)
	prevRows int           // row count at last derive — detects "was pinned to tail"
	open     map[int]bool  // expanded turn numbers (survives re-derives)
	events   func() []api.Event
}

// NewLog wires the panel to its event source. Never reassigned afterwards.
func NewLog(events func() []api.Event) *Log {
	return &Log{events: events}
}

// SetEvents updates the event reader after construction (used when the
// event slice is created after the Log panel).
func (l *Log) SetEvents(events func() []api.Event) {
	l.events = events
}

// ── Turn grouping ────────────────────────────────────────────────────────────

// turnGroup is one bubble: the slice of the shared event stream belonging to
// a single numbered turn. end is exclusive. Open bubbles render their events
// as rows under the header.
type turnGroup struct {
	num       int  // display turn number
	start,end int  // event-index range [start, end)
	open      bool // expanded?
}

// turns derives the groups from the raw stream. A turn_start carrying a
// DIFFERENT payload turn number closes the previous group (the opening
// turn_start re-numbers the leading group instead of splitting it); anything
// before any turn_start forms turn 1 (the opening draws).
func (l *Log) turns() []turnGroup {
	evs := l.events()
	var out []turnGroup
	cur := turnGroup{num: 1, start: 0}
	for i, ev := range evs {
		if ev.Type != "turn_start" {
			continue
		}
		if n := payloadTurn(ev); n > 0 && n != cur.num {
			cur.end = i
			out = append(out, cur)
			cur = turnGroup{num: n, start: i}
		} else if n > 0 {
			cur.num = n
		}
	}
	cur.end = len(evs)
	out = append(out, cur)
	// Preserve open flags across re-derives (rows are rebuilt every frame;
	// identity is the turn number).
	for i := range out {
		if l.open[out[i].num] {
			out[i].open = true
		}
	}
	return out
}

// payloadTurn extracts the turn number from a turn_start payload (JSON
// numbers decode as float64).
func payloadTurn(ev api.Event) int {
	if ev.Payload == nil {
		return 0
	}
	if f, ok := ev.Payload["turn"].(float64); ok {
		return int(f)
	}
	return 0
}

// ── Rows ─────────────────────────────────────────────────────────────────────

const (
	rowTurn = iota
	rowEvent
)

// logRow is one rendered line: either a turn header or (inside an open
// bubble) one of its events. ev indexes the SHARED event stream so replay
// and the info lens can find the exact card.
type logRow struct {
	kind   int
	turnNo int // header's turn number / owning bubble for event rows
	evIdx  int // shared-stream index; -1 on headers
}

// rows flattens groups into cursor-addressable lines.
func (l *Log) rows() []logRow {
	var rows []logRow
	for _, t := range l.turns() {
		rows = append(rows, logRow{kind: rowTurn, turnNo: t.num})
		if !t.open {
			continue
		}
		for i := t.start; i < t.end && i < len(l.events()); i++ {
			rows = append(rows, logRow{kind: rowEvent, turnNo: t.num, evIdx: i})
		}
	}
	return rows
}

// clampSel pins sel into range and follows the live tail: a cursor already
// resting on the newest row rides along as events stream in, while a cursor
// parked on history stays put. First derive snaps to the tail.
func (l *Log) clampSel(n int) {
	if l.prevRows == 0 || (l.prevRows > 0 && l.sel == l.prevRows-1 && n > l.prevRows) {
		l.sel = n - 1
	}
	if l.sel >= n {
		l.sel = n - 1
	}
	if l.sel < 0 {
		l.sel = 0
	}
	l.prevRows = n
}

// HandleKey drives the bubble browser: up/down move the cursor, enter/space
// toggle the selected turn open, right expands, left collapses (an event row
// collapses back to its header). Always emits nil — browsing sends nothing.
func (l *Log) HandleKey(g *api.GameState, k string) *api.Action {
	rows := l.rows()
	l.clampSel(len(rows)) // first touch snaps to the live tail
	switch k {
	case "up", "k":
		l.sel--
	case "down", "j":
		l.sel++
	case "enter", " ", "right":
		if l.sel >= 0 && l.sel < len(rows) && rows[l.sel].kind == rowEvent {
			if k == "right" {
				break // already visible inside its open bubble
			}
			l.collapseToHeader(rows[l.sel].turnNo)
			break
		}
		if l.sel >= 0 && l.sel < len(rows) {
			l.toggle(rows[l.sel].turnNo)
		}
	case "left":
		if l.sel >= 0 && l.sel < len(rows) {
			l.collapseToHeader(rows[l.sel].turnNo)
		}
	}
	l.clampSel(len(l.rows()))
	return nil
}

// toggle flips one turn's open flag (keyed by turn number so re-derives keep it).
func (l *Log) toggle(num int) {
	if l.open == nil {
		l.open = map[int]bool{}
	}
	l.open[num] = !l.open[num]
}

// collapseToHeader closes num and moves the cursor onto its header row.
func (l *Log) collapseToHeader(num int) {
	if l.open[num] {
		l.open[num] = false
	}
	for i, r := range l.rows() {
		if r.kind == rowTurn && r.turnNo == num {
			l.sel = i
			return
		}
	}
}

// SelectedEvent reports the event under the cursor plus its index in the
// shared stream — the replay hook seeks to idx+1, the info lens reads the
// card. False when the cursor sits on a turn header or nothing exists yet.
func (l *Log) SelectedEvent() (int, api.Event, bool) {
	rows := l.rows()
	if l.sel < 0 || l.sel >= len(rows) {
		return -1, api.Event{}, false
	}
	r := rows[l.sel]
	if r.kind != rowEvent {
		return -1, api.Event{}, false
	}
	evs := l.events()
	if r.evIdx < 0 || r.evIdx >= len(evs) {
		return -1, api.Event{}, false
	}
	return r.evIdx, evs[r.evIdx], true
}

// View renders the visible window of bubbles, cursor pinned in view. Body
// only — border and title are Chrome/layout's job.
func (l *Log) View(g *api.GameState, w, h int) string {
	if h <= 0 {
		return ""
	}
	l.clampSel(len(l.rows())) // clamp BEFORE rendering so the frame matches
	all := l.render()
	if len(all) == 0 {
		return ui.Dim.Render("(no events yet)")
	}
	off := max(0, min(l.sel-h+1, len(all)-h)) // cursor always in window
	win := ui.Scroller(all, off, h)
	for i := range win {
		win[i] = ansi.Truncate(win[i], w, "")
	}
	return strings.Join(win, "\n")
}

// render draws every row: headers with play-count + score-delta summaries,
// open bubbles' events indented beneath. Selected row gets ▶ + focus style.
func (l *Log) render() []string {
	evs := l.events()
	groups := l.turns()
	if len(evs) == 0 {
		return nil
	}
	deltas := scoreDeltas(groups, evs)

	var out []string
	sel := l.sel
	for gi, t := range groups {
		header := fmt.Sprintf("Turn %d · %d play%s · %s",
			t.num, deltas[gi].plays, plural(deltas[gi].plays), deltaStr(deltas[gi].delta))
		mark := "▸"
		if t.open {
			mark = "▾"
		}
		if sel == len(out) {
			out = append(out, ui.FocusHead.Render("▶ "+header))
		} else {
			out = append(out, mark+" "+header)
		}
		if !t.open {
			continue
		}
		for i := t.start; i < t.end && i < len(evs); i++ {
			line, _ := Format(evs[i])
			if line == "" {
				continue // silent engine events stay invisible
			}
			line = trimGlyph(line) // anim glyph lives in the FLOATERS strip, not here
			body := "    " + line
			if sel == len(out) {
				body = ui.FocusHead.Render("  ▶ " + line)
			}
			out = append(out, body)
		}
	}
	return out
}

// trimGlyph drops a trailing animation glyph (" ▶", " 📥", " 💨", " 🗑") from
// a log line — inside a bubble the emoji is redundant (the FLOATERS strip
// owns animation) and its width drift overflows narrow boxes.
func trimGlyph(line string) string {
	for _, g := range []string{" ▶", " 📥", " 💨", " 🗑"} {
		if s := strings.TrimSuffix(line, g); s != line {
			return s
		}
	}
	return line
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// turnStat folds one turn's plays count and score delta.
type turnStat struct {
	plays int
	delta int
}

// scoreDeltas walks the stream once, folding score_update totals like
// AnimStrip does, and credits each diff to the turn containing it.
func scoreDeltas(groups []turnGroup, evs []api.Event) []turnStat {
	stats := make([]turnStat, len(groups))
	gi := 0
	var totals [2]int
	for i, ev := range evs {
		for gi < len(groups)-1 && i >= groups[gi+1].start {
			gi++
		}
		if ev.Type == "score_update" && ev.Player >= 0 && ev.Player < len(totals) {
			total, _ := strconv.Atoi(ev.Detail)
			stats[gi].delta += total - totals[ev.Player]
			totals[ev.Player] = total
			continue
		}
		if ev.Type == "card_played" {
			stats[gi].plays++
		}
	}
	return stats
}

// deltaStr formats a score summary: "+5⚡", "−3⚡", or "±0".
func deltaStr(d int) string {
	switch {
	case d > 0:
		return "+" + strconv.Itoa(d) + "⚡"
	case d < 0:
		return strconv.Itoa(d) + "⚡"
	default:
		return "±0"
	}
}
