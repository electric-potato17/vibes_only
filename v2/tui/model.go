package main

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Model holds all TUI state. The Elm architecture: Update handles messages,
// View renders. The API server is the single source of truth for game state —
// every action response carries the fresh state + events back.
type Model struct {
	c *Client
	g *GameState

	width int // last known terminal width (drives layout); 0 → 80 fallback

	gameID   string
	me       int  // human is always player 0
	bot      int  // bot is always player 1
	spectate bool // true when attaching to an existing game: auto-play both sides

	events    []Event // full event log this session
	floaters  []Floater
	lastScore [2]int // last seen score per player, for scoring delta floaters

	sel       []int // selected hand indices (sorted, deduped); 1-5 playable
	caret     int   // card index the ▲ cursor sits under (navigation + single-select anchor)
	lastSel   int   // most recently selected index; -1 = none (the info box pins to this)
	reordered bool  // local h/l/x reordering diverges from the server's hand order
	botBusy   bool
	ticks     int // advances floater aging at half the game tick (see ageFloaters)
	errMsg    string

	// focus selects which panel owns the keyboard in zoomIn mode.
	// In zoomOut mode, focus is the "hovered" panel for global arrow nav.
	focus      panel
	zoom       zoomMode  // zoomOut = navigating between panels, zoomIn = interacting within
	boardSide  boardSide // which board (you/enemy) when boardFocus is zoomed in
	boardCard  int       // hovered card index when boardFocus is zoomed in
	infoScroll int       // description scroll offset inside the info box
	logScroll  int       // log scrollback offset (0 = newest lines pinned to bottom)

	startErr error
	started  bool
}

// panel is a focusable region. In zoomOut mode, arrows move _between_ panels.
// In zoomIn mode, keys interact _within_ the zoomed panel.
type panel int

const (
	handFocus    panel = iota // hand cards + caret
	logFocus                  // event log scrollback
	infoFocus                 // card-description preview box
	boardFocus                // top board panels (YOU/ENEMY)
	detailsFocus              // middle row (LOG/FLOAT/INFO collective)
)

// zoomMode controls how keys are dispatched.
// - zoomOut: arrows move panel focus globally
// - zoomIn:  keys interact within the focused panel
type zoomMode int

const (
	zoomOut zoomMode = iota
	zoomIn
)

// boardSide selects which board is active when boardFocus is zoomed in.
// The zero value is boardSideYou, the human's board — a sensible default.
type boardSide int

const (
	boardSideYou   boardSide = 0
	boardSideEnemy boardSide = 1
)

// Floater is THE one animation: a line of text that floats up 3 rows and fades.
type Floater struct {
	Text string
	Age  int // 0..floaterMaxAge
}

const (
	tickInterval  = 100 * time.Millisecond
	floaterMaxAge = 4 // age steps (0..3); rise cadence halved in ageFloaters → 50% slower + a row taller
	maxFloaters   = 6
	maxLogLines   = 10
	winThreshold  = 20
	maxHandPlay   = 5 // server caps play_hand at 5 cards
)

// regions is the zoomOut navigation order, top to bottom. In zoomOut mode
// up/down move panel focus around this ring; enter/tab zoom into the focused
// region. (logFocus/infoFocus are sub-panes of the details row — they only
// exist in zoomIn mode, and count as the details row for navigation.)
var regions = []panel{boardFocus, detailsFocus, handFocus}

// regionOf maps any focus value to the screen region it lives in.
func regionOf(p panel) panel {
	if p == logFocus || p == infoFocus {
		return detailsFocus
	}
	return p
}

// neighborRegion returns the region above/below the current one, wrapping.
func (m *Model) neighborRegion(down bool) panel {
	idx := 0
	for i, r := range regions {
		if r == regionOf(m.focus) {
			idx = i
			break
		}
	}
	n := len(regions)
	if down {
		return regions[(idx+1)%n]
	}
	return regions[(idx-1+n)%n]
}

// ── Messages ───────────────────────────────────────────────────────────────────

type setupDone struct {
	gid  string
	resp *ReplayResp
	err  error
}

type actionDone struct {
	resp    *ReplayResp
	err     error
	fromBot bool
}

type tickMsg time.Time

