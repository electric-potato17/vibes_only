# D14 — keyboard

Package: `tui` (root) · Builds on: D06 · Port from: `tui/model.go` zoom/focus machinery (`regions`, `regionOf`, `neighborRegion`, the KeyMsg router — mostly DELETE, keep semantics)

## API

```go
type Keyboard struct {
    leaves []Panel
    meta   []LeafMeta
    focus  int
    zoomed bool
    active func(Panel, *api.GameState) bool   // nil = always true
}

func NewKeyboard(leaves []Panel, meta []LeafMeta, active func(Panel, *api.GameState) bool) *Keyboard

func (kb *Keyboard) HandleKey(g *api.GameState, k string) *api.Action
func (kb *Keyboard) Jump(k string, g *api.GameState) bool
func (kb *Keyboard) Leaf(i int) Panel          // for layout
func (kb *Keyboard) Focused() Panel
func (kb *Keyboard) FocusedHelp() string
func (kb *Keyboard) Zoomed() bool
func (kb *Keyboard) Unzoom()
func (kb *Keyboard) Active(p Panel, g *api.GameState) bool  // probe wrapper
```

Leaf order is FIXED: `[board, log, info, hand]` (indices 0–3).

## Tables (the whole nav topology, as data)

```go
var steps = map[int]map[string]int{
    0: {"down": 1},                    // board → details row
    1: {"up": 0, "left": 2, "right": 2, "down": 3},
    2: {"up": 0, "left": 1, "right": 1, "down": 3},
    3: {"up": 1},                      // hand → details row
}
var jumps = map[string]int{"i": 2}     // i → info, zoomed
```

(left/right from details land on info — sub-pane default; fine-tune targets
if tests read better, but keep it DATA.)

## Rules

1. Dispatch exactly per CONTRACT Part 1: zoomed+exit → unzoom;
   !zoomed+enter/tab → zoom if Active; !zoomed+arrows → steps; else delegate.
2. Unknown keys at any layer: consumed, nil action, no state change.
3. Jump sets focus+zoomed=true, bypassing Active (explicit command), works
   in both modes; returns false when key not in table.
4. No transport keys here (`,`/`.` are App-level), no quit here.

## Tests — FAKE PANELS ONLY (no real panels, no api server)

Scripted panel: records received keys, returns canned action for one magic key.

- `TestOverviewArrowsStayOutOfWorkspace`: unzoomed arrows never reach any
  leaf's HandleKey; focus changes per steps table.
- `TestEnterGatedByActive`: active=false → enter does not zoom.
- `TestEscAlwaysExits`: zoomed + esc/tab → unzoom, key NOT forwarded.
- `TestZoomedDelegation`: zoomed "x" reaches focused leaf only.
- `TestJumpFromAnywhere`: jump("i") from leaf 3 lands focus 2 zoomed.
- `TestUnknownKeyInert`.
- `TestFocusedHelp`: meta rows surface through FocusedHelp.

## Done when

Green WITHOUT importing tui/panel's concrete panels or api.Client — proves
isolation invariant #7.
