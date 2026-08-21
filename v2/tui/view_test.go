package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestView_RendersPlayableState(t *testing.T) {
	g := &GameState{
		Phase: "planning",
		Turn:  3,
		Player: [2]Side{
			{Hand: []Card{{Key: "farmer"}, {Key: "knight"}}, Board: []Card{{Key: "farmer"}}, Score: 2},
			{Board: []Card{{Key: "knight"}}, Score: 0},
		},
	}
	m := &Model{started: true, g: g, me: 0, bot: 1}
	v := m.View()

	for _, want := range []string{"CARDGAME", "YOUR TURN", "🌾", "⚔", "▲", "FLOATING", "HAND"} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q", want)
		}
	}
}

func TestView_GameOverBanner(t *testing.T) {
	g := &GameState{Phase: "game_over", Turn: 9, Winner: 1, Player: [2]Side{}}
	m := &Model{started: true, g: g, me: 0, bot: 1}
	v := m.View()

	if !strings.Contains(v, "PLAYER 1 WINS") {
		t.Errorf("game over view missing winner banner:\n%s", v)
	}
}

func TestFloaterFade(t *testing.T) {
	m := &Model{}
	m.lastScore = [2]int{0, 0}
	m.lastScore = m.addFloaters([]Event{{Type: "score_update", Player: 0, Detail: "2"}}, m.lastScore)
	if len(m.floaters) != 1 || m.floaters[0].Text != "+2 ⚡" {
		t.Fatalf("expected +2 ⚡ floater, got %+v", m.floaters)
	}
	m.ageFloaters()
	m.ageFloaters()
	m.ageFloaters()
	m.ageFloaters()
	if len(m.floaters) != 0 {
		t.Errorf("floater should be pruned after 4 ticks, got %+v", m.floaters)
	}
}

// ── Zoom navigation ───────────────────────────────────────────────────────────

