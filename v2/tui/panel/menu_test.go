package panel

import (
	"strings"
	"testing"

	"github.com/phil/cardgame/v2/tui/api"
)

func TestMenuHandleKeyNavigation(t *testing.T) {
	m := NewMenu()
	m.SetPresets([]api.PresetDeck{
		{ID: "a", Name: "A", Description: "desc A", Cards: map[string]int{"farmer": 10}},
		{ID: "b", Name: "B", Description: "desc B", Cards: map[string]int{"knight": 10}},
		{ID: "c", Name: "C", Description: "desc C", Cards: map[string]int{"gardener": 10}},
	}, "")

	if sel := m.list.Sel(); sel != 0 {
		t.Errorf("initial sel = %d, want 0", sel)
	}

	m.HandleKey(nil, "down")
	if sel := m.list.Sel(); sel != 1 {
		t.Errorf("after down sel = %d, want 1", sel)
	}

	m.HandleKey(nil, "up")
	if sel := m.list.Sel(); sel != 0 {
		t.Errorf("after up sel = %d, want 0", sel)
	}

	m.HandleKey(nil, "j")
	if sel := m.list.Sel(); sel != 1 {
		t.Errorf("after j sel = %d, want 1", sel)
	}
	m.HandleKey(nil, "k")
	if sel := m.list.Sel(); sel != 0 {
		t.Errorf("after k sel = %d, want 0", sel)
	}

	m.HandleKey(nil, "up")
	if sel := m.list.Sel(); sel != 0 {
		t.Errorf("clamp up: sel = %d, want 0", sel)
	}
	for i := 0; i < 5; i++ {
		m.HandleKey(nil, "down")
	}
	if sel := m.list.Sel(); sel != 2 {
		t.Errorf("clamp down: sel = %d, want 2", sel)
	}
}

func TestMenuHandleKeyEnterEmitsAction(t *testing.T) {
	m := NewMenu()

	// Not loaded yet - should return nil
	if a := m.HandleKey(nil, "enter"); a != nil {
		t.Errorf("not loaded: got action %+v, want nil", a)
	}

	m.SetPresets([]api.PresetDeck{
		{ID: "a", Name: "A", Description: "desc A", Cards: map[string]int{"farmer": 10}},
		{ID: "b", Name: "B", Description: "desc B", Cards: map[string]int{"knight": 10}},
	}, "")

	// Enter on first item selects it
	a := m.HandleKey(nil, "enter")
	if a == nil || a.Type != MenuActionType || a.Payload["preset_id"] != "a" {
		t.Errorf("enter on first: got %+v", a)
	}

	// Space also works
	m.HandleKey(nil, "down")
	a = m.HandleKey(nil, " ")
	if a == nil || a.Type != MenuActionType || a.Payload["preset_id"] != "b" {
		t.Errorf("space on second: got %+v", a)
	}
}

func TestMenuExpandCollapse(t *testing.T) {
	m := NewMenu()
	m.SetPresets([]api.PresetDeck{
		{ID: "a", Name: "A", Description: "desc A", Cards: map[string]int{"farmer": 10}},
	}, "")

	if m.list.visibleRows() != 1 {
		t.Fatalf("initial visible rows = %d, want 1", m.list.visibleRows())
	}

	// Right expands
	m.HandleKey(nil, "right")
	if m.list.visibleRows() != 2 {
		t.Errorf("after right visible rows = %d, want 2", m.list.visibleRows())
	}

	// From content row, Enter still selects the focused item's action
	a := m.HandleKey(nil, "enter")
	if a == nil || a.Payload["preset_id"] != "a" {
		t.Errorf("enter after expand: got %+v", a)
	}

	// Left collapses
	m.HandleKey(nil, "left")
	if m.list.visibleRows() != 1 {
		t.Errorf("after left visible rows = %d, want 1", m.list.visibleRows())
	}
}

