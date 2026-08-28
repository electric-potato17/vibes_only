package panel

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/phil/cardgame/v2/tui/api"
)

// turnStream builds a realistic two-turn stream: opening draw, P0's turn 1
// (play + score), then the bot's turn 2 (play + score, still open-ended).
func turnStream() []api.Event {
	return []api.Event{
		{Type: "card_drawn", Player: 0, CardID: "f1", Detail: "Farmer"},
		{Type: "turn_start", Player: 0, Payload: map[string]any{"turn": float64(1)}},
		{Type: "card_played", Player: 0, CardID: "k1", Detail: "Knight", Payload: map[string]any{"key": "knight"}},
		{Type: "score_update", Player: 0, Detail: "3"},
		{Type: "turn_end", Player: 0},
		{Type: "turn_start", Player: 1, Payload: map[string]any{"turn": float64(2)}},
		{Type: "card_played", Player: 1, CardID: "f2", Detail: "Farmer", Payload: map[string]any{"key": "farmer"}},
		{Type: "score_update", Player: 1, Detail: "2"},
	}
}

func newLog(evs []api.Event) *Log {
	return NewLog(func() []api.Event { return evs })
}

func linesOf(s string) []string {
	return strings.Split(s, "\n")
}

func pad2(i int) string {
	if i < 10 {
		return "0" + string(rune('0'+i))
	}
	return string(rune('0'+i/10)) + string(rune('0'+i%10))
}

// TestTurnHeadersDefault: unopened bubbles render as one summary row per
// turn; the cursor rests on the newest header (live tail).
func TestTurnHeadersDefault(t *testing.T) {
	l := newLog(turnStream())
	out := ansi.Strip(l.View(nil, 60, 2))
	got := linesOf(out)
	if !strings.Contains(got[0], "Turn 1") || !strings.Contains(got[1], "Turn 2") {
		t.Errorf("headers wrong:\n%s", out)
	}
	if !strings.Contains(got[1], "▶") {
		t.Errorf("cursor should pin to newest turn:\n%s", out)
	}
}

// TestHeaderSummary: plays count and folded score delta land in the header.
func TestHeaderSummary(t *testing.T) {
	l := newLog(turnStream())
	out := ansi.Strip(l.View(nil, 60, 3))
	if !strings.Contains(out, "Turn 1 · 1 play · +3⚡") {
		t.Errorf("turn 1 summary wrong:\n%s", out)
	}
	if !strings.Contains(out, "Turn 2 · 1 play · +2⚡") {
		t.Errorf("turn 2 summary wrong:\n%s", out)
	}
}

