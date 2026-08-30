package app

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/panel"
	"github.com/phil/cardgame/v2/tui/ui"
)

// pollDone carries a periodic state refresh. Polls only run when it is NOT
// our turn: on our turn the server state cannot change except through our
// own actions, which come back as acks — so we wait instead of polling.
// Polls never reopen send doors (an action is posted at most once).
type pollDone struct {
	resp *api.ReplayResp
	err  error
}

// sendDone acknowledges one action posted for a player. It reopens that
// player's door only — the single ack for a single send keeps "play events
// 1x" hard: a poll or another player's ack can never double-fire this one.
type sendDone struct {
	who  int
	resp *api.ReplayResp
	err  error
}

// Mover is the injected opponent policy. It receives the CURRENT world and
// decides an action for its player (or nil). The door guarantees at most one
// in-flight action per player, so a mover cannot double-fire.
type Mover func(g *api.GameState) (player int, a *api.Action)

// App is the composition root. It owns all shared state and the pump. Panel
// internals, input routing, and rendering are delegated — App never touches them.
type App struct {
	client   *api.Client
	GameID   string
	DeckID   string // player's deck ID for shop/merchant
	me       int
	world    *api.GameState
	events   []api.Event
	cursor   int
	sent     [2]bool
	mover    Mover
	moverSet bool // true when SetMover was called (test seam/spectate)
	layout   *Layout
	keys     *Keyboard
	hand     *panel.Hand
	info     *panel.Info
	menu     panel.Screen
	shop     panel.Screen
	spectate bool
	mode     string // "menu" | "game" | "shop"
	width    int
	started  bool
	startErr error
	toast    string
	lastTurn int         // last merged CurrentTurn (bot-pace arming)
	nextAct  time.Time   // next auto-move time (bot-pace beat)
	anim     *panel.Anim // live float birth tracking (cursor at tail)
}

// NewApp constructs the full wiring per CONTRACT Part 3.
func NewApp(client *api.Client, me int) *App {
	hand := panel.NewHand(me)
	board := panel.NewBoard()
	log := panel.NewLog(func() []api.Event { return nil })
	info := panel.NewInfo(func(g *api.GameState) *api.Card { return hand.FocusedCard(g) })
	menu := panel.NewMenu()
	shop := panel.NewShop()

	meta := []panel.LeafMeta{
		{Title: "🏰 BOARDS", Help: "←→ card  ↑↓ switch  tab zoom  q quit"},
		{Title: "📜 LOG", Help: "↑↓ scroll  tab zoom  q quit"},
		{Title: "💡 INFO", Help: "↑↓ scroll  tab zoom  q quit"},
		{Title: "🃏 HAND", Help: "←→/1-9 nav  space toggle  enter play/pass  x swap  q quit"},
	}

	app := &App{
		client:   client,
		GameID:   "",
		me:       me,
		mover:    HumanMover(), // human plays; bot acts immediately on its turn
		lastTurn: -1,
		layout:   &Layout{},
		hand:     hand,
		info:     info,
		menu:     menu,
		shop:     shop,
		spectate: false,
		mode:     "menu",
		anim:     panel.NewAnim(),
	}
	// Patch log's event reader now that app.events exists.
	log.SetEvents(func() []api.Event { return app.events })
	app.keys = NewKeyboard(
		[]panel.Panel{board, log, info, hand},
		meta,
		func(p panel.Panel, g *api.GameState) bool {
			if a, ok := p.(interface{ Active(*api.GameState) bool }); ok {
				return a.Active(g)
			}
			return true
		},
	)
	return app
}

// NewSpectator attaches to an existing game and auto-plays both sides.
func NewSpectator(client *api.Client) *App {
	a := NewApp(client, 0)
	a.spectate = true
	a.mover = BothSides()
	return a
}

// SetMover overrides the injected opponent policy (test seam).
func (a *App) SetMover(m Mover) {
	a.mover = m
	a.moverSet = true
}

// Init fetches the initial state or quickstarts a new game.
// In menu mode, fetches presets instead.
func (app *App) Init() tea.Cmd {
	if app.mode == "menu" {
		return tea.Batch(
			func() tea.Msg {
				runs, err := app.client.LocalDecks()
				return menuLoadedMsg{runs: runs, err: err}
			},
			nextTick(),
		)
	}
	if app.mode == "shop" {
		return tea.Batch(app.loadShop(), nextTick())
	}
	return tea.Batch(
		func() tea.Msg {
			var resp *api.ReplayResp
			var err error
			if app.GameID != "" {
				resp, err = app.client.State(app.GameID)
			} else {
				gameID, deckIDs, err := app.client.Quickstart("ai", "random")
				if err != nil {
					return pollDone{err: err}
				}
				app.GameID = gameID
				app.DeckID = deckIDs[0] // human player is player 0
				resp, err = app.client.State(app.GameID)
			}
			return pollDone{resp: resp, err: err}
		},
		nextTick(),
	)
}

