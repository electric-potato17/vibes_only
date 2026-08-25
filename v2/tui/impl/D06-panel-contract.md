# D06 — panel contract types

Package: `tui/panel` · Builds on: D05 · Port from: nothing (new — copy the contract verbatim)

The behavioral core. Tiny file, zero logic.

## API

```go
package panel

import (
    "github.com/phil/cardgame/v2/tui/api"
)

type Panel interface {
    // Act on a key. Called only while this panel holds the keyboard
    // (focused AND zoomed). Mutates ONLY its own interaction state.
    // Returns an action for the App to send, or nil.
    HandleKey(g *api.GameState, k string) *api.Action

    // Render content into w×h. Pure function of (world, own state, size).
    // No border, no title, no position.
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
```

## Rules

1. Copy method comments from CONTRACT.md Part 1 — they ARE the spec.
2. Nothing else lives in this file yet.

## Tests

- `TestStubSatisfies`: a stub type with both methods compiles against the
  interface; a type WITHOUT HandleKey does not (compile-time assertion via
  `var _ Panel = (*stub)(nil)`).

## Done when

`go test ./panel/` green with just these declarations + the compile assertions.
