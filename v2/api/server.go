// Package api provides the HTTP layer for the card game.
// It handles requests, delegates to the store and engine, and returns JSON.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/phil/cardgame/v2/game"
	"github.com/phil/cardgame/v2/store"
)

// ErrNotYourTurn is the typed error returned for "wrong player acting"
// race conditions. The HTTP handler maps this to 409 Conflict so clients
// can distinguish it from generic validation errors (400). Internal callers
// should use errors.Is(err, ErrNotYourTurn), not string matching.
var ErrNotYourTurn = game.ErrNotYourTurn

// Server holds the HTTP handlers and their dependencies.
type Server struct {
	Store store.Store
	mux   *http.ServeMux
}

// NewServer creates a Server with routes registered.
func NewServer(st store.Store) *Server {
	s := &Server{Store: st, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("POST /api/players", s.handleCreatePlayer)
	s.mux.HandleFunc("POST /api/games", s.handleCreateGame)
	s.mux.HandleFunc("GET /api/games/{gameID}/state", s.handleGetState)
	s.mux.HandleFunc("GET /api/games/{gameID}/replay", s.handleReplay)
	s.mux.HandleFunc("POST /api/games/{gameID}/action", s.handlePostAction)
	s.mux.HandleFunc("POST /api/games/{gameID}/turn", s.handlePostTurn)
	// Deck-scoped shop & collection
	s.mux.HandleFunc("GET /api/decks/{id}", s.handleGetDeck)
	s.mux.HandleFunc("GET /api/decks/{id}/shop/catalog", s.handleShopCatalog)
	s.mux.HandleFunc("POST /api/decks/{id}/shop/open-pack", s.handleOpenPack)
	s.mux.HandleFunc("POST /api/decks/{id}/shop/sell", s.handleSellCard)
	s.mux.HandleFunc("GET /api/decks/{id}/collection", s.handleGetCollection)
	s.mux.HandleFunc("POST /api/decks/{id}/currency", s.handleAwardCoins)
	s.mux.HandleFunc("GET /api/decks/{id}/currency", s.handleGetCoins)
	s.mux.HandleFunc("POST /api/decks/{id}/deck", s.handleSaveDeck)
	s.mux.HandleFunc("POST /api/quickstart", s.handleQuickstart)
	s.mux.HandleFunc("GET /api/presets", s.handleGetPresets)
	s.mux.HandleFunc("POST /api/quickstart/preset", s.handleQuickstartPreset)
	s.mux.HandleFunc("GET /api/local/decks", s.handleLocalDecks)
	s.mux.HandleFunc("POST /api/quickstart/resume", s.handleQuickstartResume)
	// Street Merchant
	s.mux.HandleFunc("GET /api/decks/{id}/merchant", s.handleGetMerchant)
	s.mux.HandleFunc("POST /api/decks/{id}/merchant/service", s.handleMerchantService)
	s.mux.HandleFunc("GET /api/decks/{id}/contacts", s.handleGetContacts)
	s.mux.HandleFunc("POST /api/decks/{id}/contacts", s.handleBuyContact)
}

// ─── Deck Handlers ───────────────────────────────────────────────────────────

// GET /api/decks/{id} — Returns deck metadata including coins, collection, cards, contacts.
func (s *Server) handleGetDeck(w http.ResponseWriter, r *http.Request) {
	deckID := r.PathValue("id")
	ctx := r.Context()

	deck, err := s.Store.GetDeck(ctx, deckID)
	if err != nil {
		if err.Error() == "deck "+deckID+" not found" || err.Error() == "deck not found" {
			writeError(w, http.StatusNotFound, "deck not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, deck)
}

// POST /api/quickstart - Creates a quick game with default decks.
// No auth, no setup — just creates two players, two decks, starts a game.
// Returns: { game_id: ..., deck_ids: [..., ...], player_ids: [..., ...] }
// quickstartBody is the optional body for POST /api/quickstart.
// enemy defaults to "ai"; deck defaults to a random starter preset.
type quickstartBody struct {
	Enemy string `json:"enemy"` // ai | static (default ai)
	Deck  string `json:"deck"`  // "" | "random" (default) | starter preset id
}

// POST /api/quickstart — create a fresh roguelite run: a new deck for the
// local player (random starter deck unless a preset id is given), a mirror
// bot deck, and an immediate game. Optional body {enemy, deck}.
func (s *Server) handleQuickstart(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var body quickstartBody
	_ = decodeJSON(r, &body) // body optional; a decode failure just means defaults

	enemy := normalizeEnemy(body.Enemy)
	cards, name, err := resolveDeck(body.Deck)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	p1, p2, err := s.localPlayers(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create players: "+err.Error())
		return
	}

	// Player 0's deck carries the run identity (enemy kind, coins, …).
	d1, err := s.Store.CreateDeck(ctx, p1.ID, name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create deck 1: "+err.Error())
		return
	}
	if err := s.Store.SetDeckEnemy(ctx, d1.ID, enemy); err != nil {
		writeError(w, http.StatusInternalServerError, "set deck 1 enemy: "+err.Error())
		return
	}
	if err := s.Store.SaveDeckCards(ctx, d1.ID, cards); err != nil {
		writeError(w, http.StatusInternalServerError, "save deck 1 cards: "+err.Error())
		return
	}

	// Bot deck mirrors the same cards.
	d2, err := s.Store.CreateDeck(ctx, p2.ID, "Bot Deck")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create deck 2: "+err.Error())
		return
	}
	if err := s.Store.SaveDeckCards(ctx, d2.ID, cards); err != nil {
		writeError(w, http.StatusInternalServerError, "save deck 2 cards: "+err.Error())
		return
	}

	deckIDs := [2]string{d1.ID, d2.ID}
	combined := append(deckToKeys(cards), deckToKeys(cards)...)
	gid, err := s.Store.CreateGameWithDeck(ctx, deckIDs, combined)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create game: "+err.Error())
		return
	}
	emitGameStart(ctx, s.Store, gid, combined)

	writeJSON(w, http.StatusCreated, map[string]any{
		"game_id":  gid,
		"deck_ids": []string{d1.ID, d2.ID},
	})
}

// GET /api/local/decks — the runs the local player has started, newest first.
// Each entry is a roguelite run (deck) with its enemy kind and progression.
func (s *Server) handleLocalDecks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	p1, _, err := s.localPlayers(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create player: "+err.Error())
		return
	}
	decks, err := s.Store.GetDecksForPlayer(ctx, p1.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list decks: "+err.Error())
		return
	}
	sort.Slice(decks, func(i, j int) bool {
		if decks[i].UpdatedAt != decks[j].UpdatedAt {
			return decks[i].UpdatedAt > decks[j].UpdatedAt
		}
		return decks[i].CreatedAt > decks[j].CreatedAt
	})

	out := make([]map[string]any, 0, len(decks))
	for _, d := range decks {
		total := 0
		for _, c := range d.Cards {
			total += c
		}
		out = append(out, map[string]any{
			"id":             d.ID,
			"name":           d.Name,
			"enemy":          d.Enemy,
			"coins":          d.Coins,
			"matches_played": d.MatchesPlayed,
			"cards":          total,
			"created_at":     d.CreatedAt,
			"updated_at":     d.UpdatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"decks": out})
}

// POST /api/quickstart/resume — continue a started run: start a new game
// with the run's deck (cards + enemy kind preserved) against a fresh bot deck.
// Body: { "deck_id": "d-..." }
func (s *Server) handleQuickstartResume(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DeckID string `json:"deck_id"`
	}
	if err := decodeJSON(r, &body); err != nil || body.DeckID == "" {
		writeError(w, http.StatusBadRequest, "deck_id required")
		return
	}

	ctx := r.Context()
	p1, p2, err := s.localPlayers(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create players: "+err.Error())
		return
	}

	deck, err := s.Store.GetDeck(ctx, body.DeckID)
	if err != nil || deck.PlayerID != p1.ID {
		writeError(w, http.StatusBadRequest, "unknown deck: "+body.DeckID)
		return
	}
	enemy := deck.Enemy
	if enemy == "" {
		enemy = "ai" // decks created before the enemy column existed
	}

	// Opponent deck: a fresh random starter (resumed games don't mirror).
	oppCards, _, err := resolveDeck("random")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "opponent deck: "+err.Error())
		return
	}
	d2, err := s.Store.CreateDeck(ctx, p2.ID, "Bot Deck")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create bot deck: "+err.Error())
		return
	}
	if err := s.Store.SaveDeckCards(ctx, d2.ID, oppCards); err != nil {
		writeError(w, http.StatusInternalServerError, "save bot deck: "+err.Error())
		return
	}

	deckIDs := [2]string{deck.ID, d2.ID}
	combined := append(deckToKeys(deck.Cards), deckToKeys(oppCards)...)
	gid, err := s.Store.CreateGameWithDeck(ctx, deckIDs, combined)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create game: "+err.Error())
		return
	}
	emitGameStart(ctx, s.Store, gid, combined)

	writeJSON(w, http.StatusCreated, map[string]any{
		"game_id":  gid,
		"deck_ids": []string{deck.ID, d2.ID},
	})
}