func (m *Model) Init() tea.Cmd {
	// If a game was passed in (-game), attach to it in spectate mode (auto-play
	// both sides so you can watch a game unfold). Otherwise quickstart a fresh
	// game: human (P0) vs the built-in bot (P1).
	return func() tea.Msg {
		if m.gameID != "" {
			resp, err := m.c.State(m.gameID)
			return setupDone{gid: m.gameID, resp: resp, err: err}
		}
		gid, err := m.c.Quickstart()
		if err != nil {
			return setupDone{err: err}
		}
		resp, err := m.c.State(gid)
		return setupDone{gid: gid, resp: resp, err: err}
	}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width

	case setupDone:
		if msg.err != nil {
			m.startErr = msg.err
			return m, tea.Quit
		}
		m.started = true
		m.gameID = msg.gid
		m.applyResp(msg.resp)
		cmds = append(cmds, tea.Tick(tickInterval, func(t time.Time) tea.Msg { return tickMsg(t) }))

	case tickMsg:
		m.ticks++
		m.ageFloaters()
		cmds = append(cmds, tea.Tick(tickInterval, func(t time.Time) tea.Msg { return tickMsg(t) }))
		// Spectate: auto-play whichever side's turn it is (watch AI v AI).
		// 1v1: only auto-play the bot's side; the human acts via keypresses.
		if m.spectate {
			if !m.botBusy && m.g != nil && m.g.Phase != "game_over" {
				cmds = append(cmds, m.autoMove(m.g.CurrentTurn))
			}
		} else if m.isTurn(m.bot) && !m.botBusy {
			cmds = append(cmds, m.autoMove(m.bot))
		}

	case actionDone:
		m.botBusy = false
		if msg.err != nil {
			if msg.fromBot && isSuppressedBotErr(msg.err) {
				break // benign race (409 not-your-turn / game over); retry next tick
			}
			m.errMsg = msg.err.Error()
			break
		}
		m.applyResp(msg.resp)

	case tea.KeyMsg:
		k := msg.String()
		// Global: quit always wins.
		if k == "ctrl+c" || k == "q" {
			return m, tea.Quit
		}
		// `i` shows card details from anywhere: zoom into the details row on
		// the info pane.
		if k == "i" && m.focus != infoFocus && len(m.hand()) > 0 {
			m.zoom = zoomIn
			m.focus = infoFocus
			m.infoScroll = 0
			return m, nil
		}

		switch m.zoom {
		case zoomOut:
			// Arrows move panel focus around the three screen regions (boards /
			// details / hand); left/right splits the details row into its LOG /
			// INFO sub-panes. No in-panel interaction until you zoom in.
			switch k {
			case "up", "down":
				m.focus = m.neighborRegion(k == "down")
			case "left", "right":
				if regionOf(m.focus) == detailsFocus {
					if k == "left" {
						m.focus = logFocus
					} else {
						m.focus = infoFocus
					}
				}
			case "enter", "tab":
				m.zoom = zoomIn
				if m.focus == detailsFocus {
					m.focus = logFocus // default sub-pane of the details row
				}
				if m.focus == infoFocus {
					m.infoScroll = 0
				} else if m.focus == logFocus {
					m.logScroll = 0
				}
			}
		case zoomIn:
			// tab/esc zoom back out; sub-panes map to their region.
			if k == "tab" || k == "esc" || k == "backspace" {
				m.zoom = zoomOut
				m.focus = regionOf(m.focus)
				m.sel = m.sel[:0]
				m.lastSel = -1
				m.caret = 0
				return m, nil
			}
			switch m.focus {
			case handFocus:
				// Arrows + h/l navigate the hand caret.
				if k == "left" || k == "right" || k == "h" || k == "l" {
					if len(m.hand()) == 0 {
						return m, nil
					}
					dir := -1
					if k == "right" || k == "l" {
						dir = +1
					}
					if len(m.sel) == 1 {
						m.moveCard(dir) // h/l shifts the selected card, caret stays put
					} else {
						m.moveSel(dir) // plain caret navigation
					}
					return m, nil
				}
				switch k {
				case " ":
					m.toggleSel(m.caret)
				case "enter":
					if m.isTurn(m.me) && m.validSel() && m.g.Phase != "game_over" {
						idx := make([]int, len(m.sel))
						copy(idx, m.sel)
						var order []string
						if m.reordered {
							order = m.handOrder() // snapshot in the UI goroutine
						}
						cmds = append(cmds, m.playMultiCmd(idx, order))
					}
				case "e":
					if m.isTurn(m.me) && len(m.sel) <= 1 && m.g.Phase != "game_over" {
						cmds = append(cmds, m.endTurnCmd())
					}
				case "x":
					if len(m.sel) == 2 {
						m.swapCards()
					}
				default:
					if len(k) == 1 && k >= "1" && k <= "9" {
						n := int(k[0] - '0')
						if n-1 < len(m.hand()) {
							m.toggleSel(n - 1)
							m.caret = n - 1
						}
					}
				}
			case boardFocus:
				// left/right hovers cards on the active board; up/down switches
				// between the YOU and ENEMY boards.
				switch k {
				case "left", "h":
					m.moveBoardCard(-1)
				case "right", "l":
					m.moveBoardCard(+1)
				case "up", "down":
					m.boardSide = 1 - m.boardSide
				}
			case logFocus, infoFocus:
				// left/right switches sub-pane; up/down scrolls the active one.
				switch k {
				case "left", "h":
					m.focus = logFocus
				case "right", "l":
					m.focus = infoFocus
				case "up", "k":
					if m.focus == logFocus {
						m.scrollLog(-1)
					} else {
						m.scrollInfo(-1)
					}
				case "down", "j":
					if m.focus == logFocus {
						m.scrollLog(1)
					} else {
						m.scrollInfo(1)
					}
				}
			}
		}

	}
	return m, tea.Batch(cmds...)
}

