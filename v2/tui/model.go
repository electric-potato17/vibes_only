package main

import (
	"math/rand"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Model holds all TUI state. The Elm architecture: Update handles messages,
// View renders. The API server is the single source of truth for game state —
// every action response carries the fresh state + events back.
type Model struct {
	c *Client
	g *GameState

	gameID string
	me     int // human is always player 0
	bot    int // bot is always player 1

	seq      int
	events   []Event // full event log this session
	floaters []Floater

	sel     int // selected hand index
	botBusy bool
	errMsg  string

	startErr error
	started  bool
}

// Floater is THE one animation: a line of text that floats up 3 rows and fades.
type Floater struct {
	Text string
	Age  int // 0..floaterMaxAge
}

const (
	tickInterval  = 100 * time.Millisecond
	floaterMaxAge = 3 // lives 3 ticks (300ms), rendering bottom→top rows
	maxFloaters   = 6
	maxLogLines   = 8
	winThreshold  = 20
)

// ── Messages ─────────────────────────────────────────────────────────────────

type setupDone struct {
	gid  string
	resp *ReplayResp
	err  error
}

type actionDone struct {
	resp     *ReplayResp
	err      error
	fromBot  bool
}

type tickMsg time.Time

func (m *Model) Init() tea.Cmd {
	// If a game was passed in (-game), attach to it; otherwise create a fresh
	// one with a human + random bot.
	return func() tea.Msg {
		if m.gameID != "" {
			resp, err := m.c.State(m.gameID)
			return setupDone{gid: m.gameID, resp: resp, err: err}
		}
		me, err := m.c.CreatePlayer("phil", "pw")
		if err != nil {
			return setupDone{err: err}
		}
		bot, err := m.c.CreatePlayer("bot", "pw")
		if err != nil {
			return setupDone{err: err}
		}
		gid, err := m.c.CreateGame(me, bot)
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
		m.ageFloaters()
		cmds = append(cmds, tea.Tick(tickInterval, func(t time.Time) tea.Msg { return tickMsg(t) }))
		// If it's the bot's planning phase and the bot isn't already acting, let it move.
		if m.isTurn(m.bot) && !m.botBusy {
			cmds = append(cmds, m.botMove())
		}

	case actionDone:
		m.botBusy = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			break
		}
		m.applyResp(msg.resp)
		if msg.fromBot && m.isTurn(m.bot) {
			cmds = append(cmds, m.botMove()) // bot has more plays left
		}

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "left", "h":
			m.moveSel(-1)
		case "right", "l":
			m.moveSel(+1)
		case "enter", " ":
			if m.isTurn(m.me) && m.validSel() {
				cmds = append(cmds, m.playCardCmd(m.sel))
			}
		case "e", "tab":
			if m.isTurn(m.me) {
				cmds = append(cmds, m.endTurnCmd())
			}
		default:
			if len(msg.String()) == 1 && msg.String() >= "1" && msg.String() <= "9" {
				n := int(msg.String()[0] - '0')
				if n-1 < len(m.hand()) {
					m.sel = n - 1
				}
			}
		}
	}

	return m, tea.Batch(cmds...)
}

// ── Turn logic ───────────────────────────────────────────────────────────────
// The engine resolves both sides on every end_turn and increments Turn. So the
// planner on turn N is (N-1) % 2: turn 1 = P0, turn 2 = P1, turn 3 = P0, ...

func (m *Model) isTurn(p int) bool {
	if m.g == nil || m.g.Phase == "game_over" {
		return false
	}
	return mod(m.g.Turn-1, 2) == p
}

func mod(a, n int) int {
	r := a % n
	if r < 0 {
		return r + n
	}
	return r
}

// ── Actions ──────────────────────────────────────────────────────────────────

func (m *Model) playCardCmd(idx int) tea.Cmd {
	m.botBusy = false // a human move never blocks the bot flag
	return func() tea.Msg {
		resp, err := m.c.Action(m.gameID, Action{
			Player: m.me,
			Type:   "play_card",
			Payload: map[string]any{"hand_index": idx},
		})
		return actionDone{resp, err, false}
	}
}

func (m *Model) endTurnCmd() tea.Cmd {
	return func() tea.Msg {
		resp, err := m.c.Action(m.gameID, Action{Player: m.me, Type: "end_turn"})
		return actionDone{resp, err, false}
	}
}

// botMove plays the opponent's turn. It fetches fresh state from the server
// (never reads shared state from a goroutine) then picks a legal action:
// play a random card while plays remain, otherwise end the turn.
func (m *Model) botMove() tea.Cmd {
	m.botBusy = true
	return func() tea.Msg {
		time.Sleep(350 * time.Millisecond) // let the human watch
		resp, err := m.c.State(m.gameID)
		if err != nil {
			return actionDone{nil, err, true}
		}
		st := resp.State
		if st.Phase == "game_over" {
			return actionDone{resp, nil, true}
		}
		side := st.Player[m.bot]
		var a Action
		if side.PlaysUsed < side.MaxPlays && len(side.Hand) > 0 {
			a = Action{Player: m.bot, Type: "play_card",
				Payload: map[string]any{"hand_index": rand.Intn(len(side.Hand))}}
		} else {
			a = Action{Player: m.bot, Type: "end_turn"}
		}
		r, err := m.c.Action(m.gameID, a)
		return actionDone{r, err, true}
	}
}

// ── State handling ───────────────────────────────────────────────────────────

func (m *Model) applyResp(resp *ReplayResp) {
	m.g = resp.State
	m.seq = resp.Seq
	m.events = append(m.events, resp.Events...)
	m.addFloaters(resp.Events)
	m.sel = 0
	m.errMsg = ""
}

func (m *Model) addFloaters(events []Event) {
	for _, ev := range events {
		var text string
		switch ev.Type {
		case "card_scored":
			text = "+" + ev.Detail + " ⚡"
		case "card_played":
			text = ev.Detail + " ▶"
		case "card_expired":
			text = ev.Detail + " 💨"
		case "card_drawn":
			text = "drew " + ev.Detail
		case "turn_end":
			text = "→ turn " + ev.Detail
		case "game_over":
			text = "🏆 " + ev.Detail
		case "deck_exhausted":
			text = "🏳 " + ev.Detail
		default:
			continue // shake / attack_update are silent here
		}
		if text != "" {
			m.floaters = append(m.floaters, Floater{Text: text})
		}
	}
	if len(m.floaters) > maxFloaters {
		m.floaters = m.floaters[len(m.floaters)-maxFloaters:]
	}
}

func (m *Model) ageFloaters() {
	kept := m.floaters[:0]
	for _, f := range m.floaters {
		f.Age++
		if f.Age < floaterMaxAge {
			kept = append(kept, f)
		}
	}
	m.floaters = kept
}

// ── Helpers ──────────────────────────────────────────────────────────────────

func (m *Model) hand() []Card {
	if m.g == nil {
		return nil
	}
	return m.g.Player[m.me].Hand
}

func (m *Model) moveSel(d int) {
	n := len(m.hand())
	if n == 0 {
		m.sel = 0
		return
	}
	m.sel = mod(m.sel+d, n)
}

func (m *Model) validSel() bool {
	return m.sel >= 0 && m.sel < len(m.hand())
}