type menuLoadedMsg struct {
	runs []api.RunDeck
	err  error
}

type shopLoadedMsg struct {
	visit      *api.MerchantVisit
	contacts   []string
	coins      int
	collection map[string]int
	err        error
}

// Update is the pump. NO other message types.
func (app *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		app.layout.Resize(msg.Width, msg.Height)
		app.width = msg.Width

	case TickMsg:
		return app, tea.Batch(nextTick(), app.poll(), app.pacedAct())

	case pollDone:
		return app, app.refresh(msg.resp, msg.err)

	case sendDone:
		app.sent[msg.who] = false // reopen only this player's door
		return app, app.refresh(msg.resp, msg.err)

	case menuLoadedMsg:
		m := app.menu.(*panel.Menu)
		m.SetDecks(msg.runs, "")
		if msg.err != nil {
			m.SetDecks(nil, msg.err.Error())
		}

	case shopLoadedMsg:
		s := app.shop.(*panel.Shop)
		s.SetVisit(msg.visit, msg.contacts, msg.coins, msg.collection, "")
		if msg.err != nil {
			s.SetVisit(nil, nil, 0, nil, msg.err.Error())
		}

	case shopActionResultMsg:
		s := app.shop.(*panel.Shop)
		if msg.err != nil {
			s.SetToast(msg.err.Error())
		} else {
			s.SetVisit(msg.visit, msg.contacts, msg.coins, msg.collection, "")
			if msg.result != nil {
				s.SetToast(msg.result.Message)
			}
		}

	case tea.KeyMsg:
		k := msg.String()
		switch {
		case k == "ctrl+c":
			return app, tea.Quit
		case k == "," || k == ".":
			app.scrub(k)
		case app.keys.Jump(k, app.world):
			// jump handled
		case k == "q" && (app.mode == "menu" || app.mode == "game"):
			// q quits from menu and game; shop's q routes to exit_shop below
			return app, tea.Quit
		default:
			var a *api.Action
			switch app.mode {
			case "menu":
				a = app.menu.HandleKey(app.world, k)
			case "shop":
				a = app.shop.HandleKey(app.world, k)
			default:
				a = app.keys.HandleKey(app.world, k)
			}
			if a != nil {
				switch a.Type {
				case panel.MenuEnemyPickAction:
					// Opening the enemy picker is pure UI state; no network.
					app.menu.(*panel.Menu).ShowEnemyPicker()
				case panel.MenuNewDeckAction:
					enemy := a.Payload["enemy"].(string)
					return app, app.startNewDeck(enemy)
				case panel.MenuResumeAction:
					deckID := a.Payload["deck_id"].(string)
					enemy := a.Payload["enemy"].(string)
					return app, app.startResume(deckID, enemy)
				case panel.ShopActionType:
					return app, app.handleShopAction(a)
				default:
					return app, app.send(app.me, a)
				}
			}
		}
	}
	return app, nil
}

// send dispatches an action through the per-player door. Caller MUST NOT set
// Player — the send-door stamps identity. Returns the dispatch cmd; a closed
// door or nil action yields nil. Callers MUST return the cmd to the tea loop,
// otherwise the action never reaches the server.
func (app *App) send(who int, a *api.Action) tea.Cmd {
	if a == nil || app.sent[who] {
		return nil
	}
	app.sent[who] = true
	a.Player = who
	return func() tea.Msg {
		resp, err := app.client.Do(app.GameID, *a)
		return sendDone{who: who, resp: resp, err: err}
	}
}

// refresh applies one server payload — a poll (not our turn) or an action
// ack (our turn). We TRUST the server wholly: world and event log are
// replaced from the payload, then the world is reacted to (shop transition,
// bot-beat arm). No reconciliation, no caching.
func (app *App) refresh(r *api.ReplayResp, err error) tea.Cmd {
	if err != nil && !suppressed(err) {
		app.toast = err.Error()
	}
	// Never merge a payload without a world: a transient error or an empty
	// body arrives with State == nil, and trusting it wholesale would swap
	// app.world to nil and deref-panic on the next line.
	if r == nil || r.State == nil {
		return nil
	}
	app.merge(r)
	app.armBot()
	if app.world.Phase == "game_over" && app.DeckID != "" && app.mode == "game" && !app.spectate {
		app.mode = "shop"
		return app.loadShop()
	}
	return nil
}

