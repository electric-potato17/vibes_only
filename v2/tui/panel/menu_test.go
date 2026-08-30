package panel

import (
	"strings"
	"testing"

	"github.com/phil/cardgame/v2/tui/api"
)

func TestMenuNavigation(t *testing.T) {
	m := NewMenu()
	m.SetDecks([]api.RunDeck{
		{ID: "a", Name: "Run A", Enemy: "ai"},
		{ID: "b", Name: "Run B", Enemy: "static"},
		{ID: "c", Name: "Run C", Enemy: "ai"},
	}, "")

	// Root list: New Deck + 3 runs.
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

	// Clamp at top.
	m.HandleKey(nil, "up")
	if sel := m.list.Sel(); sel != 0 {
		t.Errorf("clamp up: sel = %d, want 0", sel)
	}
	// Clamp at bottom (New Deck + 3 runs = 4 items).
	for i := 0; i < 10; i++ {
		m.HandleKey(nil, "down")
	}
	if sel := m.list.Sel(); sel != 3 {
		t.Errorf("clamp down: sel = %d, want 3", sel)
	}
}

func TestMenuEnterNewDeckOpensEnemyPicker(t *testing.T) {
	m := NewMenu()

	// Not loaded yet — nil.
	if a := m.HandleKey(nil, "enter"); a != nil {
		t.Errorf("not loaded: got action %+v, want nil", a)
	}

	m.SetDecks([]api.RunDeck{{ID: "a", Name: "Run A", Enemy: "ai"}}, "")

	// Enter on New Deck (sel 0) → pick-enemy action, no deck yet.
	a := m.HandleKey(nil, "enter")
	if a == nil || a.Type != MenuEnemyPickAction {
		t.Fatalf("enter on new deck: got %+v", a)
	}

	// App calls ShowEnemyPicker; the list now shows the two kinds.
	m.ShowEnemyPicker()
	if m.list.visibleRows() != 2 {
		t.Errorf("enemy picker rows = %d, want 2", m.list.visibleRows())
	}

	// Enter on AI → new-deck action with enemy ai.
	a = m.HandleKey(nil, "enter")
	if a == nil || a.Type != MenuNewDeckAction || a.Payload["enemy"] != "ai" {
		t.Fatalf("enter on AI: got %+v", a)
	}

	// Static is the second kind.
	m.ShowEnemyPicker()
	m.HandleKey(nil, "down")
	a = m.HandleKey(nil, "enter")
	if a == nil || a.Type != MenuNewDeckAction || a.Payload["enemy"] != "static" {
		t.Fatalf("enter on static: got %+v", a)
	}
}

func TestMenuEscPickerReturnsToRoot(t *testing.T) {
	m := NewMenu()
	m.SetDecks([]api.RunDeck{{ID: "a", Name: "Run A", Enemy: "ai"}}, "")

	m.ShowEnemyPicker()
	if m.mode != menuEnemy || m.list.visibleRows() != 2 {
		t.Fatalf("expected picker, mode=%d rows=%d", m.mode, m.list.visibleRows())
	}

	// esc → back to root run list.
	if a := m.HandleKey(nil, "esc"); a != nil {
		t.Errorf("esc: got action %+v, want nil", a)
	}
	if m.mode != menuRoot {
		t.Errorf("mode = %d, want root", m.mode)
	}
	if m.list.visibleRows() != 2 { // New Deck + 1 run
		t.Errorf("root rows = %d, want 2", m.list.visibleRows())
	}

	// Enter on the run now resumes it (down to the run, then enter).
	m.HandleKey(nil, "down")
	a := m.HandleKey(nil, "enter")
	if a == nil || a.Type != MenuResumeAction {
		t.Fatalf("esc should have restored runs; got %+v", a)
	}
}

func TestMenuResumeEmitsAction(t *testing.T) {
	m := NewMenu()
	m.SetDecks([]api.RunDeck{
		{ID: "a", Name: "Run A", Enemy: "ai", MatchesPlayed: 3},
		{ID: "b", Name: "Run B", Enemy: "static", MatchesPlayed: 1},
	}, "")

	// down → Run A; enter → resume action carrying deck_id + enemy.
	m.HandleKey(nil, "down")
	a := m.HandleKey(nil, "enter")
	if a == nil || a.Type != MenuResumeAction {
		t.Fatalf("enter on run: got %+v", a)
	}
	if a.Payload["deck_id"] != "a" || a.Payload["enemy"] != "ai" {
		t.Errorf("resume payload = %+v, want deck_id=a enemy=ai", a.Payload)
	}

	// Space on the second run works too.
	m.HandleKey(nil, "down")
	a = m.HandleKey(nil, " ")
	if a == nil || a.Type != MenuResumeAction || a.Payload["deck_id"] != "b" {
		t.Fatalf("space on run b: got %+v", a)
	}
	if a.Payload["enemy"] != "static" {
		t.Errorf("run b enemy = %v, want static", a.Payload["enemy"])
	}
}

func TestMenuViewNotLoadedAndError(t *testing.T) {
	m := NewMenu()
	if v := m.View(nil, 80, 24); !strings.Contains(v, "loading") {
		t.Errorf("not loaded view: %s", v)
	}
	m.SetDecks(nil, "connection refused")
	if v := m.View(nil, 80, 24); !strings.Contains(v, "connection refused") {
		t.Errorf("error view: %s", v)
	}
}

func TestMenuViewRootAndPicker(t *testing.T) {
	m := NewMenu()
	m.SetDecks([]api.RunDeck{
		{ID: "a", Name: "Balanced Run", Enemy: "ai", Coins: 5, Cards: 28, MatchesPlayed: 2},
		{ID: "b", Name: "Quiet Run", Enemy: "static", MatchesPlayed: 0},
	}, "")

	root := m.View(nil, 80, 24)
	for _, want := range []string{"New Deck", "Balanced Run", "AI", "Quiet Run", "STATIC"} {
		if !strings.Contains(root, want) {
			t.Errorf("root view missing %q:\n%s", want, root)
		}
	}
	if !strings.Contains(root, "▶") {
		t.Errorf("root view should show selection indicator:\n%s", root)
	}
	if !strings.Contains(root, "2 games") {
		t.Errorf("root view should show match count:\n%s", root)
	}

	m.ShowEnemyPicker()
	pick := m.View(nil, 80, 24)
	for _, want := range []string{"VS WHO", "AI Bot", "Static Dummy", "esc back"} {
		if !strings.Contains(pick, want) {
			t.Errorf("picker view missing %q:\n%s", want, pick)
		}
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
