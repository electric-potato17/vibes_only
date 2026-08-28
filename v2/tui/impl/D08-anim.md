# D08 — animation strip + cursor semantics

Package: `tui/panel` · Builds on: D07, D01 · Port from: `tui/view.go` `animView` + `tui/model.go` age ladder (NO timers port over)

Pure render of the event window behind a cursor. No floater type, no clock.

## API

```go
const MaxAge = 4   // rows in the strip (legacy floaterMaxAge)

// AnimStrip renders the last MaxAge events BEFORE cursor as rising, fading
// lines. Row for event i: r = (cursor-1 - i), so newest sits at bottom row
// MaxAge-1... MATCH legacy orientation: age0 (brightest) renders on the
// LOWEST row and older events sit higher. Content only — boxing/title are
// layout's job.
func AnimStrip(events []api.Event, cursor, w int) []string
```

Legacy fade ladder to reuse verbatim: age0 bold 226, age1 bold 214,
age2 243, age3 238.

## Rules

1. Only events with index `i < cursor` render; `age = cursor-1-i`; skip
   `age >= MaxAge`.
2. Multiple events on one row join with 3 spaces.
3. Empty rows render as `"·"` dim placeholder (caller may override).
4. Each line truncated to w.
5. Score events use `AnimText` folding from the OLDEST event in the window
   (documented limitation from D07).
6. Deterministic: same (events, cursor) → identical bytes. No time.Now.

## Tests

- `TestAgeLadder`: 4 synthetic events, cursor=4 → four rows, styles in
  legacy order, newest on the correct side (assert against fixture).
- `TestScrubDeterminism`: same inputs twice → byte-equal output; cursor=2 vs
  cursor=3 differ.
- `TestCursorClampSemantics`: cursor=0 → all dots; cursor>len → same as
  cursor=len.
- `TestScoreFold`: two score_updates in window show cumulative-correct deltas.

## Done when

`go test ./panel/ -run Anim` green. Zero imports of time.
