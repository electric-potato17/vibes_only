# D10 — info panel

Package: `tui/panel` · Builds on: D03, D06 · Port from: `tui/view.go` `infoView` (display half; the sel/caret-reading half is DELETED — lens replaces it)

## API

```go
type Info struct {
    scroll int    // description scroll offset
    lens   Lens   // injected at construction, never reassigned
}

func NewInfo(lens Lens) *Info
func (i *Info) HandleKey(g *api.GameState, k string) *api.Action  // up/k -1, down/j +1
func (i *Info) View(g *api.GameState, w, h int) string
```

## Rules

1. `card := i.lens(g)`; nil result or nil g → dim hint line
   "no card — highlight a card in your hand to view its details", padded to h.
2. With a card: build `Desc{Icon: carddb.Icon(key), Name: carddb.Name(key),
   Meta: legacy meta line (score, ⌛ duration, color via carddb.ColorOf),
   Body: Description or "(no description available)"}` → `CardDesc(d, w, h,
   scroll)`.
3. scroll clamps at read (never < 0; top-clamped by CardDesc).
4. Always active. Emits nothing.
5. Info NEVER reads hand/selection state — only the lens it was born with.

## Tests

- `TestNilLensResult`: lens returning nil → hint text, no panic.
- `TestShowsCard`: fixture world + lens returning a farmer → name/icon/score
  present in output.
- `TestScrollMovesWindow`: two Views differing only in internal scroll show
  different body slices.
- `TestNoCrossPanelReads`: package-level check — file imports list must not
  reference any other panel type (grep-style test or just review).

## Done when

`go test ./panel/ -run Info` green.
