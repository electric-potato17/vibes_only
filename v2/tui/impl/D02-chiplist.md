# D02 — chiplist control

Package: `tui/ui` · Builds on: D01 · Port from: `tui/view.go` (`handView` chip loop + caret row, `renderBoard`, `boardRow`)

The one chip-row shape behind hand cards and board rows. Stateless.

## API

```go
type Chip struct {
    Label string        // pre-padded plain text (caller pads via ui.Pad)
    Style lipgloss.Style
}

// PerRow: how many chips of the given stride fit in innerWidth.
func PerRow(inner, stride int) int   // max(1, inner/stride)

// Rows: chips joined with single spaces, wrapped every perRow chips.
func Rows(chips []Chip, perRow int) []string

// CaretRow: blank line with "▲" under chip `pos`. pos is the GLOBAL chip
// index; it must lie inside the LAST rendered row's range — caller decides.
// stride = label width + 3 (label + 2 pad cells + 1 gap).
func CaretRow(pos, perRow, stride int) string
```

Legacy constants to keep identical: `chipWidth = 14`, stride = 17.

## Rules

1. Rows join chips with `" "` (1 cell), so column i in a row starts at
   `(i%perRow)*stride`.
2. `CaretRow`: spaces up to `(pos%perRow)*stride+1`, then styled "▲".
3. No caret row when caller passes pos < 0 — support that as "no caret".
4. Empty chip list → zero rows (caller renders its own empty note).

## Tests

- `TestRowsWrapCount`: 7 chips, perRow 3 → 3 rows.
- `TestCaretColumn`: pos 4, perRow 3 → caret at col 4*17+1... verify against
  legacy `handView` math (`(m.caret-start)*stride+1`).
- `TestNoCaret`: pos -1 → empty string.
- Golden test: 5 chips with one selected style renders byte-identical to a
  fixture string captured from current `handView` output for the same input.

## Done when

`go test ./ui/` green. Imports: lipgloss only (+ nothing from api).
