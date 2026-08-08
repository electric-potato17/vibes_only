// Package api provides the HTTP layer for the card game.
// It handles requests, delegates to the store and engine, and returns JSON.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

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
	s.mux.HandleFunc("GET /api/players/{id}/cards", s.handleGetPlayerCards)
	s.mux.HandleFunc("GET /api/players/{id}/coins", s.handleGetCoins)
	s.mux.HandleFunc("POST /api/shop/buy", s.handleBuyCard)
	s.mux.HandleFunc("GET /api/shop", s.handleShop)
	// New shop endpoints
	s.mux.HandleFunc("GET /api/shop/catalog", s.handleShopCatalog)
	s.mux.HandleFunc("POST /api/shop/open-pack", s.handleOpenPack)
	s.mux.HandleFunc("POST /api/shop/sell", s.handleSellCard)
	s.mux.HandleFunc("GET /api/players/{id}/collection", s.handleGetCollection)
	s.mux.HandleFunc("POST /api/players/{id}/deck", s.handleSaveDeck)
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
	if len(g.DeckKeys) > 0 {
		initial = game.NewGameWithDeck(g.DeckKeys, seed)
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

// payloadInt safely extracts an integer from an event payload (which JSON-
// unmarshals into map[string]any as float64). Returns def if the key is
// missing or not a number.
func payloadInt(payload interface{}, key string, def int) int {
	m, ok := payload.(map[string]interface{})
	if !ok {
		return def
	}
	v, ok := m[key]
	if !ok {
		return def
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return def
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
// Body: { "player_ids": ["p1", "p2"] }
func (s *Server) handleCreateGame(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PlayerIDs []string `json:"player_ids"`
	}
	if err := decodeJSON(r, &body); err != nil || len(body.PlayerIDs) < 2 {
		writeError(w, http.StatusBadRequest, "player_ids must have 2 entries")
		return
	}

	playerIDs := [2]string{body.PlayerIDs[0], body.PlayerIDs[1]}

	// Load each player's deck from their collection
	var combinedDeck []string
	for _, pid := range playerIDs {
		deck, err := s.Store.GetDeck(r.Context(), pid)
		if err != nil {
			log.Printf("GetDeck: %v", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		for cardKey, count := range deck {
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
	gid, err := s.Store.CreateGameWithDeck(r.Context(), playerIDs, combinedDeck)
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
// Body: { "player": 0, "type": "play_card", "payload": { "hand_index": 2 } }
// Converts user action to events, validates, appends to log, processes.
func (s *Server) handlePostAction(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("gameID")

	var body struct {
		Player  int                    `json:"player"`
		Type    string                 `json:"type"`
		Payload map[string]interface{} `json:"payload"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}

	actionType := game.UserActionType(body.Type)
	switch actionType {
	case game.UserActionPlayCard, game.UserActionEndTurn, game.UserActionDiscardHandCard:
		// valid
	default:
		writeError(w, http.StatusBadRequest, "unknown action type: "+body.Type)
		return
	}

	// Safe payload extraction — returns 400 instead of panicking on missing
	// or wrong-type values (the previous code did `body.Payload[k].(float64)`
	// which would crash the handler on bad input).
	handIdx := payloadInt(body.Payload, "hand_index", -1)
	if actionType != game.UserActionEndTurn && handIdx < 0 {
		writeError(w, http.StatusBadRequest, "missing or invalid hand_index")
		return
	}

	userAction := game.UserAction{
		Player:  body.Player,
		Type:    actionType,
		Payload: body.Payload,
	}

	// Use the new ApplyAction method which handles locking, validation, and append atomically
	initial, animEvents, err := s.Store.ApplyAction(r.Context(), gameID, userAction)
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

	// Game over side effects.
	if initial.Phase == game.PhaseGameOver {
		if err := s.Store.SetStatus(r.Context(), gameID, "finished"); err != nil {
			log.Printf("SetStatus: %v", err)
		}
		// Get game metadata to find winner's player ID
		g, err := s.Store.GetGame(r.Context(), gameID)
		if err == nil && initial.Winner >= 0 && initial.Winner < len(g.PlayerIDs) {
			if err := s.Store.AwardCoins(r.Context(), g.PlayerIDs[initial.Winner], 10); err != nil {
				log.Printf("AwardCoins: %v", err)
			}
		}
	}

	writeJSON(w, http.StatusOK, actionResponse{
		State:  initial,
		Events: animEvents,
		Seq:    len(animEvents), // approximate, the actual seq is in the event
	})
}

// userActionToEvent converts a validated user action into the engine event
// that records it. The seq is filled in by the store on append. Returns
// nil for an unsupported action type — callers should already have
// validated the type.
func userActionToEvent(t game.UserActionType, player, handIdx int) *game.Event {
	switch t {
	case game.UserActionPlayCard:
		return &game.Event{
			Type:    game.EventBeforeCardPlayed,
			Player:  player,
			Detail:  "play_card",
			Payload: map[string]any{"hand_index": handIdx},
		}
	case game.UserActionEndTurn:
		return &game.Event{
			Type:   game.EventTurnEnd,
			Player: player,
			Detail: "end_turn",
		}
	case game.UserActionDiscardHandCard:
		return &game.Event{
			Type:    game.EventBeforeDiscard,
			Player:  player,
			Detail:  "discard",
			Payload: map[string]any{"hand_index": handIdx},
		}
	}
	return nil
}

// ─── Player Cards ──────────────────────────────────────────────────

// GET /api/players/{id}/cards
func (s *Server) handleGetPlayerCards(w http.ResponseWriter, r *http.Request) {
	playerID := r.PathValue("id")

	cards, err := s.Store.GetPlayerCards(r.Context(), playerID)
	if err != nil {
		log.Printf("GetPlayerCards: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"cards": cards,
	})
}

// ─── Player Currency ────────────────────────────────────────────────

// GET /api/players/{id}/coins
func (s *Server) handleGetCoins(w http.ResponseWriter, r *http.Request) {
	playerID := r.PathValue("id")

	coins, err := s.Store.GetCoins(r.Context(), playerID)
	if err != nil {
		log.Printf("GetCoins: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"coins": coins,
	})
}

// ─── Shop ────────────────────────────────────────────────────────────

// GET /api/shop
// Returns the list of available cards and their prices.
func (s *Server) handleShop(w http.ResponseWriter, r *http.Request) {
	shop := []map[string]interface{}{
		{"key": "farmer", "name": "Farmer", "price": 5},
		{"key": "knight", "name": "Knight", "price": 8},
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": shop})
}

// POST /api/shop/buy
// Body: { "player_id": "...", "card_key": "farmer" }
func (s *Server) handleBuyCard(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PlayerID string `json:"player_id"`
		CardKey  string `json:"card_key"`
	}
	if err := decodeJSON(r, &body); err != nil || body.PlayerID == "" || body.CardKey == "" {
		writeError(w, http.StatusBadRequest, "player_id and card_key required")
		return
	}

	// Look up the card price from the shop
	price := cardPrice(body.CardKey)
	if price < 0 {
		writeError(w, http.StatusBadRequest, "unknown card: "+body.CardKey)
		return
	}

	// Check balance
	coins, err := s.Store.GetCoins(r.Context(), body.PlayerID)
	if err != nil {
		log.Printf("GetCoins: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if coins < price {
		writeError(w, 402, "not enough coins")
		return
	}

	// Deduct coins
	if err := s.Store.AwardCoins(r.Context(), body.PlayerID, -price); err != nil {
		log.Printf("AwardCoins: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Add card to collection
	cards, err := s.Store.GetPlayerCards(r.Context(), body.PlayerID)
	if err != nil {
		// Rollback coins on failure
		_ = s.Store.AwardCoins(r.Context(), body.PlayerID, price)
		log.Printf("GetPlayerCards: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	cards[body.CardKey]++
	if err := s.Store.SavePlayerCards(r.Context(), body.PlayerID, cards); err != nil {
		// Rollback coins on failure
		_ = s.Store.AwardCoins(r.Context(), body.PlayerID, price)
		log.Printf("SavePlayerCards: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":       true,
		"card_key": body.CardKey,
		"price":    price,
		"coins":    coins - price,
	})
}

func cardPrice(key string) int {
	switch key {
	case "farmer":
		return 5
	case "knight":
		return 8
	default:
		return -1
	}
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

// ─── Shop ────────────────────────────────────────────────────────────────

// GET /api/shop/catalog - Returns available pack types
func (s *Server) handleShopCatalog(w http.ResponseWriter, r *http.Request) {
	catalog, err := s.Store.GetPackCatalog(r.Context())
	if err != nil {
		log.Printf("GetPackCatalog: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"packs": catalog})
}

// POST /api/shop/open-pack - Body: { "player_id": "...", "pack_type": "basic" }
func (s *Server) handleOpenPack(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PlayerID string `json:"player_id"`
		PackType string `json:"pack_type"`
	}
	if err := decodeJSON(r, &body); err != nil || body.PlayerID == "" || body.PackType == "" {
		writeError(w, http.StatusBadRequest, "player_id and pack_type required")
		return
	}

	cards, err := s.Store.OpenPack(r.Context(), body.PlayerID, body.PackType)
	if err != nil {
		log.Printf("OpenPack: %v", err)
		// Check for specific errors
		errMsg := err.Error()
		if strings.Contains(errMsg, "not enough coins") {
			writeError(w, 402, errMsg)
			return
		}
		if strings.Contains(errMsg, "unknown pack type") {
			writeError(w, http.StatusBadRequest, errMsg)
			return
		}
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	coins, _ := s.Store.GetCoins(r.Context(), body.PlayerID)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"cards":         cards,
		"coins_remaining": coins,
	})
}

// POST /api/shop/sell - Body: { "player_id": "...", "card_key": "farmer" }
func (s *Server) handleSellCard(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PlayerID string `json:"player_id"`
		CardKey  string `json:"card_key"`
	}
	if err := decodeJSON(r, &body); err != nil || body.PlayerID == "" || body.CardKey == "" {
		writeError(w, http.StatusBadRequest, "player_id and card_key required")
		return
	}

	coinsEarned, err := s.Store.SellCard(r.Context(), body.PlayerID, body.CardKey)
	if err != nil {
		log.Printf("SellCard: %v", err)
		errMsg := err.Error()
		if strings.Contains(errMsg, "does not have card") || strings.Contains(errMsg, "has no cards") {
			writeError(w, http.StatusBadRequest, errMsg)
			return
		}
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	coins, _ := s.Store.GetCoins(r.Context(), body.PlayerID)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"coins_earned": coinsEarned,
		"coins_remaining": coins,
	})
}

// GET /api/players/{id}/collection - Returns player's card collection
func (s *Server) handleGetCollection(w http.ResponseWriter, r *http.Request) {
	playerID := r.PathValue("id")
	cards, err := s.Store.GetPlayerCards(r.Context(), playerID)
	if err != nil {
		log.Printf("GetPlayerCards: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"cards": cards})
}

// POST /api/players/{id}/deck - Body: { "cards": { "farmer": 10, "knight": 5 } }
func (s *Server) handleSaveDeck(w http.ResponseWriter, r *http.Request) {
	playerID := r.PathValue("id")
	var body struct {
		Cards map[string]int `json:"cards"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Cards == nil {
		writeError(w, http.StatusBadRequest, "cards map required")
		return
	}

	if err := s.Store.SavePlayerCards(r.Context(), playerID, body.Cards); err != nil {
		log.Printf("SavePlayerCards: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}
