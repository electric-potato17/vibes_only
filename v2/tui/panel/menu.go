// Package panel holds the behavioral core of the v2 TUI.
package panel

import (
	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/ui"
)

// Menu action types emitted by the main menu. The app switches on these.
const (
	// MenuEnemyPickAction: "New Deck" was chosen — show the opponent picker.
	// No payload.
	MenuEnemyPickAction = "menu_pick_enemy"
	// MenuNewDeckAction: create a fresh run. Payload: {enemy}.
	MenuNewDeckAction = "menu_new_deck"
	// MenuResumeAction: continue a started run. Payload: {deck_id, enemy}.
	MenuResumeAction = "menu_resume"
)

// Enemy kinds selectable in the picker (server-side enum on the deck).
const (
	EnemyAI     = "ai"
	EnemyStatic = "static"
)

// enemyLabel maps an enemy kind to its display tag.
func enemyLabel(kind string) string {
	if kind == EnemyStatic {
		return "🗿 STATIC"
	}
	return "🤖 AI"
}

// newDeckItem is the "New Deck" entry at the top of the run list. Selecting it
// moves to the enemy picker rather than starting a game directly.
type newDeckItem struct{}

func (newDeckItem) Header() string  { return "🆕 New Deck" }
func (newDeckItem) Content() string { return "" }
func (newDeckItem) OnSelect() *api.Action {
	return &api.Action{Type: MenuEnemyPickAction, Payload: map[string]any{}}
}

// runItem wraps a started roguelite run (deck) shown in the root list.
type runItem struct {
	api.RunDeck
}

func (r runItem) Header() string {
	return r.Name + " · " + enemyLabel(r.Enemy) + " · " + itoa(r.MatchesPlayed) + " games"
}

func (r runItem) Content() string {
	return "🪙 " + itoa(r.Coins) + " coins · " + itoa(r.Cards) + " cards"
}

func (r runItem) OnSelect() *api.Action {
	return &api.Action{
		Type: MenuResumeAction,
		Payload: map[string]any{
			"deck_id": r.ID,
			"enemy":   r.Enemy,
		},
	}
}

// enemyItem is one opponent kind in the picker.
type enemyItem struct {
	kind  string
	label string
	blurb string
}

func (e enemyItem) Header() string  { return e.label }
func (e enemyItem) Content() string { return "" }
func (e enemyItem) OnSelect() *api.Action {
	return &api.Action{Type: MenuNewDeckAction, Payload: map[string]any{"enemy": e.kind}}
}

type menuMode int

const (
	menuRoot  menuMode = iota // new deck + started runs
	menuEnemy                 // opponent-kind picker
)

// Menu is the startup Screen: a run list with a New Deck entry that opens the
// enemy picker. Runs (decks) are loaded from the server; the picker itself is
// purely local state.
type Menu struct {
	list      *List
	mode      menuMode
	rootItems []ListItem // cached so esc in the picker restores the list
	loaded    bool
	err       string
}

// compile-time check: Menu is a first-class Screen, not a keyboard leaf.
var _ Screen = (*Menu)(nil)

// NewMenu creates the menu screen.
func NewMenu() *Menu {
	return &Menu{list: NewList(nil)}
}

// SetDecks loads the started runs (and the New Deck entry) from the server.
func (m *Menu) SetDecks(runs []api.RunDeck, err string) {
	items := make([]ListItem, 0, len(runs)+1)
	items = append(items, newDeckItem{})
	for i := range runs {
		items = append(items, runItem{runs[i]})
	}
	m.rootItems = items
	m.list.SetItems(items)
	m.mode = menuRoot
	m.loaded = true
	m.err = err
}

// ShowEnemyPicker swaps the list to the opponent-kind picker.
func (m *Menu) ShowEnemyPicker() {
	m.list.SetItems([]ListItem{
		enemyItem{kind: EnemyAI, label: "🤖 AI Bot — fights back"},
		enemyItem{kind: EnemyStatic, label: "🗿 Static Dummy — just passes"},
	})
	m.mode = menuEnemy
}

// HandleKey delegates to the List; esc in the picker returns to the run list.
func (m *Menu) HandleKey(g *api.GameState, k string) *api.Action {
	if !m.loaded {
		return nil
	}
	if k == "esc" && m.mode == menuEnemy {
		m.list.SetItems(m.rootItems)
		m.mode = menuRoot
		return nil
	}
	return m.list.HandleKey(k)
}

func (m *Menu) View(g *api.GameState, w, h int) string {
	if !m.loaded {
		return center("loading decks…", w)
	}
	if m.err != "" {
		return center("error: "+m.err+"\n\nis the server running? (cd v2 && ./run.sh)", w)
	}
	if h <= 0 {
		h = 24
	}

	var title string
	switch m.mode {
	case menuEnemy:
		title = "VS WHO?  (esc back)"
	default:
		title = "NEW BATTLE OR CONTINUE A RUN"
	}

	body := ui.Title.Render(title) + "\n\n" + m.list.View(w, ui.FocusHead, ui.Dim)

	// Scroll to keep cursor in view
	lines := splitLines(body)
	if len(lines) > h {
		off := max(0, min(m.list.Sel(), len(lines)-h))
		lines = lines[off : off+h]
		body = join(lines, "\n")
	}

	return body
}
