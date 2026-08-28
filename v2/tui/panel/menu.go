// Package panel holds the behavioral core of the v2 TUI.
package panel

import (
	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/carddb"
	"github.com/phil/cardgame/v2/tui/ui"
)

// MenuActionType is a sentinel action type for menu selections.
const MenuActionType = "menu_select_preset"

// presetItem wraps a PresetDeck as a ListItem.
type presetItem struct {
	api.PresetDeck
}

func (p presetItem) Header() string {
	count := 0
	for _, v := range p.Cards {
		count += v
	}
	return p.Name + " · " + itoa(count) + " cards"
}

func (p presetItem) Content() string {
	var parts []string
	for _, k := range sortedKeys(p.Cards) {
		parts = append(parts, carddb.Icon(k)+" "+carddb.Name(k)+"×"+itoa(p.Cards[k]))
	}
	return join(parts, "  ")
}

func (p presetItem) OnSelect() *api.Action {
	return &api.Action{
		Type: MenuActionType,
		Payload: map[string]any{"preset_id": p.ID},
	}
}

// Menu is the startup preset selection Screen using List.
type Menu struct {
	list   *List
	loaded bool
	err    string
}

// compile-time check: Menu is a first-class Screen, not a keyboard leaf.
var _ Screen = (*Menu)(nil)

// NewMenu creates the menu screen.
func NewMenu() *Menu {
	return &Menu{list: NewList(nil)}
}

func (m *Menu) SetPresets(presets []api.PresetDeck, err string) {
	items := make([]ListItem, len(presets))
	for i := range presets {
		items[i] = presetItem{presets[i]}
	}
	m.list.SetItems(items)
	m.loaded = true
	m.err = err
}

// HandleKey delegates to the List.
func (m *Menu) HandleKey(g *api.GameState, k string) *api.Action {
	if !m.loaded {
		return nil
	}
	return m.list.HandleKey(k)
}

func (m *Menu) View(g *api.GameState, w, h int) string {
	if !m.loaded {
		return center("loading presets…", w)
	}
	if m.err != "" {
		return center("error: "+m.err, w)
	}
	if len(m.list.items) == 0 {
		return center("no presets available", w)
	}

	body := m.list.View(w, ui.FocusHead, ui.Dim)

	// Scroll to keep cursor in view
	lines := splitLines(body)
	if h > 0 && len(lines) > h {
		off := max(0, min(m.list.Sel()-h+1, len(lines)-h))
		lines = lines[off : off+h]
		body = join(lines, "\n")
	}

	return body
}