// keyMsg builds the tea.KeyMsg that bubbletea would deliver for k.
func keyMsg(k string) tea.KeyMsg {
	switch k {
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
}

// pressKeys drives the model through a run of keypresses (commands are
// dropped, never executed — no HTTP in tests).
func pressKeys(t *testing.T, m *Model, keys ...string) *Model {
	t.Helper()
	var mm tea.Model = m
	for _, k := range keys {
		var msg tea.Msg = keyMsg(k)
		var cmd tea.Cmd
		mm, cmd = mm.Update(msg)
		_ = cmd
	}
	return mm.(*Model)
}

func navGame() *GameState {
	return &GameState{
		Phase: "planning", Turn: 1, CurrentTurn: 0,
		Player: [2]Side{
			{Hand: []Card{{Key: "farmer"}, {Key: "knight"}, {Key: "lord"}}, Board: []Card{{Key: "farmer"}, {Key: "knight"}}, Score: 1},
			{Board: []Card{{Key: "farmer"}, {Key: "lord"}, {Key: "lord"}}, Score: 0},
		},
	}
}

func TestZoom_RegionCycling(t *testing.T) {
	m := &Model{started: true, g: navGame(), me: 0, bot: 1}
	// Zero values are the overview on the hand.
	if m.zoom != zoomOut || m.focus != handFocus {
		t.Fatalf("zero values should be zoomOut/handFocus, got %v/%v", m.zoom, m.focus)
	}
	// up/down move around the three regions, wrapping.
	if m = pressKeys(t, m, "up"); m.focus != detailsFocus {
		t.Fatalf("up from hand → %v, want details", m.focus)
	}
	if m = pressKeys(t, m, "up"); m.focus != boardFocus {
		t.Fatalf("up from details → %v, want boards", m.focus)
	}
	if m = pressKeys(t, m, "up"); m.focus != handFocus {
		t.Fatalf("up from boards should wrap to hand, got %v", m.focus)
	}
	if m = pressKeys(t, m, "down"); m.focus != boardFocus {
		t.Fatalf("down from hand should wrap to boards, got %v", m.focus)
	}
}

func TestZoom_DetailsSplitAndEnter(t *testing.T) {
	m := &Model{started: true, g: navGame(), me: 0, bot: 1}
	// land on the details row, then split it with left/right
	m = pressKeys(t, m, "up")
	if m.focus != detailsFocus {
		t.Fatalf("want details row, got %v", m.focus)
	}
	if m = pressKeys(t, m, "left"); m.focus != logFocus {
		t.Fatalf("left on details → %v, want log", m.focus)
	}
	if m = pressKeys(t, m, "right"); m.focus != infoFocus {
		t.Fatalf("right on details → %v, want info", m.focus)
	}
	// enter zooms in on the current sub-pane; tab back out maps to the region
	if m = pressKeys(t, m, "enter"); m.zoom != zoomIn || m.focus != infoFocus {
		t.Fatalf("enter → %v/%v, want zoomIn/info", m.zoom, m.focus)
	}
	if m = pressKeys(t, m, "tab"); m.zoom != zoomOut || m.focus != detailsFocus {
		t.Fatalf("tab → %v/%v, want zoomOut/details", m.zoom, m.focus)
	}
}

func TestZoom_BoardHover(t *testing.T) {
	m := &Model{started: true, g: navGame(), me: 0, bot: 1, zoom: zoomIn, focus: boardFocus}
	if m = pressKeys(t, m, "right"); m.boardSide != boardSideYou || m.boardCard != 1 {
		t.Fatalf("right → side %v card %d, want you/1", m.boardSide, m.boardCard)
	}
	if m = pressKeys(t, m, "right"); m.boardCard != 0 {
		t.Fatalf("right should wrap, card = %d", m.boardCard)
	}
	if m = pressKeys(t, m, "down"); m.boardSide != boardSideEnemy {
		t.Fatalf("down → side %v, want enemy", m.boardSide)
	}
	if m = pressKeys(t, m, "up"); m.boardSide != boardSideYou {
		t.Fatalf("up → side %v, want you", m.boardSide)
	}
}

func TestPlay_HandOrderSync(t *testing.T) {
	g := &GameState{Phase: "planning", Turn: 1, CurrentTurn: 0,
		Player: [2]Side{{Hand: []Card{{ID: "c1", Key: "farmer"}, {ID: "c2", Key: "knight"}, {ID: "c3", Key: "lord"}}}}}
	m := &Model{g: g, me: 0, bot: 1}

	// Unshifted: the payload is a plain index list (no hand_order key).
	p := playHandPayload([]int{1}, nil)
	if _, ok := p["hand_order"]; ok {
		t.Fatal("hand_order must be omitted for an unshifted hand")
	}

	// Shift the selected card: the flag is set and the order carries the shift.
	m.caret = 1
	m.toggleSel(1)
	m.moveCard(-1) // knight moves from slot 1 to slot 0
	if !m.reordered {
		t.Fatal("moveCard should flag the hand as reordered")
	}
	order := m.handOrder()
	if len(order) != 3 || order[0] != "c2" || order[1] != "c1" {
		t.Fatalf("handOrder after shift = %v, want [c2 c1 ...]", order)
	}
	p = playHandPayload(m.sel, order)
	ho, ok := p["hand_order"].([]string)
	if !ok || len(ho) != 3 || ho[0] != "c2" {
		t.Fatalf("payload hand_order = %v, want the shifted order", p["hand_order"])
	}

	// A state refresh clears the flag: the hand is the server's order again.
	m.applyResp(&ReplayResp{State: g, Events: nil})
	if m.reordered {
		t.Fatal("applyResp should clear the reordered flag")
	}
}

// TestView_FitsTerminalWidth is the layout regression net: every view state
// (zoom × focused panel) must render within the terminal width at the common
// terminal sizes — no clipped boxes, no off-screen overflow. It includes a
// 5-card hand so chip wrapping is exercised.
func TestView_FitsTerminalWidth(t *testing.T) {
	g := func() *GameState {
		return &GameState{
			Phase: "planning", Turn: 3, CurrentTurn: 0,
			Player: [2]Side{
				{Hand: []Card{{Key: "farmer"}, {Key: "knight"}, {Key: "lord"}, {Key: "gardener"}, {Key: "veteran"}},
					Board: []Card{{Key: "farmer"}, {Key: "knight"}}, Score: 12},
				{Hand: []Card{{Key: "farmer"}}, Board: []Card{{Key: "farmer"}, {Key: "lord"}}, Score: 8},
			},
		}
	}
	for _, w := range []int{80, 100, 120, 140} {
		m := &Model{started: true, g: g(), me: 0, bot: 1, width: w}
		m.events = []Event{{Type: "card_played", Player: 0, Detail: "knight"}, {Type: "score_update", Player: 0, Detail: "12"}}
		m.floaters = []Floater{{Text: "+2 ⚡", Age: 0}, {Text: "📥 farmer", Age: 1}}
		for _, zm := range []zoomMode{zoomOut, zoomIn} {
			for _, f := range []panel{boardFocus, logFocus, infoFocus, handFocus} {
				mm := *m
				mm.zoom, mm.focus = zm, f
				mm.sel = []int{1}
				mm.lastSel = 1
				v := mm.View()
				for _, line := range strings.Split(v, "\n") {
					if lw := ansi.StringWidth(line); lw > w {
						t.Errorf("width %d %v/%v: line %d cells > %d:\n%s", w, zm, f, lw, w, line)
					}
				}
			}
		}
	}
}

func TestInfo_PinsToSelection(t *testing.T) {
	// Keys absent from card_data.json on purpose: the test must hold whether
	// or not loadCards() has run, since names fall back to the raw key.
	g := &GameState{Phase: "planning", Turn: 1, CurrentTurn: 0,
		Player: [2]Side{{Hand: []Card{{Key: "goblin"}, {Key: "dragon"}}}, {}}}
	m := &Model{started: true, g: g, me: 0, bot: 1, zoom: zoomIn, focus: handFocus}
	m.caret = 1
	m.toggleSel(1)              // select the dragon
	m = pressKeys(t, m, "left") // single selection → the card moves left, caret stays
	v := m.infoView(20, 6)
	if !strings.Contains(v, "dragon") {
		t.Errorf("info should stay on the selected card (dragon), got:\n%s", v)
	}
	if strings.Contains(v, "goblin") {
		t.Errorf("info followed the caret to goblin instead of staying on the selection:\n%s", v)
	}
	if !strings.Contains(v, "selected") {
		t.Errorf("pinned info should carry the 'selected' tag:\n%s", v)
	}
	// Clearing the selection releases the pin back to caret hover.
	m.caret = 0
	m = pressKeys(t, m, " ")
	if len(m.sel) != 0 {
		t.Fatalf("space on the selected card should clear it, sel = %v", m.sel)
	}
	v = m.infoView(20, 6)
	if !strings.Contains(v, "cursor") {
		t.Errorf("unpinned info should carry the 'cursor' tag:\n%s", v)
	}
}

func TestZoom_InfoJump(t *testing.T) {
	m := &Model{started: true, g: navGame(), me: 0, bot: 1}
	if m = pressKeys(t, m, "i"); m.zoom != zoomIn || m.focus != infoFocus {
		t.Fatalf("i → %v/%v, want zoomIn/info", m.zoom, m.focus)
	}
}

func TestApplyResp_ClampsBoardHover(t *testing.T) {
	m := &Model{g: &GameState{Player: [2]Side{{Board: []Card{{Key: "a"}, {Key: "b"}, {Key: "c"}}}}}, me: 0, bot: 1}
	m.boardSide = boardSideYou
	m.boardCard = 2
	m.applyResp(&ReplayResp{State: &GameState{Player: [2]Side{{Board: []Card{{Key: "a"}}}, {}}}})
	if m.boardCard != 0 {
		t.Fatalf("boardCard should clamp to 0 after board shrank, got %d", m.boardCard)
	}
}

func TestView_ZoomedPanels(t *testing.T) {
	m := &Model{started: true, g: navGame(), me: 0, bot: 1, width: 100}
	m.events = []Event{{Type: "card_played", Player: 0, CardID: "farmer_1", Detail: "farmer"}}

	// zoomed boards: both boards + strips + hover description
	m2 := *m
	m2.zoom, m2.focus = zoomIn, boardFocus
	v := m2.View()
	for _, want := range []string{"BOARDS", "▣ hand", "▣", "YOU", "ENEMY"} {
		if !strings.Contains(v, want) {
			t.Errorf("zoomed board view missing %q:\n%s", want, v)
		}
	}

	// zoomed details: log + info across the row, boards/hand as strips
	m2 = *m
	m2.zoom, m2.focus = zoomIn, infoFocus
	v = m2.View()
	for _, want := range []string{"LOG", "▣ boards", "▣ hand"} {
		if !strings.Contains(v, want) {
			t.Errorf("zoomed details view missing %q:\n%s", want, v)
		}
	}

	// zoomed hand: hand + live info, boards/details as strips
	m2 = *m
	m2.zoom, m2.focus = zoomIn, handFocus
	v = m2.View()
	for _, want := range []string{"HAND", "▣ boards", "▣"} {
		if !strings.Contains(v, want) {
			t.Errorf("zoomed hand view missing %q:\n%s", want, v)
		}
	}

	// default overview keeps the classic chrome
	v = m.View()
	for _, want := range []string{"LOG", "FLOATING", "HAND", "▲"} {
		if !strings.Contains(v, want) {
			t.Errorf("overview view missing %q:\n%s", want, v)
		}
	}
}
