package app

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/phil/cardgame/v2/tui/api"
	"github.com/phil/cardgame/v2/tui/carddb"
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
	log      *panel.Log
	menu     *panel.Menu
	shop     *panel.Shop
	buyShop  *panel.BuyShop
	spectate bool
	mode     string // "menu" | "game" | "shop" | "buyshop"
	width    int
	started  bool
	toast    string
	replayAt time.Time // non-zero while an r-replay holds the anim cursor
}

// NewApp constructs the full wiring per CONTRACT Part 3.
func NewApp(client *api.Client, me int) *App {
	hand := panel.NewHand(me)
	board := panel.NewBoard()
	log := panel.NewLog(func() []api.Event { return nil })
	// INFO lens: a card selected in the history browser wins; otherwise the
	// focused hand card, exactly as before the browser existed.
	info := panel.NewInfo(func(g *api.GameState) *api.Card {
		if _, ev, ok := log.SelectedEvent(); ok {
			if c := cardFromEvent(g, ev); c != nil {
				return c
			}
		}
		return hand.FocusedCard(g)
	})
	menu := panel.NewMenu()
	shop := panel.NewShop()
	buyShop := panel.NewBuyShop()

	meta := []panel.LeafMeta{
		{Title: "🏰 BOARDS", Help: "←→ card  ↑↓ switch  enter zoom  q quit"},
		{Title: "📜 HISTORY", Help: "↑↓ turn  ←→ open/close  enter zoom/open  r replay"},
		{Title: "💡 INFO", Help: "↑↓ scroll  enter zoom  q quit"},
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
		log:      log,
		menu:     menu,
		shop:     shop,
		buyShop:  buyShop,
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
		return tea.Batch(app.loadShop(), nextTick())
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
		cmds := []tea.Cmd{nextTick()}
		if !app.replayAt.IsZero() && time.Since(app.replayAt) > 1500*time.Millisecond {
			app.replayAt = time.Time{} // replay hold over → resume live tail
			app.cursor = len(app.events)
		}
		if app.GameID != "" {
			cmds = append(cmds, app.poll())
		}
		return app, tea.Batch(cmds...)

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
				return app, app.loadShop()
			}
			if p, a := app.mover(app.world); a != nil {
				return app, app.send(p, a)
			}
		}

	case menuLoadedMsg:
		app.menu.SetPresets(msg.presets, "")
		if msg.err != nil {
			app.menu.SetPresets(nil, msg.err.Error())
		}

	case shopLoadedMsg:
		app.shop.SetVisit(msg.visit, msg.contacts, msg.coins, msg.collection, "")
		if msg.err != nil {
			app.shop.SetVisit(nil, nil, 0, nil, msg.err.Error())
		}

	case shopActionResultMsg:
		if msg.err != nil {
			app.shop.SetToast(msg.err.Error())
		} else {
			app.shop.SetVisit(msg.visit, msg.contacts, msg.coins, msg.collection, "")
			if msg.result != nil {
				app.shop.SetToast(msg.result.Message)
			}
		}

	case buyShopLoadedMsg:
		errStr := ""
		if msg.err != nil {
			errStr = msg.err.Error()
			msg.items, msg.coins, msg.collection = nil, 0, nil
		}
		app.buyShop.SetInventory(app.DeckID, msg.items, msg.coins, msg.collection, errStr)
		app.mode = "buyshop"

	case buyShopResultMsg:
		if msg.err != nil {
			// Failed buys mutate nothing server-side; stock/coins still valid.
			app.buyShop.SetToast(msg.err.Error())
			return app, nil
		}
		app.buyShop.ApplyPurchase(msg.cardKey, msg.coins)
		app.buyShop.SetToast(fmt.Sprintf("Bought %s −%d💰", carddb.Name(msg.cardKey), msg.cost))

	case tea.KeyMsg:
		k := msg.String()
		switch {
		case k == "ctrl+c":
			return app, tea.Quit
		case k == "q" && app.mode != "shop" && app.mode != "buyshop":
			// In shop scenes the panel owns q (exit to menu / back to merchant).
			return app, tea.Quit
		case k == "," || k == ".":
			app.scrub(k)
		case k == "r" && app.mode == "game" && app.keys.Focused() == app.log:
			// Replay: re-fire the selected history event's animation by
			// seeking the strip cursor just past it (AnimStrip is pure in
			// (events, cursor)). Held ~1.5s so the fade is visible, then the
			// tick resumes following the live tail.
			if idx, _, ok := app.log.SelectedEvent(); ok {
				app.cursor = idx + 1
				app.replayAt = time.Now()
			}
		case app.keys.Jump(k, app.world):
			// jump handled
		default:
			var a *api.Action
			switch app.mode {
			case "menu":
				a = app.menu.HandleKey(app.world, k)
			case "shop":
				a = app.shop.HandleKey(app.world, k)
			case "buyshop":
				a = app.buyShop.HandleKey(app.world, k)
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
				case panel.BuyShopActionType:
					return app, app.handleBuyShopAction(a)
				default:
					return app, app.send(app.me, a)
				}
			}
		}
	}
	return app, nil
}