// botPace is the beat for auto-played sides (local bot, spectate, random).
// Auto moves fire from pacedAct on tick cadence, so games flow evenly
// instead of resolving in a stampede of back-to-back acks.
const botPace = 250 * time.Millisecond

// armBot starts a pacing beat whenever the turn changes. The beat fires on
// the next tick via pacedAct; while the turn is stable the beat only re-arms
// per action, keeping auto moves ~botPace apart.
func (app *App) armBot() {
	if app.world == nil || isGameOver(app.world) {
		return
	}
	if app.world.CurrentTurn != app.lastTurn {
		app.lastTurn = app.world.CurrentTurn
		app.nextAct = time.Now().Add(botPace)
	}
}

// pacedAct runs one auto action per pacing beat. The door still guards
// double-fire (play events 1x); pacing only shapes WHEN auto moves happen.
func (app *App) pacedAct() tea.Cmd {
	if !app.started || app.mode != "game" || app.world == nil || isGameOver(app.world) {
		return nil
	}
	if time.Now().Before(app.nextAct) {
		return nil
	}
	p, a := app.mover(app.world)
	app.nextAct = time.Now().Add(botPace)
	if a == nil {
		return nil
	}
	return app.send(p, a)
}

// poll fetches the latest state — but only when it is NOT our turn (or in
// spectate, or before the first merge). On our turn the server state cannot
// change except through our own actions, and those come back as acks, so
// polling would be noise and could reopen doors early.
func (app *App) poll() tea.Cmd {
	if !app.started || app.GameID == "" || app.mode != "game" {
		return nil
	}
	if app.spectate {
		return app.fetchState()
	}
	if app.world != nil && app.world.CurrentTurn == app.me && app.world.Phase != "game_over" {
		return nil // our turn — wait for our ack instead of polling
	}
	return app.fetchState()
}

func (app *App) fetchState() tea.Cmd {
	return func() tea.Msg {
		resp, err := app.client.State(app.GameID)
		return pollDone{resp: resp, err: err}
	}
}

// renderBody renders one region's body at the content size its slot needs.
// The Layout asks for each slot at exactly the dimensions it boxes at —
// panels that return "" on h<=0 (Board, Hand) get real sizes, so content
// actually renders.
func (app *App) renderBody(r Region, w, h int) string {
	g := app.world
	if g == nil {
		return ""
	}
	switch r {
	case YouBoard:
		return app.keys.Leaf(0).View(g, w, h)
	case EnemyBoard:
		return app.keys.Leaf(0).View(g, w, h) // board renders both sides
	case Log:
		return app.keys.Leaf(1).View(g, w, h)
	case Floaters:
		return app.animStrip(app.events, app.cursor, w, h)
	case Info:
		return app.keys.Leaf(2).View(g, w, h)
	case Hand:
		return app.keys.Leaf(3).View(g, w, h)
	}
	return ""
}

// merge trusts the server: world and the event log are replaced wholesale
// with the payload (Dedupe collapses duplicate animation emits). Fresh events
// at the tail get live-float births (Anim.Tail). The replay cursor stays at
// the tail unless the user scrubbed back — then it clamps into the fresh log
// instead of jumping.
func (app *App) merge(r *api.ReplayResp) {
	prevLen := len(app.events)
	wasAtEnd := app.cursor >= len(app.events)
	app.world = r.State
	app.events = panel.Dedupe(r.Events)
	app.anim.Tail(app.events, prevLen, time.Now())
	if wasAtEnd {
		app.cursor = len(app.events)
	} else if app.cursor > len(app.events) {
		app.cursor = len(app.events)
	}
	if app.keys.InFocus() && !app.keys.Active(app.keys.FocusedLeaf(), app.world) {
		app.keys.Unfocus()
	}
	app.started = true
}

// scrub moves the replay cursor (transport keys: , back / . forward).
func (app *App) scrub(k string) {
	if k == "," {
		app.cursor--
	} else if k == "." {
		app.cursor++
	}
	if app.cursor < 0 {
		app.cursor = 0
	}
	if app.cursor > len(app.events) {
		app.cursor = len(app.events)
	}
}

// loadShop fetches the merchant + deck economy for the shop screen.
func (app *App) loadShop() tea.Cmd {
	return func() tea.Msg {
		visit, err := app.client.GetMerchant(app.DeckID)
		contacts, _ := app.client.GetContacts(app.DeckID)
		coins, _ := app.client.GetCoins(app.DeckID)
		collection, _ := app.client.GetCollection(app.DeckID)
		return shopLoadedMsg{visit: visit, contacts: contacts, coins: coins, collection: collection, err: err}
	}
}

