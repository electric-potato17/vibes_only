// Package panel holds the behavioral core of the v2 TUI.
package panel

import (
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/carddb"
	"github.com/phil/cardgame/v2/tui/ui"
)

// MenuActionType is a sentinel action type for menu selections.
// It never goes to the server — the App intercepts it.
const MenuActionType = "menu_select_preset"

// Menu is the startup preset selection panel with bubble-style rows.
type Menu struct {
	presets []api.PresetDeck
	sel     int       // cursor index
	open    int       // which preset is expanded (-1 = none)
	loaded  bool
	err     string
}

// NewMenu creates a menu panel. Presets are fetched async via a callback
// the App provides after construction (wiring, not messaging).
func NewMenu() *Menu {
	return &Menu{sel: 0, open: -1}
}

// SetPresets injects the preset list after async fetch completes.
func (m *Menu) SetPresets(presets []api.PresetDeck, err string) {
	m.presets = presets
	m.loaded = true
	m.err = err
	if m.sel >= len(presets) {
		m.sel = len(presets) - 1
	}
	if m.sel < 0 {
		m.sel = 0
	}
	m.open = -1
}

// HandleKey navigates the list and emits a menu_select_preset action on Enter.
func (m *Menu) HandleKey(g *api.GameState, k string) *api.Action {
	if !m.loaded {
		return nil
	}
	switch k {
	case "up", "k":
		m.sel--
	case "down", "j":
		m.sel++
	case "enter", " ":
		// If on an expanded preset's card row, collapse it
		if m.open >= 0 && m.sel == m.open+1 {
			m.open = -1
			return nil
		}
		// If on a header, toggle expand or select
		if m.sel >= 0 && m.sel < len(m.presets) {
			if m.open == m.sel {
				m.open = -1 // collapse
			} else {
				m.open = m.sel // expand
			}
		}
	case "right":
		if m.sel >= 0 && m.sel < len(m.presets) && m.open != m.sel {
			m.open = m.sel
		}
	case "left":
		if m.open >= 0 {
			m.open = -1
		}
	}
	if m.sel < 0 {
		m.sel = 0
	}
	if m.sel >= len(m.presets) {
		m.sel = len(m.presets) - 1
	}
	if m.open >= len(m.presets) {
		m.open = -1
	}
	// Enter on a collapsed header = select preset
	if k == "enter" || k == " " {
		if m.open == -1 && m.sel >= 0 && m.sel < len(m.presets) {
			return &api.Action{
				Type: MenuActionType,
				Payload: map[string]any{
					"preset_id": m.presets[m.sel].ID,
				},
			}
		}
	}
	return nil
}

// View renders the preset bubbles.
func (m *Menu) View(g *api.GameState, w, h int) string {
	if !m.loaded {
		return center("loading presets…", w)
	}
	if m.err != "" {
		return center("error: "+m.err, w)
	}
	if len(m.presets) == 0 {
		return center("no presets available", w)
	}

	var lines []string
	for i, p := range m.presets {
		cardCount := 0
		for _, v := range p.Cards {
			cardCount += v
		}

		// Header row
		isSel := i == m.sel
		isOpen := m.open == i
		prefix := "▸ "
		style := ui.Dim
		if isSel {
			prefix = "▶ "
			style = ui.FocusHead
		}
		if isOpen {
			prefix = "▾ "
		}
		header := style.Render(prefix + p.Name + " · " + itoa(cardCount) + " cards")
		lines = append(lines, header)

		// Content row (shown when open)
		if isOpen {
			content := m.renderPresetCards(p)
			contentStyle := ui.Dim
			if isSel && m.sel == i+1 { // cursor on content row
				contentStyle = ui.FocusHead
			}
			lines = append(lines, contentStyle.Render("    "+content))
		}
	}

	// Clamp selection to visible rows
	visibleRows := len(lines)
	if m.sel >= visibleRows {
		m.sel = visibleRows - 1
	}
	if m.sel < 0 {
		m.sel = 0
	}

	// Scroll to keep cursor in view
	if h > 0 && visibleRows > h {
		off := max(0, min(m.sel-h+1, visibleRows-h))
		lines = lines[off : off+h]
	}

	// Truncate wide lines
	for i := range lines {
		lines[i] = lipgloss.NewStyle().Width(w).Render(lines[i])
	}

	return strings.Join(lines, "\n")
}

// renderPresetCards renders the compact inline card list for a preset.
func (m *Menu) renderPresetCards(p api.PresetDeck) string {
	var parts []string
	for _, k := range sortedKeys(p.Cards) {
		count := p.Cards[k]
		icon := carddb.Icon(k)
		name := carddb.Name(k)
		parts = append(parts, icon+" "+name+"×"+itoa(count))
	}
	return join(parts, "  ")
}

func formatCardMap(m map[string]int) string {
	var parts []string
	for _, k := range sortedKeys(m) {
		parts = append(parts, k+"×"+itoa(m[k]))
	}
	return join(parts, ", ")
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var buf []byte
	for i > 0 {
		buf = append([]byte{byte('0' + i%10)}, buf...)
		i /= 10
	}
	return string(buf)
}

func join(ss []string, sep string) string {
	if len(ss) == 0 {
		return ""
	}
	if len(ss) == 1 {
		return ss[0]
	}
	n := len(sep) * (len(ss) - 1)
	for _, s := range ss {
		n += len(s)
	}
	b := make([]byte, n)
	bp := copy(b, ss[0])
	for _, s := range ss[1:] {
		bp += copy(b[bp:], sep)
		bp += copy(b[bp:], s)
	}
	return string(b)
}

func center(s string, w int) string {
	sw := lipgloss.Width(s)
	if w <= sw {
		return s
	}
	pad := (w - sw) / 2
	return strings.Repeat(" ", pad) + s
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}