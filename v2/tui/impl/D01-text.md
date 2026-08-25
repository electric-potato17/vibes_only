# D01 — text helpers

Package: `tui/ui` · Builds on: nothing · Port from: `tui/view.go` (`pad`, `wrapText`)

Width-aware string shaping. Emoji count as 2 cells — always measure with
`lipgloss.Width`, never `len`.

## API

```go
// pad pads s with spaces to exactly w cells, or hard-truncates (no ellipsis).
func Pad(s string, w int) string

// Wrap breaks s into lines of at most w cells, greedy word fill.
func Wrap(s string, w int) []string

// Truncate cuts s to at most w cells, appending tail when it actually cut.
func Truncate(s string, w int, tail string) string
```

## Rules

1. `Pad`: `width(s) >= w` → truncate to `w`. Else right-pad with spaces.
2. `Wrap`: split on whitespace; greedily fill; a word longer than `w` sits on
   its own line (do not split words); empty input → one empty line.
3. `Truncate`: append `tail` only if truncation happened; result ≤ `w`.
4. `w <= 0`: `Pad` returns s unchanged? NO — return truncated-to-0 empty
   string for Pad and Truncate; `Wrap` returns single line (matches legacy).

## Tests

- `TestPadEmoji`: `Pad("🃏 x", 8)` measures 8 cells (emoji = 2).
- `TestPadNoShrink`: input wider than w → exact width w.
- `TestWrapGreedy`: "one two three four" w=7 → ["one two", "three", "four"].
- `TestWrapLongWord`: "abcdefgh" w=3 → ["abcdefgh"] (unsplit).
- `TestTruncateTailOnlyOnCut`: no tail when it fits; tail when cut; total ≤ w.

## Done when

`go test ./ui/` green; zero imports besides lipgloss + strings + the ansi
truncate helper.