// ── Turn logic ─────────────────────────────────────────────────────────────────
// The engine tracks the active player directly in CurrentTurn (0 or 1). The
// old "(Turn-1)%2" heuristic is no longer needed now the server exposes it.

func (m *Model) isTurn(p int) bool {
	if m.g == nil || m.g.Phase == "game_over" {
		return false
	}
	return m.g.CurrentTurn == p
}

func mod(a, n int) int {
	r := a % n
	if r < 0 {
		return r + n
	}
	return r
}

// sortIntSlice sorts in place (tiny helper to avoid pulling in sort in callers).
func sortIntSlice(s []int) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// isSuppressedBotErr reports errors that are benign races for the auto-player:
// the server rejected the action because it wasn't this client's turn, or the
// game already ended. The tick loop re-evaluates on the next tick.
func isSuppressedBotErr(err error) bool {
	if err == nil {
		return true
	}
	s := err.Error()
	return strings.Contains(s, "not your turn") ||
		strings.Contains(s, "game is over")
}

// ── Actions ────────────────────────────────────────────────────────────────────

// handOrder returns the hand's card IDs in the current (possibly locally
// reordered) display order. The engine's play_hand accepts this as
// hand_order and applies it BEFORE interpreting hand_indices, so local
// h/l/x reorders are honored instead of silently mapping indices onto the
// server's original order (which would play the wrong cards).
func (m *Model) handOrder() []string {
	h := m.hand()
	ids := make([]string, len(h))
	for i, c := range h {
		ids[i] = c.ID
	}
	return ids
}

// playHandPayload builds the play_hand action payload: the selection as
// hand_indices, plus hand_order (full card-ID order) when the local hand was
// reordered — the engine applies hand_order before interpreting the indices,
// so shifted/swapped cards resolve to what the user is looking at.
func playHandPayload(indices []int, order []string) map[string]any {
	payload := map[string]any{"hand_indices": indices}
	if len(order) > 0 {
		payload["hand_order"] = order
	}
	return payload
}

// playMultiCmd sends the current selection. Server caps at 5.
func (m *Model) playMultiCmd(indices []int, order []string) tea.Cmd {
	payload := playHandPayload(indices, order)
	return func() tea.Msg {
		resp, err := m.c.Action(m.gameID, Action{
			Player:  m.me,
			Type:    "play_hand",
			Payload: payload,
		})
		return actionDone{resp: resp, err: err}
	}
}

func (m *Model) endTurnCmd() tea.Cmd {
	return func() tea.Msg {
		resp, err := m.c.Action(m.gameID, Action{Player: m.me, Type: "end_turn"})
		return actionDone{resp: resp, err: err}
	}
}

