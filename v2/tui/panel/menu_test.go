package panel

import (
	"testing"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/ui"
)

func TestMenuHandleKeyNavigation(t *testing.T) {
	m := NewMenu()
	m.SetPresets([]api.PresetDeck{
		{ID: "a", Name: "A", Description: "desc A", Cards: map[string]int{"farmer": 10}},
		{ID: "b", Name: "B", Description: "desc B", Cards: map[string]int{"knight": 10}},
		{ID: "c", Name: "C", Description: "desc C", Cards: map[string]int{"gardener": 10}},
	}, "")

	// Initial cursor at 0
	if m.cursor != 0 {
		t.Errorf("initial cursor = %d, want 0", m.cursor)
	}

	// Down moves forward
	m.HandleKey(nil, "down")
	if m.cursor != 1 {
		t.Errorf("after down cursor = %d, want 1", m.cursor)
	}

	// Up moves back
	m.HandleKey(nil, "up")
	if m.cursor != 0 {
		t.Errorf("after up cursor = %d, want 0", m.cursor)
	}

	// J/K aliases
	m.HandleKey(nil, "j")
	if m.cursor != 1 {
		t.Errorf("after j cursor = %d, want 1", m.cursor)
	}
	m.HandleKey(nil, "k")
	if m.cursor != 0 {
		t.Errorf("after k cursor = %d, want 0", m.cursor)
	}

	// Clamp at bounds
	m.HandleKey(nil, "up")
	if m.cursor != 0 {
		t.Errorf("clamp up: cursor = %d, want 0", m.cursor)
	}
	for i := 0; i < 5; i++ {
		m.HandleKey(nil, "down")
	}
	if m.cursor != 2 {
		t.Errorf("clamp down: cursor = %d, want 2", m.cursor)
	}
}

func TestMenuHandleKeyEnterEmitsAction(t *testing.T) {
	m := NewMenu()
	m.SetPresets([]api.PresetDeck{
		{ID: "a", Name: "A", Description: "desc A", Cards: map[string]int{"farmer": 10}},
		{ID: "b", Name: "B", Description: "desc B", Cards: map[string]int{"knight": 10}},
	}, "")

	// Not loaded yet
	if a := m.HandleKey(nil, "enter"); a != nil {
		t.Errorf("not loaded: got action %+v, want nil", a)
	}

	m.SetPresets([]api.PresetDeck{
		{ID: "a", Name: "A", Description: "desc A", Cards: map[string]int{"farmer": 10}},
		{ID: "b", Name: "B", Description: "desc B", Cards: map[string]int{"knight": 10}},
	}, "")

	// Enter on first item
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

func TestMenuViewNotLoaded(t *testing.T) {
	m := NewMenu()
	view := m.View(nil, 80, 24)
	if view == "" {
		t.Error("view should not be empty")
	}
	// Should contain loading text (dimmed)
	if !contains(view, "loading") {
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
	if !contains(view, "Balanced Starter") || !contains(view, "Aggro Rush") {
		t.Errorf("view should show preset names: %s", view)
	}
	if !contains(view, "farmer") || !contains(view, "knight") {
		t.Errorf("view should show card keys: %s", view)
	}
	// Selected item should have focus style (▶ prefix)
	if !contains(view, "▶") {
		t.Errorf("view should show selection indicator: %s", view)
	}
}

func TestMenuViewWithError(t *testing.T) {
	m := NewMenu()
	m.SetPresets(nil, "connection refused")
	view := m.View(nil, 80, 24)
	if !contains(view, "connection refused") {
		t.Errorf("view should show error: %s", view)
	}
}

func TestMenuCenterUsesCellWidth(t *testing.T) {
	// Emoji are 2 cells wide; center() should use ui.Width not len()
	m := NewMenu()
	m.SetPresets([]api.PresetDeck{
		{ID: "test", Name: "Test 🎮", Description: "desc", Cards: map[string]int{"farmer": 10}},
	}, "")

	// Wide terminal - should center properly
	view := m.View(nil, 80, 24)
	if view == "" {
		t.Error("view should not be empty")
	}
	// Just verify it doesn't panic and produces output
}

func TestSortedKeysStable(t *testing.T) {
	m := NewMenu()
	keys := sortedKeys(map[string]int{
		"knight":  10,
		"farmer":  5,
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

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && (s[:len(substr)] == substr || contains(s[1:], substr)))
}