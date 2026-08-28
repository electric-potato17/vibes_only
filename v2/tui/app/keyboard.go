package app

import (
	"github.com/phil/cardgame/v2/tui/api"

	"github.com/phil/cardgame/v2/tui/panel"
)

// Keyboard is the navigation core: which leaf owns the keyboard, and how the
// arrow keys walk between leaves. The whole topology is DATA (steps/jumps);
// the dispatcher is a tiny state machine per CONTRACT Part 1:
//
//	zoomed    + esc/tab   → unzoom (key consumed, NOT forwarded)
//	zoomed    + other key → forwarded to the focused leaf only
//	!zoomed   + enter/tab → zoom the focused leaf if it is Active
//	!zoomed   + arrows    → step focus per the table (never reach a leaf)
//	otherwise             → forwarded to the focused leaf
type Keyboard struct {
	leaves []panel.Panel
	meta   []panel.LeafMeta
	focus  int
	zoomed bool
	active func(panel.Panel, *api.GameState) bool // nil = always true
}

// Leaf order is FIXED: [board, log, info, hand].
func NewKeyboard(leaves []panel.Panel, meta []panel.LeafMeta, active func(panel.Panel, *api.GameState) bool) *Keyboard {
	return &Keyboard{leaves: leaves, meta: meta, active: active}
}

// steps is the unzoomed arrow topology over leaf indices.
var steps = map[int]map[string]int{
	0: {"down": 1}, // board → details row
	1: {"up": 0, "left": 2, "right": 2, "down": 3},
	2: {"up": 0, "left": 1, "right": 1, "down": 3},
	3: {"up": 1}, // hand → details row
}

// jumps are explicit focus commands that work from anywhere, bypassing
// Active checks.
var jumps = map[string]int{"i": 2} // i → info, zoomed

// HandleKey routes one key per the dispatch table above. Returns whatever
// action the focused leaf emitted (nil for pure navigation).
func (kb *Keyboard) HandleKey(g *api.GameState, k string) *api.Action {
	if kb.zoomed {
		switch k {
		case "esc", "tab":
			kb.zoomed = false
			return nil
		}
		return kb.leaves[kb.focus].HandleKey(g, k)
	}
	switch k {
	case "tab":
		// tab toggles zoom. enter is NOT here — it is the leaf's
		// primary action (play for hand, etc.) and must fall through
		// to the leaf's HandleKey below.
		if kb.Active(kb.leaves[kb.focus], g) {
			kb.zoomed = true
		}
		return nil
	case "up", "down", "left", "right":
		if next, ok := steps[kb.focus][k]; ok {
			kb.focus = next
		}
		return nil
	}
	if kb.Jump(k, g) {
		return nil
	}
	return kb.leaves[kb.focus].HandleKey(g, k)
}

// Jump applies an explicit jump key. Returns true when the key was in the
// table (focus moved + zoomed), false otherwise. Bypasses Active.
func (kb *Keyboard) Jump(k string, g *api.GameState) bool {
	idx, ok := jumps[k]
	if !ok {
		return false
	}
	kb.focus = idx
	kb.zoomed = true
	return true
}

// Leaf returns leaf i for the layout renderer.
func (kb *Keyboard) Leaf(i int) panel.Panel { return kb.leaves[i] }

// Focused returns the leaf that currently owns the keyboard.
func (kb *Keyboard) Focused() panel.Panel { return kb.leaves[kb.focus] }

// FocusedHelp surfaces the focused leaf's help row.
func (kb *Keyboard) FocusedHelp() string {
	if kb.focus < len(kb.meta) {
		return kb.meta[kb.focus].Help
	}
	return ""
}

// Zoomed reports whether the focused leaf is expanded full-screen.
func (kb *Keyboard) Zoomed() bool { return kb.zoomed }

// Unzoom collapses any zoom.
func (kb *Keyboard) Unzoom() { kb.zoomed = false }

// Focus is the focused leaf's index (layout titles use it).
func (kb *Keyboard) Focus() int { return kb.focus }

// Active probes a leaf's activity through the injected policy (nil policy =
// everything active).
func (kb *Keyboard) Active(p panel.Panel, g *api.GameState) bool {
	if kb.active == nil {
		return true
	}
	return kb.active(p, g)
}
