package panel

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/phil/cardgame/v2/tui/api"
)

// feed builds a Log over n synthetic play events (P0 plays "Card01".."CardNN").
func feed(n int) (*Log, []api.Event) {
	var evs []api.Event
	for i := 1; i <= n; i++ {
		evs = append(evs, api.Event{Type: "card_played", Player: 0, CardID: "c", Detail: "Card" + pad2(i)})
	}
	return NewLog(func() []api.Event { return evs }), evs
}

func pad2(i int) string {
	if i < 10 {
		return "0" + string(rune('0'+i))
	}
	return string(rune('0'+i/10)) + string(rune('0'+i%10))
}

func linesOf(s string) []string {
	return strings.Split(s, "\n")
}

// TestScrollPinsNewest: scroll=0 shows the last h formatted events.
func TestScrollPinsNewest(t *testing.T) {
	l, _ := feed(6)
	out := l.View(nil, 40, 3)
	got := linesOf(out)
	if len(got) != 3 {
		t.Fatalf("got %d lines, want 3: %q", len(got), out)
	}
	for i, want := range []string{"04 ▶", "05 ▶", "06 ▶"} {
		if !strings.Contains(got[i], want) {
			t.Errorf("row %d = %q, want it to contain %q", i, got[i], want)
		}
	}
}

// TestScrollBack: one step back drops the newest event out of the window.
func TestScrollBack(t *testing.T) {
	l, _ := feed(6)
	l.HandleKey(nil, "down") // scroll=1
	out := ansi.Strip(l.View(nil, 40, 3))
	if strings.Contains(out, "06") {
		t.Errorf("scrolled view still shows newest event:\n%s", out)
	}
	if !strings.Contains(out, "05") {
		t.Errorf("scrolled view should end at event 05:\n%s", out)
	}
}

// TestScrollClamp: scroll=999 equals the maximum meaningful scroll.
func TestScrollClamp(t *testing.T) {
	l, _ := feed(6)
	l.HandleKey(nil, "up")
	l.scroll = 999
	capped := l.View(nil, 40, 3)

	m := max(0, 6-3) // maxVisible offset for 6 lines, h=3
	l2, _ := feed(6)
	l2.scroll = m
	want := l2.View(nil, 40, 3)
	if capped != want {
		t.Errorf("scroll=999 differs from scroll=%d:\n%q\n%q", m, capped, want)
	}
}

// TestNilWorld: no events renders "(no events yet)" without panic.
func TestNilWorld(t *testing.T) {
	l := NewLog(func() []api.Event { return nil })
	out := ansi.Strip(l.View(nil, 40, 5))
	if !strings.Contains(out, "(no events yet)") {
		t.Errorf("got %q, want the empty-state line", out)
	}
}

// TestKeysOnlyScroll: down/j scroll back one, up/k return one (floor 0);
// every other key is inert and always returns a nil action.
func TestKeysOnlyScroll(t *testing.T) {
	for _, key := range []string{"down", "j"} {
		l, _ := feed(4)
		if act := l.HandleKey(nil, key); act != nil {
			t.Errorf("%s returned %+v, want nil", key, act)
		}
		if l.scroll != 1 {
			t.Errorf("%s: scroll=%d, want 1", key, l.scroll)
		}
	}
	for _, key := range []string{"up", "k"} {
		l, _ := feed(4)
		l.HandleKey(nil, "down")
		l.HandleKey(nil, key)
		if l.scroll != 0 {
			t.Errorf("%s: scroll=%d, want back at 0", key, l.scroll)
		}
	}
	for _, key := range []string{"enter", " ", "tab", "esc", "x", "ctrl+c", "shift+up"} {
		l, _ := feed(4)
		l.HandleKey(nil, "down") // scroll=1
		if act := l.HandleKey(nil, key); act != nil {
			t.Errorf("%q returned %+v, want nil", key, act)
		}
		if l.scroll != 1 {
			t.Errorf("%q moved scroll to %d, want untouched 1", key, l.scroll)
		}
	}
	// Clamp at floor: up from 0 stays at 0.
	l, _ := feed(4)
	l.HandleKey(nil, "up")
	if l.scroll != 0 {
		t.Errorf("scroll underflowed to %d, want clamp at 0", l.scroll)
	}
}