func TestMenuViewExpandShowsContent(t *testing.T) {
	m := NewMenu()
	m.SetPresets([]api.PresetDeck{
		{ID: "a", Name: "A", Cards: map[string]int{"farmer": 2, "knight": 1}},
	}, "")

	// Collapsed: header only, no content line. Selection marker varies by focus.
	base := m.View(nil, 80, 24)
	if !strings.Contains(base, "A · 3 cards") {
		t.Errorf("collapsed view: %s", base)
	}

	// Expand, then the content (card breakdown) renders under the header.
	m.HandleKey(nil, "right")
	exp := strings.ToLower(m.View(nil, 80, 24))
	if !strings.Contains(exp, "a · 3 cards") {
		t.Errorf("expanded view should still show header: %s", exp)
	}
	if !strings.Contains(exp, "farmer") || !strings.Contains(exp, "knight") {
		t.Errorf("expanded view should show card content: %s", exp)
	}

	// Left collapses back to header-only.
	m.HandleKey(nil, "left")
	after := m.View(nil, 80, 24)
	if after != base {
		t.Errorf("collapse should restore collapsed view:\n--- after ---\n%s\n--- base ---\n%s", after, base)
	}
}

func TestMenuEscCollapsesOpenPreset(t *testing.T) {
	m := NewMenu()
	m.SetPresets([]api.PresetDeck{
		{ID: "a", Name: "A", Description: "desc A", Cards: map[string]int{"farmer": 10}},
	}, "")

	m.HandleKey(nil, "right")
	if m.list.visibleRows() != 2 {
		t.Fatalf("after right visible rows = %d, want 2", m.list.visibleRows())
	}

	// esc collapses (menu presets have no BackKey).
	if a := m.HandleKey(nil, "esc"); a != nil {
		t.Errorf("esc should collapse, got action %+v", a)
	}
	if m.list.visibleRows() != 1 {
		t.Errorf("after esc visible rows = %d, want 1", m.list.visibleRows())
	}

	// esc at root stays a no-op for the menu.
	if a := m.HandleKey(nil, "esc"); a != nil {
		t.Errorf("esc at menu root: got action %+v, want nil", a)
	}
}

func TestMenuViewNotLoaded(t *testing.T) {
	m := NewMenu()
	view := m.View(nil, 80, 24)
	if view == "" {
		t.Error("view should not be empty")
	}
	if !strings.Contains(view, "loading") {
		t.Errorf("view should show loading: %s", view)
	}
}

func TestMenuViewWithPresets(t *testing.T) {
	m := NewMenu()
	m.SetPresets([]api.PresetDeck{
		{ID: "starter_balanced", Name: "Balanced Starter", Description: "A mix of offense and economy", Cards: map[string]int{"farmer": 10, "knight": 8}},
		{ID: "starter_aggro", Name: "Aggro Rush", Description: "Fast damage, low durability", Cards: map[string]int{"knight": 12, "veteran": 4}},
	}, "")

	view := m.View(nil, 80, 24)
	if !strings.Contains(view, "Balanced Starter") || !strings.Contains(view, "Aggro") {
		t.Errorf("view should show preset names: %s", view)
	}
	if !strings.Contains(view, "▶") {
		t.Errorf("view should show selection indicator: %s", view)
	}
}

func TestMenuViewWithError(t *testing.T) {
	m := NewMenu()
	m.SetPresets(nil, "connection refused")
	view := m.View(nil, 80, 24)
	if !strings.Contains(view, "connection refused") {
		t.Errorf("view should show error: %s", view)
	}
}

func TestSortedKeysStable(t *testing.T) {
	keys := sortedKeys(map[string]int{
		"knight":   10,
		"farmer":   5,
		"gardener": 3,
	})
	expected := []string{"farmer", "gardener", "knight"}
	if len(keys) != len(expected) {
		t.Errorf("keys len = %d, want %d", len(keys), len(expected))
	}
	for i, k := range keys {
		if k != expected[i] {
			t.Errorf("keys[%d] = %q, want %q", i, k, expected[i])
		}
	}
}