// TestOpenBubbleShowsEvents: enter/right expands a bubble; its event lines
// appear indented beneath the header.
func TestOpenBubbleShowsEvents(t *testing.T) {
	l := newLog(turnStream())
	l.HandleKey(nil, "up") // cursor onto Turn 1 header
	l.HandleKey(nil, "enter")
	out := ansi.Strip(l.View(nil, 60, 8))
	for _, want := range []string{"Turn 1", "P0 played Knight", "P0 score ⚡3", "P0 ended turn"} {
		if !strings.Contains(out, want) {
			t.Errorf("open bubble missing %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "▸ Turn 2") {
		t.Errorf("closed neighbor should keep its ▸:\n%s", out)
	}
	if strings.Contains(out, "P1 played Farmer") {
		t.Errorf("turn 2 must stay hidden while closed:\n%s", out)
	}
}

// TestCollapseLeft: left collapses back onto the header row.
func TestCollapseLeft(t *testing.T) {
	l := newLog(turnStream())
	l.HandleKey(nil, "up")
	l.HandleKey(nil, "enter")
	l.HandleKey(nil, "left")
	out := ansi.Strip(l.View(nil, 60, 5))
	if strings.Contains(out, "played Knight") {
		t.Errorf("bubble should be closed:\n%s", out)
	}
	rows := l.rows()
	if rows[l.sel].kind != rowTurn || rows[l.sel].turnNo != 1 {
		t.Errorf("cursor should sit on Turn 1 header after collapse, got %+v", rows[l.sel])
	}
}

// TestHalfPopulatedTail: the open current turn grows as events stream in —
// first sight shows one event, later sight shows two.
func TestHalfPopulatedTail(t *testing.T) {
	evs := turnStream()[:6] // turn 2 opened, no plays yet
	l := newLog(evs)
	l.HandleKey(nil, "right") // cursor rests on Turn 2 (the live tail); open it
	out := ansi.Strip(l.View(nil, 60, 9))
	if strings.Contains(out, "played Farmer") {
		t.Errorf("nothing played yet in turn 2:\n%s", out)
	}
	// Bot's play arrives via poll → same Log sees a longer stream.
	l.SetEvents(func() []api.Event { return turnStream() })
	out = ansi.Strip(l.View(nil, 60, 9))
	if !strings.Contains(out, "P1 played Farmer") {
		t.Errorf("half-populated turn should gain the play:\n%s", out)
	}
}

// TestSelectedEventAccessor: on an event row it yields the shared-stream
// index + event; on a header it reports false.
func TestSelectedEventAccessor(t *testing.T) {
	l := newLog(turnStream())
	l.HandleKey(nil, "up")
	l.HandleKey(nil, "enter") // open turn 1
	_, _, ok := l.SelectedEvent()
	if ok {
		t.Fatal("header row must not report an event")
	}
	l.HandleKey(nil, "down") // first event row: card_drawn Farmer
	idx, ev, ok := l.SelectedEvent()
	if !ok || idx != 0 || ev.Detail != "Farmer" {
		t.Errorf("got idx=%d ev=%+v ok=%v, want 0/Farmer/true", idx, ev, ok)
	}
}

// TestTailFollow: cursor parked on the newest row rides along as events
// arrive; a cursor parked up in history stays put.
func TestTailFollow(t *testing.T) {
	evs := turnStream()
	l := newLog(evs)
	l.HandleKey(nil, "right") // open turn 2 so events become rows
	l.View(nil, 60, 12)       // a frame renders → cursor clamps like real use
	before := l.sel
	l.SetEvents(func() []api.Event {
		extra := append(append([]api.Event{}, evs...),
			api.Event{Type: "card_played", Player: 1, CardID: "x", Detail: "Dog"})
		return extra
	})
	l.View(nil, 60, 12)
	if l.sel <= before {
		t.Errorf("tail cursor should advance with new rows (sel %d → %d)", before, l.sel)
	}

	// Parked cursor stays.
	l2 := newLog(evs)
	l2.HandleKey(nil, "up") // leave the bottom
	l2.View(nil, 60, 12)
	parked := l2.sel
	l2.SetEvents(func() []api.Event {
		extra := append(append([]api.Event{}, evs...),
			api.Event{Type: "card_played", Player: 1, CardID: "x", Detail: "Dog"})
		return extra
	})
	l2.View(nil, 60, 12)
	if l2.sel != parked {
		t.Errorf("parked cursor moved (%d → %d)", parked, l2.sel)
	}
}

// TestEmptyAndInertKeys: no events renders the empty state; unmapped keys
// emit nil and never move the cursor.
func TestEmptyAndInertKeys(t *testing.T) {
	l := newLog(nil)
	if out := ansi.Strip(l.View(nil, 40, 5)); !strings.Contains(out, "(no events yet)") {
		t.Errorf("got %q, want empty state", out)
	}
	for _, key := range []string{"x", "tab", "esc", "ctrl+c", "shift+up"} {
		l2 := newLog(turnStream())
		l2.View(nil, 60, 9) // prime: first touch snaps the cursor to the tail
		sel := l2.sel
		if act := l2.HandleKey(nil, key); act != nil {
			t.Errorf("%q returned %+v, want nil", key, act)
		}
		if key == "esc" || key == "tab" || key == "ctrl+c" {
			continue // zoom keys may legitimately be consumed upstream too
		}
		if l2.sel != sel {
			t.Errorf("%q moved cursor %d → %d", key, sel, l2.sel)
		}
	}
}

// TestOpenStateSurvivesGrowth: an expanded bubble stays expanded when the
// stream re-derives underneath it.
func TestOpenStateSurvivesGrowth(t *testing.T) {
	evs := turnStream()
	l := newLog(evs)
	l.HandleKey(nil, "up")
	l.HandleKey(nil, "enter") // open turn 1
	l.SetEvents(func() []api.Event {
		extra := append(append([]api.Event{}, evs...),
			api.Event{Type: "score_update", Player: 0, Detail: "9"})
		return extra
	})
	out := ansi.Strip(l.View(nil, 60, 12))
	if !strings.Contains(out, "P0 played Knight") {
		t.Errorf("open flag lost across re-derive:\n%s", out)
	}
}