// normalizeEnemy maps an enemy selector to a known kind, defaulting to ai.
func normalizeEnemy(e string) string {
	if e == "static" {
		return "static"
	}
	return "ai"
}

// resolveDeck turns a deck selector into card counts + a display name.
// "" or "random" picks a random starter preset; otherwise the selector must
// be a preset id from presetCatalog.
func resolveDeck(sel string) (map[string]int, string, error) {
	rng := game.NewXorShift64(uint64(time.Now().UnixNano()))
	pick := func() PresetDeck {
		return presetCatalog[rng.IntN(len(presetCatalog))]
	}
	if sel == "" || sel == "random" {
		p := pick()
		return p.Cards, p.Name, nil
	}
	for i := range presetCatalog {
		if presetCatalog[i].ID == sel {
			return presetCatalog[i].Cards, presetCatalog[i].Name, nil
		}
	}
	return nil, "", errors.New("unknown deck: " + sel)
}

// localPlayers returns (creating if needed) the two players every
// menu-driven flow uses: the local human and the bot.
func (s *Server) localPlayers(ctx context.Context) (*store.Player, *store.Player, error) {
	p1, err := s.Store.GetOrCreatePlayer(ctx, "quickstart_p1", "pass")
	if err != nil {
		return nil, nil, err
	}
	p2, err := s.Store.GetOrCreatePlayer(ctx, "quickstart_p2", "pass")
	if err != nil {
		return nil, nil, err
	}
	return p1, p2, nil
}

