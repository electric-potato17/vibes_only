# D15 — layout + header

Package: `tui` (root) · Builds on: D03, D06, D08 · Port from: `tui/view.go` (`View` assembly, `boardsView`, `bottomRowView`, `rowView`, `rowViewFlex`, `headerView`, strips)

Geometry tables + two pure functions. No state besides cached w/h.

## API

```go
type Region int
const (Boards Region = iota; Details; Hand)

type Layout struct{ W, H int }
func (l *Layout) Resize(w, h int)

// Place: chrome-wraps each region's content, positions per tables, applies
// focus styling from kb. Zoomed mode swaps to the strip variant table.
func (l *Layout) Place(contents map[Region]string, kb *Keyboard) string

// Header: title line — game name, turn, whose turn, cards-in-play, phase.
func Header(g *api.GameState, events []api.Event) string
```

## Rules

1. Unzoomed layout matches legacy screen shape: YOU/ENEMY boards top row
   (edge-anchored, gap ≥2), middle flex row LOG | FLOATERS | INFO (floater
   boxed ≥124 cols, bare+truncated below, side boxes 28 wide below 100),
   hand full width bottom. Port the arithmetic from `bottomRowView` /
   `rowViewFlex` verbatim where possible.
2. Zoomed variants: focused region expands; other regions render as their
   one-line strips (port `boardsStrip`/`detailsStrip`/`handStrip`). Mode must
   be visible in one glance.
3. Focus styling: the focused leaf's box gets Chrome(focused=true); when
   unzoomed and focus is a collective region (details), BOTH log and info
   boxes show focused headers (legacy paneHead behavior).
4. Floaters slot receives `AnimStrip` output already rendered by caller —
   Place only boxes/positions it.
5. Header: port `headerView` including deck-exhausted win-scan over events
   tail. Nil g → "".

## Tests

- Golden fixtures at widths 100 / 124 / 80 for unzoomed Place with stub
  contents ("B","D","H") asserting structure (top row split, middle flex).
- `TestZoomedStrips`: zoomed on each leaf → other regions appear as single
  dim lines starting "▣".
- `TestFocusBorderFollowsKeyboard`: move kb.focus → different box gets the
  focus-colored border in output.
- `TestHeaderGameOver`: fixture world phase=game_over + deck_exhausted event
  → "(deck exhausted)" variant.

## Done when

Green; renders byte-stable across runs (no clock, no map-iteration order in
output paths).