// autoMove plays one turn for the given player. It fetches fresh state from the
// server (never reads shared state from a goroutine), then either plays a random
// hand card (play_hand auto-ends the turn and draws for the next player) or ends
// the turn if the hand is empty. Stale races (the other client moved first and
// it's no longer this player's turn) are suppressed and retried by the tick loop.
func (m *Model) autoMove(player int) tea.Cmd {
	m.botBusy = true
	return func() tea.Msg {
		time.Sleep(350 * time.Millisecond) // let the human watch
		resp, err := m.c.State(m.gameID)
		if err != nil {
			return actionDone{err: err, fromBot: true}
		}
		st := resp.State
		if st == nil || st.Phase == "game_over" {
			return actionDone{resp: resp, err: nil, fromBot: true}
		}
		if st.CurrentTurn != player {
			// stale: someone else took the turn. Refresh and back off; the tick
			// loop will re-trigger if it's still this player's turn.
			r2, e2 := m.c.State(m.gameID)
			return actionDone{resp: r2, err: e2, fromBot: true}
		}
		side := st.Player[player]
		var a Action
		if len(side.Hand) > 0 {
			a = Action{
				Player:  player,
				Type:    "play_hand",
				Payload: map[string]any{"hand_indices": []int{rand.Intn(len(side.Hand))}},
			}
		} else {
			a = Action{Player: player, Type: "end_turn"}
		}
		r, err := m.c.Action(m.gameID, a)
		return actionDone{resp: r, err: err, fromBot: true}
	}
}

// ── State handling ─────────────────────────────────────────────────────────────

func (m *Model) applyResp(resp *ReplayResp) {
	if resp == nil || resp.State == nil {
		return
	}
	// Snapshot scores BEFORE swapping in the new state, so score_update
	// floaters can show the delta rather than the server's running total.
	oldScores := m.lastScore
	if m.g != nil {
		oldScores = [2]int{m.g.Player[0].Score, m.g.Player[1].Score}
	}
	// The engine emits card_played twice per card (once as the anim event,
	// once as the EventCardPlayed trigger that drives board reactions). They
	// share the same CardID, so collapse consecutive duplicates before they
	// reach the log / floaters.
	evs := dedupEvents(resp.Events)
	m.g = resp.State
	m.events = append(m.events, evs...)
	m.lastScore = m.addFloaters(evs, oldScores)
	m.sel = m.sel[:0]
	m.lastSel = -1
	m.reordered = false // the refreshed hand is the server's canonical order
	m.caret = mod(m.caret, max(1, len(m.hand())))
	m.errMsg = ""
	// Keep the board hover within the (possibly shrunken) active board.
	if m.g != nil {
		if n := len(m.g.Player[int(m.boardSide)].Board); n > 0 {
			m.boardCard = mod(m.boardCard, n)
		} else {
			m.boardCard = 0
		}
	}
	// If the refreshed state no longer has a hand (e.g. the bot just drew and
	// it's not our turn), drop back to the overview on the hand so the cursor
	// doesn't dangle over a now-missing card.
	if len(m.hand()) == 0 {
		m.zoom = zoomOut
		m.focus = handFocus
		m.infoScroll = 0
	}
}