// send dispatches an action through the per-player door and returns the
// command that performs it — the caller MUST return it to bubbletea, or the
// action silently never happens (the door closes with no request fired).
// Caller MUST NOT set Player — the send-door stamps identity.
func (app *App) send(who int, a *api.Action) tea.Cmd {
	if app.sent[who] {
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

// poll fetches the latest state + events.
func (app *App) poll() tea.Cmd {
	return func() tea.Msg {
		resp, err := app.client.State(app.GameID)
		return serverDone{resp: resp, err: err}
	}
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

// StartInShop boots straight into the merchant scene for an existing deck
// (used by the -shop flag; normally the game-over transition lands here).
func (app *App) StartInShop(deckID string) {
	app.DeckID = deckID
	app.mode = "shop"
}

// SetBotPace slows the auto-player to one action every n polls (100ms each);
// QA harnesses use it to keep mid-game scenes on screen long enough to frame.
func (app *App) SetBotPace(n int) { app.mover = RandomBot(n) }

// loadShop fetches everything the merchant scene renders.
func (app *App) loadShop() tea.Cmd {
	return func() tea.Msg {
		visit, err := app.client.GetMerchant(app.DeckID)
		contacts, _ := app.client.GetContacts(app.DeckID)
		coins, _ := app.client.GetCoins(app.DeckID)
		collection, _ := app.client.GetCollection(app.DeckID)
		return shopLoadedMsg{visit: visit, contacts: contacts, coins: coins, collection: collection, err: err}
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
	case "open_street_shop":
		return app.loadBuyShop()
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

type buyShopLoadedMsg struct {
	items      []api.ShopItem
	coins      int
	collection map[string]int
	err        error
}

type buyShopResultMsg struct {
	cardKey string
	cost    int
	coins   int
	err     error
}

// loadBuyShop fetches the street shop inventory and switches to it.
func (app *App) loadBuyShop() tea.Cmd {
	return func() tea.Msg {
		items, err := app.client.GetShop(app.DeckID)
		if err != nil {
			return buyShopLoadedMsg{err: err}
		}
		coins, _ := app.client.GetCoins(app.DeckID)
		collection, _ := app.client.GetCollection(app.DeckID)
		return buyShopLoadedMsg{items: items, coins: coins, collection: collection, err: nil}
	}
}

// handleBuyShopAction processes buy shop actions (buy card, exit back to merchant).
func (app *App) handleBuyShopAction(a *api.Action) tea.Cmd {
	actionType := a.Payload["action_type"].(string)
	switch actionType {
	case "buy_card":
		cardKey := a.Payload["card_key"].(string)
		cost, _ := a.Payload["cost"].(int)
		return func() tea.Msg {
			coins, err := app.client.BuyShopCard(app.DeckID, cardKey)
			return buyShopResultMsg{cardKey: cardKey, cost: cost, coins: coins, err: err}
		}
	case "exit_buy_shop":
		app.mode = "shop"
	}
	return nil
}

// sceneHeight returns the layout height with a pre-resize fallback so the
// fullscreen scenes (menu/shop/buyshop) render before the first WindowSizeMsg.
func (app *App) sceneHeight() int {
	if app.layout.H > 0 {
		return app.layout.H
	}
	return 24
}

// View assembles the frame: Header + Place(...) + help + toast.
func (app *App) View() string {
	if app.mode == "menu" {
		return app.menu.View(app.world, app.width, app.sceneHeight())
	}
	if app.mode == "shop" {
		return app.shop.View(app.world, app.width, app.sceneHeight())
	}
	if app.mode == "buyshop" {
		return app.buyShop.View(app.world, app.width, app.sceneHeight())
	}
	if !app.started {
		return "connecting…"
	}
	g := app.world
	header := Header(g, app.events)
	floaters := animStrip(app.events, app.cursor, 0, 0)

	// Panels render at the size each layout site actually gives them — the
	// layout owns geometry, the BodyFn just routes region → leaf.
	body := func(r Region, w, h int) string {
		switch r {
		case YouBoard, EnemyBoard:
			return app.keys.Leaf(0).View(g, w, h) // board draws both sides
		case Log:
			return app.keys.Leaf(1).View(g, w, h)
		case Info:
			return app.keys.Leaf(2).View(g, w, h)
		case Hand:
			return app.keys.Leaf(3).View(g, w, h)
		case Floaters:
			return floaters
		}
		return ""
	}

	mid := app.layout.Place(body, floaters, app.keys)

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
		hand := g.Player[p].Hand
		if len(hand) == 0 {
			return p, &api.Action{Type: "end_turn", Payload: map[string]any{}}
		}
		return p, &api.Action{
			Type: "play_hand",
			Payload: map[string]any{
				"hand_indices": []int{0},
				"hand_order":   cardIDs(hand),
			},
		}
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
		hand := g.Player[p].Hand
		if len(hand) == 0 {
			return p, &api.Action{Type: "end_turn", Payload: map[string]any{}}
		}
		// Play first card (not random; deterministic for testing)
		return p, &api.Action{
			Type: "play_hand",
			Payload: map[string]any{
				"hand_indices": []int{0},
				"hand_order":   cardIDs(hand),
			},
		}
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
		hand := g.Player[p].Hand
		if len(hand) == 0 {
			return p, &api.Action{Type: "end_turn", Payload: map[string]any{}}
		}
		return p, &api.Action{
			Type: "play_hand",
			Payload: map[string]any{
				"hand_indices": []int{0},
				"hand_order":   cardIDs(hand),
			},
		}
	}
}

func cardIDs(cards []api.Card) []string {
	ids := make([]string, len(cards))
	for i, c := range cards {
		ids[i] = c.ID
	}
	return ids
}

// cardFromEvent reconstructs the inspectable card behind a history event.
// The live state wins when the CardID is still findable (truthful duration +
// temp score); otherwise the card key comes from the play payload or a
// display-name reverse lookup. Returns nil for non-card events (scores,
// turn markers).
func cardFromEvent(g *api.GameState, ev api.Event) *api.Card {
	key, _ := ev.Payload["key"].(string)
	if key == "" {
		key = carddb.KeyByName(ev.Detail)
	}
	if key == "" && ev.CardID == "" {
		return nil
	}
	if g != nil && ev.CardID != "" {
		for _, side := range g.Player {
			for i := range side.Board {
				if side.Board[i].ID == ev.CardID {
					c := side.Board[i]
					return &c
				}
			}
			for i := range side.Hand {
				if side.Hand[i].ID == ev.CardID {
					c := side.Hand[i]
					return &c
				}
			}
		}
	}
	return &api.Card{ID: ev.CardID, Key: key}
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