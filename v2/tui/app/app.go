package app

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/panel"
	"github.com/phil/cardgame/v2/tui/ui"
)

// serverDone is the single message type carrying ANY server result — poll
// payloads and send acknowledgments alike. This keeps Update at four cases.
type serverDone struct {
	resp *api.ReplayResp
	err  error
}

// Mover is the injected opponent policy. It receives the CURRENT world and
// decides an action for its player (or nil). Pacing is inside the mover.
type Mover func(g *api.GameState) (player int, a *api.Action)

// App is the composition root. It owns all shared state and the pump. Panel
// internals, input routing, and rendering are delegated — App never touches them.
type App struct {
	client   *api.Client
	GameID   string
	DeckID   string // player's deck ID for shop/merchant
	me, bot  int
	world    *api.GameState
	events   []api.Event
	cursor   int
	sent     [2]bool
	mover    Mover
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
		{Title: "🃏 HAND", Help: "←→/1-9 nav  space toggle  enter play  e end  x swap  q quit"},
	}

	app := &App{
		client:  client,
		GameID:  "",
		me:      me,
		bot:      1 - me,
		mover:    HumanMover(3), // human plays, bot acts every 3 polls
		layout:   &Layout{},
		hand:     hand,
		info:     info,
		menu:     menu,
		shop:     shop,
		spectate: false,
		mode:     "menu",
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
func (a *App) SetMover(m Mover) { a.mover = m }

// Init fetches the initial state or quickstarts a new game.
// In menu mode, fetches presets instead.
func (app *App) Init() tea.Cmd {
	if app.mode == "menu" {
		return tea.Batch(
			func() tea.Msg {
				presets, err := app.client.Presets()
				return menuLoadedMsg{presets: presets, err: err}
			},
			nextTick(),
		)
	}
	if app.mode == "shop" {
		return tea.Batch(
			func() tea.Msg {
				visit, err := app.client.GetMerchant(app.DeckID)
				contacts, _ := app.client.GetContacts(app.DeckID)
				coins, _ := app.client.GetCoins(app.DeckID)
				collection, _ := app.client.GetCollection(app.DeckID)
				return shopLoadedMsg{visit: visit, contacts: contacts, coins: coins, collection: collection, err: err}
			},
			nextTick(),
		)
	}
	return tea.Batch(
		func() tea.Msg {
			var resp *api.ReplayResp
			var err error
			if app.GameID != "" {
				resp, err = app.client.State(app.GameID)
			} else {
				gameID, deckIDs, err := app.client.Quickstart()
				if err != nil {
					return serverDone{err: err}
				}
				app.GameID = gameID
				app.DeckID = deckIDs[0] // human player is player 0
				resp, err = app.client.State(app.GameID)
			}
			return serverDone{resp: resp, err: err}
		},
		nextTick(),
	)
}

type menuLoadedMsg struct {
	presets []api.PresetDeck
	err     error
}

type shopLoadedMsg struct {
	visit      *api.MerchantVisit
	contacts   []string
	coins      int
	collection map[string]int
	err        error
}

// Update is the four-case pump. NO other message types.
func (app *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		app.layout.Resize(msg.Width, msg.Height)
		app.width = msg.Width

	case TickMsg:
		return app, tea.Batch(nextTick(), app.poll())

	case serverDone:
		app.sent = [2]bool{} // doors reopen FIRST
		if msg.err != nil && !suppressed(msg.err) {
			app.toast = msg.err.Error()
		}
		if msg.resp != nil {
			app.merge(msg.resp)
			// Check for game over - transition to shop (but not in spectator mode)
			if app.world != nil && app.world.Phase == "game_over" && app.DeckID != "" && app.mode == "game" && !app.spectate {
				app.mode = "shop"
				return app, func() tea.Msg {
					visit, err := app.client.GetMerchant(app.DeckID)
					contacts, _ := app.client.GetContacts(app.DeckID)
					coins, _ := app.client.GetCoins(app.DeckID)
					collection, _ := app.client.GetCollection(app.DeckID)
					return shopLoadedMsg{visit: visit, contacts: contacts, coins: coins, collection: collection, err: err}
				}
			}
			if p, a := app.mover(app.world); a != nil {
					return app, app.send(p, a)
				}
		}

	case menuLoadedMsg:
		m := app.menu.(*panel.Menu)
		m.SetPresets(msg.presets, "")
		if msg.err != nil {
			m.SetPresets(nil, msg.err.Error())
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
				case panel.MenuActionType:
					presetID := a.Payload["preset_id"].(string)
					return app, app.startGameWithPreset(presetID)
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
	return app.dispatch(func() tea.Msg {
		_, err := app.client.Do(app.GameID, *a)
		return serverDone{err: err}
	})
}


func (app *App) dispatch(cmd func() tea.Msg) tea.Cmd {
	return cmd
}

// poll fetches the latest state + events. No game yet (menu/shop) → nothing
// to poll; the GameID is empty and the /games//state path would 404.
func (app *App) poll() tea.Cmd {
	if !app.started || app.GameID == "" {
		return nil
	}
	return func() tea.Msg {
		resp, err := app.client.State(app.GameID)
		return serverDone{resp: resp, err: err}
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
		return animStrip(app.events, app.cursor, w, h)
	case Info:
		return app.keys.Leaf(2).View(g, w, h)
	case Hand:
		return app.keys.Leaf(3).View(g, w, h)
	}
	return ""
}

// merge applies the prefix-stable merge rule from CONTRACT Part 3.
func (app *App) merge(r *api.ReplayResp) {
	fresh := panel.Dedupe(r.Events[len(app.events):])
	app.world = r.State
	app.events = append(app.events, fresh...)
	if app.cursor == len(app.events)-len(fresh) {
		app.cursor = len(app.events)
	}
	if app.keys.Zoomed() && !app.keys.Active(app.keys.Focused(), app.world) {
		app.keys.Unzoom()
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

// startGameWithPreset creates a new game using the selected preset.
func (app *App) startGameWithPreset(presetID string) tea.Cmd {
	return func() tea.Msg {
		gameID, deckIDs, err := app.client.QuickstartWithPreset(presetID)
		if err != nil {
			return serverDone{err: err}
		}
		app.GameID = gameID
		app.DeckID = deckIDs[0] // human player is player 0
		app.mode = "game"
		resp, err := app.client.State(app.GameID)
		return serverDone{resp: resp, err: err}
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

// HumanMover only acts for the bot (player 1). Human (player 0) plays manually.
// Bot acts every `every` polls (100ms each).
func HumanMover(every int) Mover {
	if every <= 0 {
		every = 1
	}
	polls := 0
	return func(g *api.GameState) (int, *api.Action) {
		polls++
		if g == nil || g.Phase == "game_over" {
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
		// Bot's turn: pace it
		if polls%every != 0 {
			return -1, nil
		}
		return p, playListAction(g, p)
	}
}

// RandomBot returns a Mover that plays ONE hand card for the player whose
// turn it is; ends turn on empty hand. Paces itself: acts every `every`-th
// poll (100ms each), so QA harnesses can slow the whole game down.
func RandomBot(every int) Mover {
	if every <= 0 {
		every = 1
	}
	polls := 0
	return func(g *api.GameState) (int, *api.Action) {
		polls++
		if g == nil || g.Phase == "game_over" {
			return -1, nil
		}
		p := g.CurrentTurn
		if p < 0 || p >= len(g.Player) {
			return -1, nil
		}
		// Pace: act only every Nth poll
		if polls%every != 0 {
			return -1, nil
		}
		// Play first card (not random; deterministic for testing)
		return p, playListAction(g, p)
	}
}

// BothSides returns a Mover that always acts for g.CurrentTurn (spectate mode).
func BothSides() Mover {
	return func(g *api.GameState) (int, *api.Action) {
		if g == nil || g.Phase == "game_over" {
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
// maxPlayPerTurn cards, in hand order. Returns end_turn when the hand is empty.
func playListAction(g *api.GameState, p int) *api.Action {
	hand := g.Player[p].Hand
	if len(hand) == 0 {
		return &api.Action{Type: "end_turn", Payload: map[string]any{}}
	}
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

// animStrip renders the animation strip from events and cursor.
// Called from View to slot into Floaters region.
func animStrip(events []api.Event, cursor, w, h int) string {
	rows := panel.AnimStrip(events, cursor, w)
	return strings.Join(rows, "\n")
}