// startNewDeck creates a fresh run: a new deck vs the chosen enemy kind,
// then loads the new game's state.
func (app *App) startNewDeck(enemy string) tea.Cmd {
	return func() tea.Msg {
		gameID, deckIDs, err := app.client.Quickstart(enemy, "random")
		if err != nil {
			return pollDone{err: err}
		}
		app.GameID = gameID
		app.DeckID = deckIDs[0] // human player is player 0
		app.mode = "game"
		if !app.moverSet {
			app.SetMover(moverFor(enemy))
		}
		resp, err := app.client.State(app.GameID)
		return pollDone{resp: resp, err: err}
	}
}

// startResume continues a started run (its deck + enemy kind) in a new game.
func (app *App) startResume(deckID, enemy string) tea.Cmd {
	return func() tea.Msg {
		gameID, deckIDs, err := app.client.ResumeDeck(deckID)
		if err != nil {
			return pollDone{err: err}
		}
		app.GameID = gameID
		app.DeckID = deckIDs[0] // the run's deck stays the human deck
		app.mode = "game"
		if !app.moverSet {
			app.SetMover(moverFor(enemy))
		}
		resp, err := app.client.State(app.GameID)
		return pollDone{resp: resp, err: err}
	}
}

// moverFor picks the opponent policy for a run's enemy kind: "static" is a
// dummy that passes every turn; everything else gets the fighting AI bot.
func moverFor(enemy string) Mover {
	if enemy == panel.EnemyStatic {
		return StaticMover()
	}
	return HumanMover()
}

// StaticMover only acts for player 1, and every bot turn is a pass — a
// practice dummy that never plays cards.
func StaticMover() Mover {
	return func(g *api.GameState) (int, *api.Action) {
		if isGameOver(g) {
			return -1, nil
		}
		p := g.CurrentTurn
		if p < 0 || p >= len(g.Player) {
			return -1, nil
		}
		if p == 0 {
			return -1, nil // human plays manually
		}
		return p, passAction()
	}
}

// passAction is an empty play_hand — play_hand alone ends the turn (a pass).
func passAction() *api.Action {
	return &api.Action{
		Type: "play_hand",
		Payload: map[string]any{
			"hand_indices": []int{},
			"hand_order":   []string{},
		},
	}
}

// handleShopAction processes shop actions (buy service, buy contact, exit shop).
func (app *App) handleShopAction(a *api.Action) tea.Cmd {
	actionType := a.Payload["action_type"].(string)
	switch actionType {
	case "buy_service":
		index := a.Payload["index"].(int)
		return func() tea.Msg {
			visit, result, err := app.client.ExecuteService(app.DeckID, index)
			if err != nil {
				return shopActionResultMsg{err: err}
			}
			contacts, _ := app.client.GetContacts(app.DeckID)
			coins, _ := app.client.GetCoins(app.DeckID)
			collection, _ := app.client.GetCollection(app.DeckID)
			return shopActionResultMsg{visit: visit, result: result, contacts: contacts, coins: coins, collection: collection, err: nil}
		}
	case "buy_contact":
		contactID := a.Payload["contact_id"].(string)
		return func() tea.Msg {
			contacts, err := app.client.BuyContact(app.DeckID, contactID)
			if err != nil {
				return shopActionResultMsg{err: err}
			}
			visit, _ := app.client.GetMerchant(app.DeckID)
			coins, _ := app.client.GetCoins(app.DeckID)
			collection, _ := app.client.GetCollection(app.DeckID)
			return shopActionResultMsg{visit: visit, contacts: contacts, coins: coins, collection: collection, err: nil}
		}
	case "exit_shop":
		// Start a new game with the same deck (or return to menu)
		app.mode = "menu"
		// Clear game ID to start fresh
		app.GameID = ""
		app.started = false
		return app.Init()
	}
	return nil
}

type shopActionResultMsg struct {
	visit      *api.MerchantVisit
	result     *api.ServiceResult
	contacts   []string
	coins      int
	collection map[string]int
	err        error
}