// dedupEvents collapses consecutive animation events that describe the same
// card (the double "card_played" emit noted above). Distinct cards keep
// distinct CardIDs, so this never merges genuinely separate plays.
func dedupEvents(events []Event) []Event {
	var out []Event
	for _, e := range events {
		if len(out) > 0 && evKey(out[len(out)-1]) == evKey(e) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func evKey(e Event) string {
	return fmt.Sprintf("%s|p%d|c%s|%s", e.Type, e.Player, e.CardID, e.Detail)
}

// addFloaters turns animation events into floating text. score_update's Detail
// is the player's running total (per the engine), so we diff it against the
// pre-action snapshot to recover the per-event delta. Returns the updated score
// snapshot so the caller can feed it back in on the next action.
func (m *Model) addFloaters(events []Event, oldScores [2]int) [2]int {
	for _, ev := range events {
		var text string
		switch ev.Type {
		case "score_update":
			total, _ := strconv.Atoi(ev.Detail)
			delta := total - oldScores[ev.Player]
			if delta != 0 {
				text = fmt.Sprintf("+%d ⚡", delta)
			}
			oldScores[ev.Player] = total
		case "card_played":
			text = ev.Detail + " ▶"
		case "card_drawn":
			text = "📥 " + ev.Detail
		case "card_expired":
			text = ev.Detail + " 💨"
		case "card_discarded":
			text = ev.Detail + " 🗑"
		case "deck_exhausted":
			text = "🔄 " + ev.Detail
		case "game_over":
			text = "🏆 " + ev.Detail
		default:
			continue // hand_reordered / score_gained are silent here
		}
		if text != "" {
			m.floaters = append(m.floaters, Floater{Text: text})
		}
	}
	if len(m.floaters) > maxFloaters {
		m.floaters = m.floaters[len(m.floaters)-maxFloaters:]
	}
	return oldScores
}

// ageFloaters advances the float-up animation. Floaters share a 200ms cadence —
// half the 100ms game tick — so event text rises ~50% slower without slowing bot
// polling / state refresh. `ticks` parity gates it; direct callers (e.g. tests)
// with ticks==0 age on every call.
func (m *Model) ageFloaters() {
	if m.ticks%2 != 0 {
		return
	}
	kept := m.floaters[:0]
	for _, f := range m.floaters {
		f.Age++
		if f.Age < floaterMaxAge {
			kept = append(kept, f)
		}
	}
	m.floaters = kept
}

// ── Helpers ────────────────────────────────────────────────────────────────────

func (m *Model) hand() []Card {
	if m.g == nil {
		return nil
	}
	return m.g.Player[m.me].Hand
}

func (m *Model) moveSel(d int) {
	n := len(m.hand())
	if n == 0 {
		m.caret = 0
		return
	}
	m.caret = mod(m.caret+d, n)
}

// moveBoardCard hovers to the neighboring card on the active board, wrapping.
func (m *Model) moveBoardCard(d int) {
	if m.g == nil {
		return
	}
	n := len(m.g.Player[int(m.boardSide)].Board)
	if n == 0 {
		m.boardCard = 0
		return
	}
	m.boardCard = mod(m.boardCard+d, n)
}

// toggleSel adds/removes idx from the selection (no duplicates; capped at 5).
// The most recently added card becomes lastSel — what the info box pins to.
func (m *Model) toggleSel(idx int) {
	if idx < 0 || idx >= len(m.hand()) {
		return
	}
	for i, v := range m.sel {
		if v == idx {
			m.sel = append(m.sel[:i], m.sel[i+1:]...)
			if len(m.sel) == 0 {
				m.lastSel = -1
			}
			return
		}
	}
	if len(m.sel) < maxHandPlay {
		m.sel = append(m.sel, idx)
		sortIntSlice(m.sel)
		m.lastSel = idx
	}
}

// moveCard swaps the single selected card with its neighbor (used when len(sel)==1).
// The selection follows the card to its new position; the caret stays put so
// repeated h/l presses adjust the same card without chasing it.
func (m *Model) moveCard(d int) {
	if len(m.sel) != 1 {
		return
	}
	n := len(m.hand())
	if n <= 1 {
		return
	}
	src := m.sel[0]
	dst := mod(src+d, n)
	m.swapHandPositions(src, dst)
	m.sel = []int{dst}
	m.lastSel = dst
	m.reordered = true
}

// swapCards swaps the two selected cards' positions (used when len(sel)==2).
func (m *Model) swapCards() {
	if len(m.sel) != 2 {
		return
	}
	m.swapHandPositions(m.sel[0], m.sel[1])
	m.caret = m.sel[1]
	m.reordered = true
	// The two selected cards traded places; keep the info pinned to the same card.
	switch m.lastSel {
	case m.sel[0]:
		m.lastSel = m.sel[1]
	case m.sel[1]:
		m.lastSel = m.sel[0]
	}
}

func (m *Model) swapHandPositions(a, b int) {
	h := m.hand()
	if a < 0 || b < 0 || a >= len(h) || b >= len(h) {
		return
	}
	h[a], h[b] = h[b], h[a]
}

func (m *Model) validSel() bool {
	return len(m.sel) >= 1 && len(m.sel) <= maxHandPlay
}

// termWidth is the last known terminal width, falling back to 80 until the
// first WindowSizeMsg arrives. Drives left/right panel alignment.
func (m *Model) termWidth() int {
	if m.width > 0 {
		return m.width
	}
	return 80
}

// scrollInfo nudges the info box's vertical scroll offset. Clamping to the
// available description lines happens at render time, so over-scrolling here
// is harmless.
func (m *Model) scrollInfo(d int) {
	m.infoScroll += d
	if m.infoScroll < 0 {
		m.infoScroll = 0
	}
}

// scrollLog nudges the event-log scrollback. logScroll==0 means "pinned to the
// newest lines"; positive values surface older events. Clamping to the
// available history happens at render time.
func (m *Model) scrollLog(d int) {
	m.logScroll += d
	if m.logScroll < 0 {
		m.logScroll = 0
	}
}
