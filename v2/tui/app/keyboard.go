package app

import (
	"github.com/phil/cardgame/v2/tui/api"

	"github.com/phil/cardgame/v2/tui/panel"
)

// Keyboard is the navigation core: which leaf owns the keyboard, and how the
// arrow keys walk between leaves. The whole topology is DATA (steps/jumps).
//
// Two modes:
//
//	focused + esc/tab → unfocus (key consumed, NOT forwarded)
//	focused + other   → forwarded to the focused leaf only
//	!focused + tab    → focus the active leaf (no visual change)
//	!focused + arrows → step focus per the table (never reach a leaf)
//	otherwise         → forwarded to the focused leaf
type Keyboard struct {
	leaves []panel.Panel
	meta   []panel.LeafMeta
	focus  int
	focused bool       // true = arrows go to leaf; false = arrows navigate panels
	active func(panel.Panel, *api.GameState) bool // nil = always true
}

// Leaf order is FIXED: [board, log, info, hand].
func NewKeyboard(leaves []panel.Panel, meta []panel.LeafMeta, active func(panel.Panel, *api.GameState) bool) *Keyboard {
	return &Keyboard{leaves: leaves, meta: meta, active: active}
}

// steps is the unfocused arrow topology over leaf indices.
var steps = map[int]map[string]int{
	0: {"down": 1}, // board → details row
	1: {"up": 0, "left": 2, "right": 2, "down": 3},
	2: {"up": 0, "left": 1, "right": 1, "down": 3},
	3: {"up": 1}, // hand → details row
}

// jumps are explicit focus commands that work from anywhere, bypassing
// Active checks.
var jumps = map[string]int{"i": 2} // i → info, focused

// HandleKey routes one key per the dispatch table above. Returns whatever
// action the focused leaf emitted (nil for pure navigation).
func (kb *Keyboard) HandleKey(g *api.GameState, k string) *api.Action {
	if kb.focused {
		switch k {
		case "esc", "tab":
			kb.focused = false
			return nil
		}
		return kb.leaves[kb.focus].HandleKey(g, k)
	}
	switch k {
	case "tab":
		// tab enters focus mode on the active leaf. No visual zoom.
		if kb.Active(kb.leaves[kb.focus], g) {
			kb.focused = true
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
// table (focus moved + focused), false otherwise. Bypasses Active.
func (kb *Keyboard) Jump(k string, g *api.GameState) bool {
	idx, ok := jumps[k]
	if !ok {
		return false
	}
	kb.focus = idx
	kb.focused = true
	return true
}

// Leaf returns leaf i for the layout renderer.
func (kb *Keyboard) Leaf(i int) panel.Panel { return kb.leaves[i] }

// FocusedLeaf returns the leaf that currently owns the keyboard.
func (kb *Keyboard) FocusedLeaf() panel.Panel { return kb.leaves[kb.focus] }

// FocusedHelp surfaces the focused leaf's help row.
func (kb *Keyboard) FocusedHelp() string {
	if kb.focus < len(kb.meta) {
		return kb.meta[kb.focus].Help
	}
	return ""
}

// InFocus reports whether the focused leaf is in focus mode (arrows go to it).
func (kb *Keyboard) InFocus() bool { return kb.focused }

// Unfocus exits focus mode.
func (kb *Keyboard) Unfocus() { kb.focused = false }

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