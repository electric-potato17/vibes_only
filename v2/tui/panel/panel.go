// Package panel holds the behavioral core of the v2 TUI: the Panel contract
// every interactive unit satisfies, plus the tiny types the contract names.
// Per CONTRACT.md Part 1: a panel is a pure(ish) function pair over the world
// — the world is passed in, never stored; panels own ONLY their interaction
// state (caret, selection, scroll offsets).
package panel

import (
	"github.com/phil/cardgame/v2/tui/api"
)

// Panel is the whole behavioral core: two methods, nothing else.
type Panel interface {
	// Act on a key. Called only while this panel holds the keyboard
	// (focused AND zoomed). Mutates ONLY its own interaction state.
	// Returns an action for the App to send, or nil.
	HandleKey(g *api.GameState, k string) *api.Action

	// Render content into w×h. Pure function of (world, own state, size).
	// No border, no title, no position.
	View(g *api.GameState, w, h int) string
}

// Screen is a full-screen scene like Panel, but NOT a keyboard leaf. It has
// the same two-method contract, yet lives outside the Keyboard topology: App
// routes to it directly via the mode switch (menu, shop), never through focus
// or zoom. Keeping the two roles named separately documents why Menu/Shop don't
// go through Keyboard and why a leaf must satisfy Panel, not Screen.
type Screen interface {
	// Act on a key. Called only while this screen holds the input. Mutates
	// ONLY its own interaction state. Returns an action for the App to send.
	HandleKey(g *api.GameState, k string) *api.Action

	// Render the whole scene into w×h. Pure-ish function of (world, state).
	View(g *api.GameState, w, h int) string
}

// Activatable is an optional capability. Absent = always active.
// Nil world → false.
type Activatable interface {
	Active(g *api.GameState) bool
}

// Lens is a pure reader the root injects (the one sibling bridge).
type Lens func(g *api.GameState) *api.Card

// LeafMeta is composition data (titles/help), one row per keyboard leaf.
type LeafMeta struct{ Title, Help string }
