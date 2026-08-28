// Package panel holds the behavioral core of the v2 TUI.
package panel

import (
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/ui"
)

// MenuActionType is a sentinel action type for menu selections.
// It never goes to the server — the App intercepts it.
const MenuActionType = "menu_select_preset"

// Menu is the startup preset selection panel.
type Menu struct {
	presets []api.PresetDeck
	cursor  int
	loaded  bool
	err     string
}

// NewMenu creates a menu panel. Presets are fetched async via a callback
// the App provides after construction (wiring, not messaging).
func NewMenu() *Menu {
	return &Menu{}
}

// SetPresets injects the preset list after async fetch completes.
func (m *Menu) SetPresets(presets []api.PresetDeck, err string) {
	m.presets = presets
	m.loaded = true
	m.err = err
	if m.cursor >= len(presets) {
		m.cursor = len(presets) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

// HandleKey navigates the list and emits a menu_select_preset action on Enter.
func (m *Menu) HandleKey(g *api.GameState, k string) *api.Action {
	if !m.loaded {
		return nil
	}
	switch k {
	case "up", "k":
		m.cursor--
	case "down", "j":
		m.cursor++
	case "enter", " ":
		if m.cursor >= 0 && m.cursor < len(m.presets) {
			return &api.Action{
				Type: MenuActionType,
				Payload: map[string]any{
					"preset_id": m.presets[m.cursor].ID,
				},
			}
		}
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.presets) {
		m.cursor = len(m.presets) - 1
	}
	return nil
}

// View renders the preset list.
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
		prefix := "  "
		style := ui.Dim
		if i == m.cursor {
			prefix = "▶ "
			style = ui.FocusHead
		}
		name := style.Render(prefix + p.Name)
		desc := ui.Dim.Render("  " + p.Description)
		cards := ui.Dim.Render("  cards: " + formatCardMap(p.Cards))
		lines = append(lines, name, desc, cards, "")
	}
	body := strings.Join(lines, "\n")
	wrapped := ui.Wrap(body, w)
	return strings.Join(wrapped, "\n")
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