// deckToKeys expands a card map into one key per copy (the game deck pool).
func deckToKeys(cards map[string]int) []string {
	var out []string
	for k, c := range cards {
		for i := 0; i < c; i++ {
			out = append(out, k)
		}
	}
	return out
}

// emitGameStart appends the game_start seed event every new game needs.
func emitGameStart(ctx context.Context, st store.Store, gid string, combinedDeck []string) {
	seed := game.SeedFromString(gid)
	startEvent := game.Event{
		Seq:    0,
		Type:   game.EventGameStart,
		Player: -1,
		Detail: "game started",
		Payload: map[string]any{
			"shuffle_seed": strconv.FormatInt(seed, 10),
			"deck":         combinedDeck,
		},
	}
	if err := st.AppendEvent(ctx, gid, startEvent); err != nil {
		log.Printf("AppendEvent: %v", err)
	}
}

// ─── Street Merchant Handlers ─────────────────────────────────────────────────

// GET /api/decks/{id}/merchant — Generate or get current merchant visit
func (s *Server) handleGetMerchant(w http.ResponseWriter, r *http.Request) {
	deckID := r.PathValue("id")
	ctx := r.Context()

	visit, err := s.Store.GetMerchantVisit(ctx, deckID)
	if err != nil {
		if err.Error() == "deck "+deckID+" not found" || err.Error() == "deck not found" {
			writeError(w, http.StatusNotFound, "deck not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, visit)
}

// POST /api/decks/{id}/merchant/service — Execute a merchant service
// Body: { "service_index": 0 }
func (s *Server) handleMerchantService(w http.ResponseWriter, r *http.Request) {
	deckID := r.PathValue("id")
	ctx := r.Context()

	var body struct {
		ServiceIndex int `json:"service_index"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "service_index required")
		return
	}

	visit, result, err := s.Store.ExecuteMerchantService(ctx, deckID, body.ServiceIndex)
	if err != nil {
		if err.Error() == "deck "+deckID+" not found" || err.Error() == "deck not found" {
			writeError(w, http.StatusNotFound, "deck not found")
			return
		}
		if err.Error() == "no active merchant visit" {
			writeError(w, http.StatusBadRequest, "no active merchant visit")
			return
		}
		if err.Error() == "invalid service index" {
			writeError(w, http.StatusBadRequest, "invalid service index")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"visit":  visit,
		"result": result,
	})
}

// GET /api/decks/{id}/contacts — List purchased contacts
func (s *Server) handleGetContacts(w http.ResponseWriter, r *http.Request) {
	deckID := r.PathValue("id")
	ctx := r.Context()

	contacts, err := s.Store.GetContacts(ctx, deckID)
	if err != nil {
		if err.Error() == "deck "+deckID+" not found" || err.Error() == "deck not found" {
			writeError(w, http.StatusNotFound, "deck not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"contacts": contacts})
}

// POST /api/decks/{id}/contacts — Buy a contact
// Body: { "contact_id": "contact_fence" }
func (s *Server) handleBuyContact(w http.ResponseWriter, r *http.Request) {
	deckID := r.PathValue("id")
	ctx := r.Context()

	var body struct {
		ContactID string `json:"contact_id"`
	}
	if err := decodeJSON(r, &body); err != nil || body.ContactID == "" {
		writeError(w, http.StatusBadRequest, "contact_id required")
		return
	}

	err := s.Store.BuyContact(ctx, deckID, body.ContactID)
	if err != nil {
		if err.Error() == "deck "+deckID+" not found" || err.Error() == "deck not found" {
			writeError(w, http.StatusNotFound, "deck not found")
			return
		}
		if err.Error() == "contact already owned" {
			writeError(w, http.StatusBadRequest, "contact already owned")
			return
		}
		if err.Error() == "unknown contact: "+body.ContactID {
			writeError(w, http.StatusBadRequest, "unknown contact")
			return
		}
		if err.Error() == "prerequisite not met: "+body.ContactID {
			writeError(w, http.StatusBadRequest, "prerequisite not met")
			return
		}
		if err.Error() == "not enough coins: need" {
			writeError(w, 402, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	contacts, _ := s.Store.GetContacts(ctx, deckID)
	writeJSON(w, http.StatusOK, map[string]any{"contacts": contacts})
}

// ─── Helpers (shared across handlers) ──────────────────────────────────────────

// loadState replays the event log for a game and returns the resulting state.
// Used by every handler that needs current state — keeps the replay logic in
// one place and lets handlers focus on what they need from the state.
func loadState(ctx context.Context, st store.Store, gameID string) (*game.GameState, *store.GameMeta, []game.Event, error) {
	g, err := st.GetGame(ctx, gameID)
	if err != nil {
		return nil, nil, nil, err
	}
	events, err := st.GetEvents(ctx, gameID)
	if err != nil {
		return nil, nil, nil, err
	}

	// Derive shuffle seed from the first event (game_start) for deterministic replay.
	// The seed is stored in the event's Payload as "shuffle_seed" (string to preserve int64 precision).
	var seed int64
	if len(events) > 0 && events[0].Type == game.EventGameStart {
		if payload, ok := events[0].Payload.(map[string]any); ok {
			if s, ok := payload["shuffle_seed"].(string); ok {
				seed, _ = strconv.ParseInt(s, 10, 64)
			}
		}
	}

	var initial *game.GameState
	deckKeys := game.DeckFromStart(events, g.DeckKeys)
	if len(deckKeys) > 0 {
		initial = game.NewGameWithDeck(deckKeys, seed)
	} else {
		initial = game.NewGame()
	}
	animEvents := game.ProcessAll(initial, events)
	return initial, g, animEvents, nil
}

// actionResponse is the JSON shape returned by handleGetState, handleReplay,
// and handlePostAction. Defined once so the three handlers don't drift.
type actionResponse struct {
	State  *game.GameState `json:"state"`
	Events []game.Event    `json:"events"`
	Seq    int             `json:"seq"`
}

// ─── Handlers ─────────────────────────────────────────────────────────────────

// POST /api/players
// Body: { "username": "...", "password": "..." }
func (s *Server) handleCreatePlayer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Username == "" {
		writeError(w, http.StatusBadRequest, "username and password required")
		return
	}

	p, err := s.Store.GetOrCreatePlayer(r.Context(), body.Username, body.Password)
	if err == store.ErrWrongPassword {
		writeError(w, http.StatusUnauthorized, "wrong password")
		return
	}
	if err != nil {
		log.Printf("GetOrCreatePlayer: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"player_id": p.ID,
		"username":  p.Username,
	})
}

// POST /api/games
// Body: { "deck_ids": ["deck1", "deck2"] }
func (s *Server) handleCreateGame(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DeckIDs []string `json:"deck_ids"`
	}
	if err := decodeJSON(r, &body); err != nil || len(body.DeckIDs) < 2 {
		writeError(w, http.StatusBadRequest, "deck_ids must have 2 entries")
		return
	}

	deckIDs := [2]string{body.DeckIDs[0], body.DeckIDs[1]}

	// Load each deck's card list
	var combinedDeck []string
	for _, did := range deckIDs {
		deck, err := s.Store.GetDeck(r.Context(), did)
		if err != nil {
			log.Printf("GetDeck: %v", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		for cardKey, count := range deck.Cards {
			for i := 0; i < count; i++ {
				combinedDeck = append(combinedDeck, cardKey)
			}
		}
	}

	// If no cards in collection, fall back to default
	if len(combinedDeck) == 0 {
		combinedDeck = game.DefaultDeck
	}

	// Create game with combined deck
	gid, err := s.Store.CreateGameWithDeck(r.Context(), deckIDs, combinedDeck)
	if err != nil {
		log.Printf("CreateGame: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Derive shuffle seed from game ID for deterministic replay
	seed := game.SeedFromString(gid)

	// Emit game_start event with shuffle seed in payload.
	// Store as a string so the full int64 precision survives JSON
	// round-trips (a float64 only has 53 bits of mantissa, so any seed
	// outside 2^53 becomes lossy). loadState and the Store.ApplyAction
	// paths both parse this as a string — keeping both replay paths
	// in sync is critical, otherwise the runner's State view can claim
	// the game is still in `planning` while ApplyAction already sees it
	// as `game_over` (they'd be running off different deck shuffles).
	startEvent := game.Event{
		Seq:    0,
		Type:   game.EventGameStart,
		Player: -1,
		Detail: "game started",
		Payload: map[string]any{
			"shuffle_seed": strconv.FormatInt(seed, 10),
			"deck":         combinedDeck,
		},
	}
	if err := s.Store.AppendEvent(r.Context(), gid, startEvent); err != nil {
		log.Printf("AppendEvent: %v", err)
	}

	writeJSON(w, http.StatusCreated, map[string]string{"game_id": gid})
}

// GET /api/games/{gameID}/state
// Returns the full current game state, derived by replaying the event log.
func (s *Server) handleGetState(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("gameID")

	events, err := s.Store.GetEvents(r.Context(), gameID)
	if err != nil {
		log.Printf("GetEvents: %v", err)
		writeError(w, http.StatusNotFound, "game not found")
		return
	}

	initial, _, animEvents, err := loadState(r.Context(), s.Store, gameID)
	if err != nil {
		log.Printf("loadState: %v", err)
		writeError(w, http.StatusNotFound, "game not found")
		return
	}

	writeJSON(w, http.StatusOK, actionResponse{
		State:  initial,
		Events: animEvents,
		Seq:    len(events),
	})
}

// GET /api/games/{gameID}/replay?from=N
// Returns events since seq N. Used by the UI to catch up on animations.
//
// The "from" parameter means the caller's client already has events up to
// seq < from; we return only events with seq >= from so the client can
// replay them locally. State is the current state (which is the same
// state for the client after they apply the new events).
func (s *Server) handleReplay(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("gameID")

	from := 0
	if s := r.URL.Query().Get("from"); s != "" {
		from, _ = strconv.Atoi(s)
	}

	events, err := s.Store.GetEvents(r.Context(), gameID)
	if err != nil {
		log.Printf("GetEvents: %v", err)
		writeError(w, http.StatusNotFound, "game not found")
		return
	}

	// Filter to events the client hasn't seen yet. The client already has
	// the state at `from`, so we just give them the deltas.
	newEvents := make([]game.Event, 0, len(events)-from)
	for _, ev := range events {
		if ev.Seq >= from {
			newEvents = append(newEvents, ev)
		}
	}

	// Replay the new events onto a fresh state to get their animation events.
	// The state we return is the CURRENT state (after all events) — the client
	// can derive intermediate states itself if it needs to.
	initial, _, _, err := loadState(r.Context(), s.Store, gameID)
	if err != nil {
		log.Printf("loadState: %v", err)
		writeError(w, http.StatusNotFound, "game not found")
		return
	}

	// The "events" field is the list of new events the client needs to
	// animate. We don't pre-animate server-side because the client may have
	// its own animation pipeline.
	writeJSON(w, http.StatusOK, actionResponse{
		State:  initial,
		Events: newEvents,
		Seq:    len(events),
	})
}

// POST /api/games/{gameID}/action
// Body: { "player": 0, "type": "play_hand", "payload": { "hand_indices": [0,1] } }
// Validates, appends to log, processes.
func (s *Server) handlePostAction(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("gameID")

	var body struct {
		Player int `json:"player"`
		// play_hand (main loop: 2-event model — only game_start + play_hand posted)
		Type    string                 `json:"type"`
		Payload map[string]interface{} `json:"payload"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}

	// Map API event types to engine event types. The main game loop has exactly
	// TWO user-posted events: game_start (via quickstart) and play_hand (which
	// carries optional discards, held-card reorder, and played cards in order).
	// end_turn is implicit (empty hand_indices = pass); discards ride in the
	// same play_hand event. The legacy end_turn/discard types are NOT accepted
	// here — the testharness runner translates them to play_hand (see
	// testharness/runner.go).
	eventType := game.EventPlayHand
	if body.Type != "play_hand" {
		writeError(w, http.StatusBadRequest, "unknown event type: "+body.Type+" (main loop uses only play_hand; pass = empty hand_indices)")
		return
	}

	// Validate payload per event type
	indicesRaw, ok := body.Payload["hand_indices"].([]interface{})
	if !ok {
		writeError(w, http.StatusBadRequest, "missing or invalid hand_indices")
		return
	}
	// Empty hand_indices is a VALID pass — play_hand alone signals end of
	// turn (2-input model: game_start / play_hand).
	if len(indicesRaw) > 5 {
		writeError(w, http.StatusBadRequest, "too many cards selected (max 5)")
		return
	}
	// Optional discard_indices — indices into the pre-reorder hand, max 5.
	if discRaw, ok := body.Payload["discard_indices"].([]interface{}); ok && len(discRaw) > 5 {
		writeError(w, http.StatusBadRequest, "too many discards (max 5)")
		return
	}

	// Build event directly (GameEvent types match API types 1:1)
	ev := game.Event{
		Type:    eventType,
		Player:  body.Player,
		Detail:  body.Type,
		Payload: body.Payload,
	}

	// ApplyAction handles validation, locking, append atomically
	initial, animEvents, err := s.Store.ApplyAction(r.Context(), gameID, ev)
	if err != nil {
		if errors.Is(err, ErrNotYourTurn) {
			writeError(w, http.StatusConflict, err.Error())
		} else if errors.Is(err, game.ErrGameOver) {
			// Game is already finished — same status class as NotYourTurn
			// (409 Conflict), since both are "you can't do this now" rather
			// than "we crashed." 500 here would mislead the runner into
			// thinking the server failed.
			writeError(w, http.StatusConflict, err.Error())
		} else if err.Error() == "game not found" || err.Error() == "game "+gameID+" not found" {
			writeError(w, http.StatusNotFound, "game not found")
		} else {
			log.Printf("ApplyAction: %v", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	// Persist any game_over events from animation events to the event log
	for _, ae := range animEvents {
		if ae.Type == game.EventGameOver {
			if err := s.Store.AppendEvent(r.Context(), gameID, ae); err != nil {
				log.Printf("AppendEvent game_over: %v", err)
			}
		}
	}

	// Re-fetch note: replay derives Phase inline (handleTurnEnd sets
	// PhaseGameOver), so initial.Phase below is already final — no
	// separate derived-state pass needed.

	// Game over side effects.
	if initial.Phase == game.PhaseGameOver {
		if err := s.Store.SetStatus(r.Context(), gameID, "finished"); err != nil {
			log.Printf("SetStatus: %v", err)
		}
		// Get game metadata to find winner's deck ID
		g, err := s.Store.GetGame(r.Context(), gameID)
		if err == nil && initial.Winner >= 0 && initial.Winner < len(g.DeckIDs) {
			if err := s.Store.AwardDeckCoins(r.Context(), g.DeckIDs[initial.Winner], 10); err != nil {
				log.Printf("AwardDeckCoins: %v", err)
			}
		}
	}

	writeJSON(w, http.StatusOK, actionResponse{
		State:  initial,
		Events: animEvents,
		Seq:    len(animEvents), // approximate, the actual seq is in the event
	})
}

// ─── Preset Decks ────────────────────────────────────────────────────────────────

// PresetDeck is a named starter deck configuration.
type PresetDeck struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Cards       map[string]int `json:"cards"`
}

// presetCatalog is the static list of starter decks players can choose from.
var presetCatalog = []PresetDeck{
	{
		ID:          "starter_balanced",
		Name:        "Balanced Starter",
		Description: "A mix of offense and economy — good for learning",
		Cards: map[string]int{
			"farmer": 10, "knight": 8, "gardener": 2, "veteran": 2,
			"coach": 2, "red_ally": 2, "salvager": 2,
		},
	},
	{
		ID:          "starter_aggro",
		Name:        "Aggro Rush",
		Description: "Fast damage, low durability — end games quickly",
		Cards: map[string]int{
			"knight": 12, "veteran": 4, "coach": 3, "red_ally": 3,
		},
	},
	{
		ID:          "starter_economy",
		Name:        "Economy Engine",
		Description: "Ramp into big turns — slow start, strong finish",
		Cards: map[string]int{
			"farmer": 14, "gardener": 4, "coach": 3, "salvager": 3, "veteran": 2,
		},
	},
	{
		ID:          "starter_modifiers",
		Name:        "Modifier Toolbox",
		Description: "Flexible tricks — copy, reroll, delete, boost",
		Cards: map[string]int{
			"knight": 8, "farmer": 6, "mod_plus1": 3, "mod_delete": 2,
			"mod_copy": 2, "mod_reroll": 2,
		},
	},
}

// POST /api/games/{gameID}/turn — Execute a partition-based turn action.
// Payload: { player: int, payload: { partition: { discard, play, reorder }, exec_order? } }
// The partition uses static indices from the turn-start hand. Exec order defaults to ["discard","reorder","play"].
func (s *Server) handlePostTurn(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("gameID")

	var body struct {
		Player int `json:"player"`
		Payload struct {
			Partition game.TurnPartition `json:"partition"`
			ExecOrder []string           `json:"exec_order,omitempty"`
		} `json:"payload"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}

	// Default exec order
	execOrder := body.Payload.ExecOrder
	if len(execOrder) == 0 {
		execOrder = []string{"discard", "reorder", "play"}
	}

	// Validate exec_order
	if err := game.ValidateExecOrder(execOrder); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Validate partition (basic structural validation)
	if err := game.ValidatePartitionStatic(body.Payload.Partition); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	exec := game.TurnExecution{
		Partition:      body.Payload.Partition,
		ExecOrder:      execOrder,
		NewDrawsAppend: true,
	}

	// ApplyTurn handles validation, locking, append atomically
	initial, animEvents, err := s.Store.ApplyTurn(r.Context(), gameID, body.Player, exec)
	if err != nil {
		if errors.Is(err, ErrNotYourTurn) {
			writeError(w, http.StatusConflict, err.Error())
		} else if errors.Is(err, game.ErrGameOver) {
			writeError(w, http.StatusConflict, err.Error())
		} else if err.Error() == "game not found" || err.Error() == "game "+gameID+" not found" {
			writeError(w, http.StatusNotFound, "game not found")
		} else {
			log.Printf("ApplyTurn: %v", err)
			writeError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	// Persist any game_over events from animation events to the event log
	for _, ae := range animEvents {
		if ae.Type == game.EventGameOver {
			if err := s.Store.AppendEvent(r.Context(), gameID, ae); err != nil {
				log.Printf("AppendEvent game_over: %v", err)
			}
		}
	}

	// Game over side effects
	if initial.Phase == game.PhaseGameOver {
		if err := s.Store.SetStatus(r.Context(), gameID, "finished"); err != nil {
			log.Printf("SetStatus: %v", err)
		}
		g, err := s.Store.GetGame(r.Context(), gameID)
		if err == nil && initial.Winner >= 0 && initial.Winner < len(g.DeckIDs) {
			if err := s.Store.AwardDeckCoins(r.Context(), g.DeckIDs[initial.Winner], 10); err != nil {
				log.Printf("AwardDeckCoins: %v", err)
			}
		}
	}

	writeJSON(w, http.StatusOK, actionResponse{
		State:  initial,
		Events: animEvents,
		Seq:    len(animEvents),
	})
}

// GET /api/presets — Returns the list of available starter deck presets.
func (s *Server) handleGetPresets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"presets": presetCatalog})
}

// POST /api/quickstart/preset — Creates a quick game using the chosen preset for player 0.
// Body: { "preset_id": "starter_balanced" }
// Returns: { "game_id": "...", "deck_ids": [..., ...] }
func (s *Server) handleQuickstartPreset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PresetID string `json:"preset_id"`
	}
	if err := decodeJSON(r, &body); err != nil || body.PresetID == "" {
		writeError(w, http.StatusBadRequest, "preset_id required")
		return
	}

	// Find the preset
	var preset *PresetDeck
	for i := range presetCatalog {
		if presetCatalog[i].ID == body.PresetID {
			preset = &presetCatalog[i]
			break
		}
	}
	if preset == nil {
		writeError(w, http.StatusBadRequest, "unknown preset: "+body.PresetID)
		return
	}

	ctx := r.Context()

	// Create two players
	p1, err := s.Store.GetOrCreatePlayer(ctx, "quickstart_p1", "pass")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create player 1: "+err.Error())
		return
	}
	p2, err := s.Store.GetOrCreatePlayer(ctx, "quickstart_p2", "pass")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create player 2: "+err.Error())
		return
	}

	// Create deck for player 0 from preset
	d1, err := s.Store.CreateDeck(ctx, p1.ID, preset.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create deck 1: "+err.Error())
		return
	}
	if err := s.Store.SaveDeckCards(ctx, d1.ID, preset.Cards); err != nil {
		writeError(w, http.StatusInternalServerError, "save deck 1 cards: "+err.Error())
		return
	}

	// Create deck for player 1 (default balanced)
	d2, err := s.Store.CreateDeck(ctx, p2.ID, "Quickstart Deck 2")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create deck 2: "+err.Error())
		return
	}
	defaultCards := map[string]int{"farmer": 10, "knight": 10, "gardener": 2, "veteran": 2, "coach": 2, "red_ally": 2, "salvager": 2}
	if err := s.Store.SaveDeckCards(ctx, d2.ID, defaultCards); err != nil {
		writeError(w, http.StatusInternalServerError, "save deck 2 cards: "+err.Error())
		return
	}

	// Combine decks into game deck (use known card maps, avoid re-fetch)
	deckIDs := [2]string{d1.ID, d2.ID}
	var combinedDeck []string
	for cardKey, count := range preset.Cards {
		for i := 0; i < count; i++ {
			combinedDeck = append(combinedDeck, cardKey)
		}
	}
	for cardKey, count := range defaultCards {
		for i := 0; i < count; i++ {
			combinedDeck = append(combinedDeck, cardKey)
		}
	}

	// Create game
	gid, err := s.Store.CreateGameWithDeck(ctx, deckIDs, combinedDeck)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "create game: "+err.Error())
		return
	}

	// Emit game_start event
	seed := game.SeedFromString(gid)
	startEvent := game.Event{
		Seq:    0,
		Type:   game.EventGameStart,
		Player: -1,
		Detail: "game started",
		Payload: map[string]any{
			"shuffle_seed": strconv.FormatInt(seed, 10),
			"deck":         combinedDeck,
		},
	}
	if err := s.Store.AppendEvent(ctx, gid, startEvent); err != nil {
		log.Printf("AppendEvent: %v", err)
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"game_id":  gid,
		"deck_ids": []string{d1.ID, d2.ID},
	})
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func decodeJSON(r *http.Request, v interface{}) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// ─── Deck-scoped Shop Handlers ───────────────────────────────────────────────────

// GET /api/decks/{id}/shop/catalog - Returns available pack types
func (s *Server) handleShopCatalog(w http.ResponseWriter, r *http.Request) {
	catalog, err := s.Store.GetPackCatalog(r.Context())
	if err != nil {
		log.Printf("GetPackCatalog: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"packs": catalog})
}

// POST /api/decks/{id}/shop/open-pack - Body: { "pack_type": "basic" }
func (s *Server) handleOpenPack(w http.ResponseWriter, r *http.Request) {
	deckID := r.PathValue("id")
	var body struct {
		PackType string `json:"pack_type"`
	}
	if err := decodeJSON(r, &body); err != nil || body.PackType == "" {
		writeError(w, http.StatusBadRequest, "pack_type required")
		return
	}

	cards, err := s.Store.OpenPack(r.Context(), deckID, body.PackType)
	if err != nil {
		log.Printf("OpenPack: %v", err)
		errMsg := err.Error()
		if strings.Contains(errMsg, "not enough coins") {
			writeError(w, 402, errMsg)
			return
		}
		if strings.Contains(errMsg, "unknown pack type") {
			writeError(w, http.StatusBadRequest, errMsg)
			return
		}
		if strings.Contains(errMsg, "not found") {
			writeError(w, http.StatusNotFound, errMsg)
			return
		}
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	coins, _ := s.Store.GetDeckCoins(r.Context(), deckID)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"cards":           cards,
		"coins_remaining": coins,
	})
}

// POST /api/decks/{id}/shop/sell - Body: { "card_key": "farmer" }
func (s *Server) handleSellCard(w http.ResponseWriter, r *http.Request) {
	deckID := r.PathValue("id")
	var body struct {
		CardKey string `json:"card_key"`
	}
	if err := decodeJSON(r, &body); err != nil || body.CardKey == "" {
		writeError(w, http.StatusBadRequest, "card_key required")
		return
	}

	coinsEarned, err := s.Store.SellCard(r.Context(), deckID, body.CardKey)
	if err != nil {
		log.Printf("SellCard: %v", err)
		errMsg := err.Error()
		if strings.Contains(errMsg, "does not have card") || strings.Contains(errMsg, "has no cards") {
			writeError(w, http.StatusBadRequest, errMsg)
			return
		}
		if strings.Contains(errMsg, "not found") {
			writeError(w, http.StatusNotFound, errMsg)
			return
		}
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	coins, _ := s.Store.GetDeckCoins(r.Context(), deckID)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"coins_earned":    coinsEarned,
		"coins_remaining": coins,
	})
}

// GET /api/decks/{id}/collection - Returns deck's card collection
func (s *Server) handleGetCollection(w http.ResponseWriter, r *http.Request) {
	deckID := r.PathValue("id")
	cards, err := s.Store.GetDeckCollection(r.Context(), deckID)
	if err != nil {
		log.Printf("GetDeckCollection: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"cards": cards})
}

// GET /api/decks/{id}/currency - Returns deck's coin balance
func (s *Server) handleGetCoins(w http.ResponseWriter, r *http.Request) {
	deckID := r.PathValue("id")
	coins, err := s.Store.GetDeckCoins(r.Context(), deckID)
	if err != nil {
		log.Printf("GetDeckCoins: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"coins": coins})
}

// POST /api/decks/{id}/currency - Body: { "amount": 5 }
func (s *Server) handleAwardCoins(w http.ResponseWriter, r *http.Request) {
	deckID := r.PathValue("id")
	var body struct {
		Amount int `json:"amount"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "amount required")
		return
	}

	if err := s.Store.AwardDeckCoins(r.Context(), deckID, body.Amount); err != nil {
		log.Printf("AwardDeckCoins: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	coins, _ := s.Store.GetDeckCoins(r.Context(), deckID)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"coins": coins,
		"ok":    true,
	})
}

// POST /api/decks/{id}/deck - Body: { "cards": { "farmer": 10, "knight": 5 } }
func (s *Server) handleSaveDeck(w http.ResponseWriter, r *http.Request) {
	deckID := r.PathValue("id")
	var body struct {
		Cards map[string]int `json:"cards"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Cards == nil {
		writeError(w, http.StatusBadRequest, "cards map required")
		return
	}

	// Convert to store.Deck type
	deck := make(store.Deck, len(body.Cards))
	for k, v := range body.Cards {
		deck[k] = v
	}

	if err := s.Store.SaveDeckCards(r.Context(), deckID, deck); err != nil {
		log.Printf("SaveDeckCards: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}
