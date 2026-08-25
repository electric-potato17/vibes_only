package panel

import (
	"strings"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/ui"
)

// Log is the event-log panel: evfmt column 1 through a scrollback window.
// The event list is App-shared state (CONTRACT state budget), so it arrives
// through an injected pure reader — wiring, not messaging, exactly like
// Info's Lens. The root constructs Log with `func() []api.Event { return
// app.events }`; the single-goroutine rule makes the read race-free.
type Log struct {
	scroll int // scrollback offset; 0 = pinned to newest
	events func() []api.Event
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

// HandleKey scrolls: up/k back one event, down/j forward one. Anything else
// is inert. Emits nothing.
func (l *Log) HandleKey(g *api.GameState, k string) *api.Action {
	switch k {
	case "up", "k":
		l.scroll--
	case "down", "j":
		l.scroll++
	}
	if l.scroll < 0 {
		l.scroll = 0
	}
	return nil
}

// View renders the visible window of formatted log lines. scroll=0 pins the
// newest h lines at the bottom; each step back drops one more event off the
// bottom. Clamping happens at read time, so over-scrolling is harmless.
// Body only — border and title are Chrome/layout's job.
func (l *Log) View(g *api.GameState, w, h int) string {
	if h <= 0 {
		return ""
	}
	var all []string
	for _, ev := range l.events() {
		if line, _ := Format(ev); line != "" {
			all = append(all, "▸ "+line)
		}
	}
	if len(all) == 0 {
		return ui.Dim.Render("(no events yet)")
	}
	base := max(0, len(all)-h) // newest-pinned offset when scroll=0
	off := min(max(base-l.scroll, 0), base)
	win := ui.Scroller(all, off, h)
	return strings.Join(win, "\n")
}
