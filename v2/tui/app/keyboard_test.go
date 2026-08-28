package app

import (
	"testing"

	"github.com/phil/cardgame/v2/tui/api"

	"github.com/phil/cardgame/v2/tui/panel"
)

// fakeLeaf records every key it receives and emits a canned action for one
// magic key. Pure panel.Package types only — no concrete panels, no server.
type fakeLeaf struct {
	title string
	help  string
	keys  []string // received keys (forwaded only)
	act   *api.Action
	on    bool
}

func (f *fakeLeaf) HandleKey(g *api.GameState, k string) *api.Action {
	f.keys = append(f.keys, k)
	return f.act
}

func (f *fakeLeaf) View(g *api.GameState, w, h int) string { return "" }
func (f *fakeLeaf) Active(g *api.GameState) bool           { return f.on }

func fakeActive(p panel.Panel, g *api.GameState) bool {
	return p.(*fakeLeaf).on
}

func fakeKB(on ...bool) (*Keyboard, []*fakeLeaf) {
	var leaves []panel.Panel
	var fakes []*fakeLeaf
	for i, o := range on {
		f := &fakeLeaf{title: string(rune('A' + i)), help: "help-" + string(rune('a'+i)), on: o}
		fakes = append(fakes, f)
		leaves = append(leaves, f)
	}
	meta := []panel.LeafMeta{
		{Title: "A", Help: "help-a"},
		{Title: "B", Help: "help-b"},
		{Title: "C", Help: "help-c"},
		{Title: "D", Help: "help-d"},
	}
	return NewKeyboard(leaves, meta, fakeActive), fakes
}

func totalKeys(fakes []*fakeLeaf) int {
	n := 0
	for _, f := range fakes {
		n += len(f.keys)
	}
	return n
}

// TestOverviewArrowsStayOutOfWorkspace: unzoomed arrows never reach any
// leaf's HandleKey; focus changes per the steps table.
func TestOverviewArrowsStayOutOfWorkspace(t *testing.T) {
	kb, fakes := fakeKB(true, true, true, true)

	for _, k := range []string{"down", "down", "up", "left", "right"} {
		if act := kb.HandleKey(nil, k); act != nil {
			t.Fatalf("%q emitted %+v", k, act)
		}
	}
	if got := totalKeys(fakes); got != 0 {
		t.Fatalf("arrows reached leaves %d times; must be pure navigation", got)
	}
	// Trace: 0 --down--> 1 --down--> 3 --up--> 1 --left--> 2 --right--> 1
	if kb.Focus() != 1 {
		t.Errorf("final focus = %d, want 1 per steps table", kb.Focus())
	}
}

// TestEnterForwardsToLeaf: enter is the leaf's primary action — it
// always forwards to the focused leaf and never zooms. tab is the
// zoom toggle. This is the rule the user has been asking for: "enter
// means select, not expand."
func TestEnterForwardsToLeaf(t *testing.T) {
	kb, fakes := fakeKB(true, true, true, true)
	want := &api.Action{Type: "play"}
	fakes[3].act = want // hand is leaf 3

	kb.HandleKey(nil, "down") // 0→1
	kb.HandleKey(nil, "down") // 1→3 (hand)
	if act := kb.HandleKey(nil, "enter"); act != want {
		t.Errorf("enter did not forward to leaf; got %+v, want %+v", act, want)
	}
	if kb.Zoomed() {
		t.Error("enter must never zoom")
	}
	if got := totalKeys(fakes); got != 1 || len(fakes[3].keys) != 1 || fakes[3].keys[0] != "enter" {
		t.Errorf("enter delivered wrong: %v to leaf 3, want [enter]", fakes[3].keys)
	}
}

// TestTabTogglesZoom: tab is the zoom toggle, both in and out.
func TestTabTogglesZoom(t *testing.T) {
	kb, _ := fakeKB(true, true, true, true)
	kb.HandleKey(nil, "down")
	if act := kb.HandleKey(nil, "tab"); act != nil {
		t.Errorf("tab emitted %+v", act)
	}
	if !kb.Zoomed() {
		t.Error("tab should zoom")
	}
	if act := kb.HandleKey(nil, "tab"); act != nil {
		t.Errorf("tab emitted %+v", act)
	}
	if kb.Zoomed() {
		t.Error("second tab should unzoom")
	}
}

// TestEscAlwaysExits: zoomed + esc/tab unzoom and the key is NOT forwarded.
func TestEscAlwaysExits(t *testing.T) {
	for _, k := range []string{"esc", "tab"} {
		kb, fakes := fakeKB(true, true, true, true)
		kb.HandleKey(nil, "tab") // zoom (not enter — enter forwards to leaf)
		if !kb.Zoomed() {
			t.Fatal("setup: expected zoom")
		}
		if act := kb.HandleKey(nil, k); act != nil {
			t.Errorf("%q emitted %+v", k, act)
		}
		if kb.Zoomed() {
			t.Errorf("%q did not unzoom", k)
		}
		if got := totalKeys(fakes); got != 0 {
			t.Errorf("%q leaked to leaves %d times; exit keys are consumed", k, got)
		}
	}
}

// TestZoomedDelegation: zoomed non-nav key reaches ONLY the focused leaf.
func TestZoomedDelegation(t *testing.T) {
	kb, fakes := fakeKB(true, true, true, true)
	want := &api.Action{Type: "magic"}
	fakes[1].act = want

	kb.HandleKey(nil, "down") // focus leaf 1
	kb.HandleKey(nil, "tab")  // zoom (not enter — enter forwards to leaf)
	kb.HandleKey(nil, "x")

	if got := totalKeys(fakes); got != 1 || len(fakes[1].keys) != 1 {
		t.Fatalf("key delivered %d times across leaves, want once to leaf 1", got)
	}
}

// TestJumpFromAnywhere: jump("i") from leaf 3 lands focus 2, zoomed,
// bypassing an inactive info leaf.
func TestJumpFromAnywhere(t *testing.T) {
	kb, _ := fakeKB(true, true, false, true) // info INACTIVE — jump ignores it
	kb.HandleKey(nil, "down")                // focus 1
	kb.HandleKey(nil, "down")                // focus 3
	if !kb.Jump("i", nil) {
		t.Fatal("jump i not in table")
	}
	if kb.Focus() != 2 || !kb.Zoomed() {
		t.Errorf("jump landed focus=%d zoomed=%v, want 2/true", kb.Focus(), kb.Zoomed())
	}
	if kb.Jump("z", nil) {
		t.Error("unknown jump reported true")
	}
}

// TestUnknownKeyInert: unknown keys change no nav state and emit nothing at
// the keyboard layer (they may still forward when unzoomed, per dispatch).
func TestUnknownKeyInert(t *testing.T) {
	kb, _ := fakeKB(true, true, true, true)
	before := kb.Focus()
	zBefore := kb.Zoomed()
	if act := kb.HandleKey(nil, "µ"); act != nil {
		t.Errorf("unknown key emitted %+v", act)
	}
	if kb.Focus() != before || kb.Zoomed() != zBefore {
		t.Error("unknown key changed nav state")
	}
}

// TestFocusedHelp: meta rows surface through FocusedHelp.
func TestFocusedHelp(t *testing.T) {
	kb, _ := fakeKB(true, true, true, true)
	for i, want := range []string{"help-a", "help-b", "help-c", "help-d"} {
		kb.focus = i // same package: position directly
		if got := kb.FocusedHelp(); got != want {
			t.Errorf("leaf %d help = %q, want %q", i, got, want)
		}
	}
	if kb.Leaf(0) == nil {
		t.Error("Leaf accessor returned nil")
	}
}
