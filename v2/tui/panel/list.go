// Package panel holds the behavioral core of the v2 TUI.
package panel

import (
	"github.com/charmbracelet/lipgloss"

	"github.com/phil/cardgame/v2/tui/api"
)

// ListItem is one row in a List: a header plus optional expandable content,
// and an action for the primary (Enter) key.
type ListItem interface {
	// Header is the one-line row, always rendered.
	Header() string
	// Content is the expanded detail block ("" = not expandable).
	Content() string
	// OnSelect is the primary action, fired on Enter/space. The consumer
	// (Menu/Shop/etc.) owns what happens; the List never invents behavior.
	OnSelect() *api.Action
}

// BackKey is an optional ListItem contract for app-directed back navigation.
// OnExit fires when esc is pressed at the root level (no section expanded),
// letting the List emit a consumer exit action without the consumer parsing
// the escape key itself. q stays consumer-owned everywhere (Task 05 split).
type BackKey interface {
	OnExit() *api.Action
}

// List is a generic navigable row list with optional per-row expansion. It
// owns selection, open-state, cursor clamping, and tail-following; the items
// own their own header/content/action. Pure interaction state, no world.
type List struct {
	items []ListItem
	sel   int
	open  map[int]bool
	tail  bool
	prev  int
}

// NewList creates a List.
func NewList(items []ListItem) *List {
	return &List{items: items, open: make(map[int]bool)}
}

// SetItems replaces the item slice, resetting selection and open-state.
func (l *List) SetItems(items []ListItem) {
	l.items = items
	l.sel = 0
	l.open = make(map[int]bool)
	l.prev = 0
}

// EnableTailFollow makes the cursor pin to the live tail when the list grows.
func (l *List) EnableTailFollow() { l.tail = true }

// Sel returns the current cursor position over flattened rows.
func (l *List) Sel() int { return l.sel }

// ItemAt resolves a flattened row to its item index and whether it's a
// content row (the second line of an open item).
func (l *List) ItemAt(row int) (idx int, isContent bool) {
	for i := range l.items {
		if row == 0 {
			return i, false
		}
		row--
		if l.open[i] {
			if row == 0 {
				return i, true
			}
			row--
		}
	}
	return 0, false
}

// openable reports whether an item can expand (has content).
func (l *List) openable(i int) bool { return l.items[i].Content() != "" }

// visibleRows is the flattened row count: one per item plus one per open item.
func (l *List) visibleRows() int {
	n := len(l.items)
	for i := range l.items {
		if l.open[i] {
			n++
		}
	}
	return n
}

// clampSel pins selection into range; follows the tail when enabled.
func (l *List) clampSel() {
	n := l.visibleRows()
	if n == 0 {
		l.sel, l.prev = 0, 0
		return
	}
	if l.tail && (l.prev == 0 || (l.prev > 0 && l.sel == l.prev-1 && n > l.prev)) {
		l.sel = n - 1
	}
	if l.sel >= n {
		l.sel = n - 1
	}
	if l.sel < 0 {
		l.sel = 0
	}
	l.prev = n
}

// HandleKey routes keys. Enter/space fire the item's OnSelect (the primary
// action). Right expands the focused item, left collapses it. esc collapses
// an open section and, at the root, fires a BackKey item's OnExit. Up/down
// walk. Navigation keys are consumed; everything else falls through.
func (l *List) HandleKey(k string) *api.Action {
	if len(l.items) == 0 {
		return nil
	}
	l.clampSel()

	switch k {
	case "up", "k":
		l.sel--
	case "down", "j":
		l.sel++
	case "enter", " ":
		idx, _ := l.ItemAt(l.sel)
		return l.items[idx].OnSelect()
	case "right":
		idx, _ := l.ItemAt(l.sel)
		if l.openable(idx) {
			l.open[idx] = true
		}
	case "left":
		idx, _ := l.ItemAt(l.sel)
		l.open[idx] = false
	case "esc":
		if l.collapseOpen() {
			return nil
		}
		idx, _ := l.ItemAt(l.sel)
		if x, ok := l.items[idx].(BackKey); ok {
			return x.OnExit()
		}
	}
	l.clampSel()
	return nil
}

// collapseOpen closes the focused item if it is open, else the first open
// item. Returns true if a section was collapsed (esc undone, not exited).
func (l *List) collapseOpen() bool {
	idx, _ := l.ItemAt(l.sel)
	if l.open[idx] {
		l.open[idx] = false
		return true
	}
	for i := range l.items {
		if l.open[i] {
			l.open[i] = false
			return true
		}
	}
	return false
}

// View renders the flattened rows (header + open content) into width w.
// focusStyle draws the cursor row; dimStyle the rest.
func (l *List) View(w int, focusStyle, dimStyle lipgloss.Style) string {
	if len(l.items) == 0 {
		return dimStyle.Render("(empty)")
	}
	l.clampSel()

	var lines []string
	row := 0
	for i, item := range l.items {
		prefix, style := "▸ ", dimStyle
		if row == l.sel {
			prefix, style = "▶ ", focusStyle
		}
		if l.open[i] {
			prefix = "▾ " // open arrow takes priority over selection marker
			if row == l.sel {
				prefix = "▼ "
			}
		}
		lines = append(lines, style.Render(prefix+item.Header()))
		row++

		if l.open[i] && l.openable(i) {
			cs := dimStyle
			if row == l.sel {
				cs = focusStyle
			}
			lines = append(lines, cs.Render("    "+item.Content()))
			row++
		}
	}
	for i := range lines {
		lines[i] = lipgloss.NewStyle().Width(w).Render(lines[i])
	}
	return join(lines, "\n")
}