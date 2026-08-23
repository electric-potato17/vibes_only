package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// ChipWidth is the hand-chip label width in cells (legacy view.go chipWidth).
// Callers build labels with Pad(label, ChipWidth) so every chip occupies the
// same number of cells no matter how short its text is.
const ChipWidth = 14

// ChipStride is the horizontal advance of one chip in a chip row: the label
// plus the chip style's 1-cell left and right padding, plus the 1-cell gap
// between neighbors (legacy handView stride = chipWidth + 3 = 17).
const ChipStride = ChipWidth + 3

// caret is the "▲" under-cursor style (legacy view.go caret).
var caret = lipgloss.NewStyle().Foreground(lipgloss.Color("228")).Bold(true)

// Chip is one cell of a chip row: a pre-padded plain label plus the style to
// render it with (e.g. normal vs. selected). The row itself is stateless —
// every chip is fully described by its own label and style.
type Chip struct {
	Label string        // pre-padded plain text (caller pads via Pad)
	Style lipgloss.Style
}

// PerRow reports how many chips of the given stride fit in inner cells.
// The result is always at least 1, so a row always renders.
func PerRow(inner, stride int) int {
	if stride < 1 {
		return 1
	}
	return max(1, inner/stride)
}

// Rows renders each chip with its own Style and lays them out in rows of
// perRow chips, joining each row with a single space. Chip j of a row
// occupies columns [j*stride, j*stride+stride) of the rendered row, so a
// caller overlaying a caret can compute its column from the stride alone.
// An empty chip list yields zero rows — callers render their own empty note.
func Rows(chips []Chip, perRow int) []string {
	if perRow < 1 {
		perRow = 1
	}
	var rows []string
	for start := 0; start < len(chips); start += perRow {
		end := min(start+perRow, len(chips))
		parts := make([]string, end-start)
		for i := start; i < end; i++ {
			parts[i-start] = chips[i].Style.Render(chips[i].Label)
		}
		rows = append(rows, strings.Join(parts, " "))
	}
	return rows
}

// CaretRow returns the caret line for a chip row: spaces up to the column
// under chip pos, then a styled "▲". pos is the GLOBAL chip index; the
// caller is responsible for only requesting a caret when pos actually lies
// in the row being rendered (and within the last row's range). pos < 0 means
// "no caret" and yields the empty string.
//
// stride is the chip's row advance (label + 2 pad cells + 1 gap, ChipStride
// for hand chips); perRow is how many chips the row holds.
func CaretRow(pos, perRow, stride int) string {
	if pos < 0 {
		return ""
	}
	if perRow < 1 {
		perRow = 1
	}
	if stride < 1 {
		stride = 1
	}
	return strings.Repeat(" ", (pos%perRow)*stride+1) + caret.Render("▲")
}