// View assembles the frame: Header + Place(...) + help + toast.
func (app *App) View() string {
	if app.mode == "menu" {
		h := app.layout.H
		if h <= 0 {
			h = 24 // reasonable default for menu before first resize
		}
		return app.menu.View(app.world, app.width, h)
	}
	if app.mode == "shop" {
		h := app.layout.H
		if h <= 0 {
			h = 24
		}
		return app.shop.View(app.world, app.width, h)
	}
	if !app.started {
		if app.startErr != nil {
			return "error: " + app.startErr.Error() + "\n\nis the server running? (cd v2 && go run .)"
		}
		return "connecting…"
	}
	g := app.world
	header := Header(g, app.events)

	// Render panels into slot bodies with appropriate dimensions.
	// Layout.Place will size them correctly based on terminal width.
	mid := app.layout.Place(app.renderBody, app.keys)

	help := joinHelp(app.keys.FocusedHelp(), "q quit  , . replay")
	var parts []string
	parts = append(parts, header, mid)
	if help != "" {
		parts = append(parts, help)
	}
	if app.toast != "" {
		parts = append(parts, ui.Dim.Render(app.toast))
	}
	return strings.Join(parts, "\n")
}

// nextTick returns a tick message at 100ms interval (legacy tickInterval).
func nextTick() tea.Cmd {
	return tea.Tick(time.Millisecond*100, func(t time.Time) tea.Msg {
		return TickMsg(t)
	})
}

type TickMsg time.Time

// suppressed checks if an error is a known-bot/transient failure that should
// not toast. Matches legacy isSuppressedBotErr.
func suppressed(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "not your turn") ||
		strings.Contains(s, "game is over") ||
		strings.Contains(s, "invalid action")
}

// isGameOver checks if game is over from GameState (uses Phase from server).
func isGameOver(g *api.GameState) bool {
	return g != nil && g.Phase == "game_over"
}

// HumanMover only acts for the bot (player 1). Human (player 0) plays
// manually. Bot acts immediately on its turn.
func HumanMover() Mover {
	return func(g *api.GameState) (int, *api.Action) {
		if isGameOver(g) {
			return -1, nil
		}
		p := g.CurrentTurn
		if p < 0 || p >= len(g.Player) {
			return -1, nil
		}
		// Human's turn: do nothing, let them play
		if p == 0 {
			return -1, nil
		}
		// Bot's turn: act immediately
		return p, playListAction(g, p)
	}
}

// RandomBot returns a Mover that plays for whoever's turn it is, ending turn
// on empty hand. Acts immediately on its turn.
func RandomBot() Mover {
	return func(g *api.GameState) (int, *api.Action) {
		if isGameOver(g) {
			return -1, nil
		}
		p := g.CurrentTurn
		if p < 0 || p >= len(g.Player) {
			return -1, nil
		}
		return p, playListAction(g, p)
	}
}

// BothSides returns a Mover that always acts for g.CurrentTurn (spectate mode).
func BothSides() Mover {
	return func(g *api.GameState) (int, *api.Action) {
		if isGameOver(g) {
			return -1, nil
		}
		p := g.CurrentTurn
		if p < 0 || p >= len(g.Player) {
			return -1, nil
		}
		return p, playListAction(g, p)
	}
}

func cardIDs(cards []api.Card) []string {
	ids := make([]string, len(cards))
	for i, c := range cards {
		ids[i] = c.ID
	}
	return ids
}

// maxPlayPerTurn mirrors DefaultConfig.MaxPlayPerTurn — the mover plays up to
// this many cards each turn. The engine rejects over-limit plays.
const maxPlayPerTurn = 5

// playListAction builds a play_hand action that empties the whole hand up to
// maxPlayPerTurn cards, in hand order. Empty hand → empty play_hand = pass
// (play_hand alone signals end of turn; there is no separate end_turn).
func playListAction(g *api.GameState, p int) *api.Action {
	hand := g.Player[p].Hand
	n := len(hand)
	if n > maxPlayPerTurn {
		n = maxPlayPerTurn
	}
	indices := make([]int, n)
	for i := range indices {
		indices[i] = i
	}
	return &api.Action{
		Type: "play_hand",
		Payload: map[string]any{
			"hand_indices": indices,
			"hand_order":   cardIDs(hand),
		},
	}
}

// joinHelp joins focused help with global bindings.
func joinHelp(focused, global string) string {
	if focused == "" {
		return global
	}
	return focused + "  ·  " + global
}

// animStrip renders the animation strip from events and cursor. Live play
// (cursor at tail) uses the time-based float — events rise and fade. Scrub
// mode (cursor behind tail) falls back to the deterministic ladder so
// re-watching is clock-free.
func (app *App) animStrip(events []api.Event, cursor, w, h int) string {
	rows := app.anim.Strip(events, cursor, w, h, time.Now())
	return strings.Join(rows, "\n")
}
