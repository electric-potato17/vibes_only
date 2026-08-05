// Package api provides the HTTP layer for the card game.
// It handles requests, delegates to the store and engine, and returns JSON.
package api

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"github.com/phil/cardgame/v2/game"
	"github.com/phil/cardgame/v2/store"
)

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
}

// ── Handlers ─────────────────────────────────────────────────────────────────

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

	p, err := s.Store.GetOrCreatePlayer(body.Username, body.Password)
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

	gid, err := s.Store.CreateGame(r.Context(), [2]string{body.PlayerIDs[0], body.PlayerIDs[1]})
	if err != nil {
		log.Printf("CreateGame: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{"game_id": gid})
}

// GET /api/games/{gameID}/state
// Returns the full current game state, derived by replaying the action log.
func (s *Server) handleGetState(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("gameID")

	actions, err := s.Store.GetActions(r.Context(), gameID)
	if err != nil {
		log.Printf("GetActions: %v", err)
		writeError(w, http.StatusNotFound, "game not found")
		return
	}

	initial := game.NewGame()
	state, events := game.Replay(initial, actions)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"state":  state,
		"events": events,
		"seq":    len(actions), // latest seq for polling
	})
}

// GET /api/games/{gameID}/replay?from=N
// Returns events since seq N. Used by the UI to catch up on animations.
func (s *Server) handleReplay(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("gameID")

	from := 0
	if s := r.URL.Query().Get("from"); s != "" {
		from, _ = strconv.Atoi(s)
	}

	// Replay from scratch to get the state at the "from" point
	allActions, err := s.Store.GetActions(r.Context(), gameID)
	if err != nil {
		writeError(w, http.StatusNotFound, "game not found")
		return
	}

	initial := game.NewGame()
	state, events := game.ReplayFrom(initial, allActions, from)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"state":  state,
		"events": events,
		"seq":    len(allActions),
	})
}

// POST /api/games/{gameID}/action
// Body: { "player": 0, "type": "play_card", "payload": { "hand_index": 2 } }
// Validates the action against the current state, then appends it to the log.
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

	// Validate action type
	actionType := game.ActionType(body.Type)
	switch actionType {
	case game.ActionPlayCard, game.ActionEndTurn:
		// valid
	default:
		writeError(w, http.StatusBadRequest, "unknown action type: "+body.Type)
		return
	}

	action := game.Action{
		Player:  body.Player,
		Type:    actionType,
		Payload: body.Payload,
	}

	// Validate by replaying the log and checking if the action is legal
	actions, err := s.Store.GetActions(r.Context(), gameID)
	if err != nil {
		log.Printf("GetActions: %v", err)
		writeError(w, http.StatusNotFound, "game not found")
		return
	}

	initial := game.NewGame()
	currentState, _ := game.Replay(initial, actions)

	// Check game not over
	if currentState.Phase == game.PhaseGameOver {
		writeError(w, http.StatusBadRequest, "game is over")
		return
	}

	// Dry-run the action to validate
	nextState, events := game.ApplyAction(currentState, action)

	// Check the action had an effect (if state didn't change, it was invalid)
	if stateEqual(currentState, nextState) && action.Type != game.ActionEndTurn {
		writeError(w, http.StatusBadRequest, "invalid action: card not in hand, no plays left, or board full")
		return
	}

	// Append to log
	if err := s.Store.AppendAction(r.Context(), gameID, action); err != nil {
		log.Printf("AppendAction: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// If game is over, update status
	if nextState.Phase == game.PhaseGameOver {
		_ = s.Store.SetStatus(r.Context(), gameID, "finished")
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":     true,
		"state":  nextState,
		"events": events,
		"seq":    len(actions) + 1,
	})
}

// ── Helpers ──────────────────────────────────────────────────────────────────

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

// stateEqual is a shallow comparison of the parts of state that
// an action can modify. Used to detect invalid actions.
func stateEqual(a, b *game.GameState) bool {
	if a.Phase != b.Phase {
		return false
	}
	for i := 0; i < 2; i++ {
		if len(a.Player[i].Hand) != len(b.Player[i].Hand) {
			return false
		}
		if len(a.Player[i].Board) != len(b.Player[i].Board) {
			return false
		}
		if a.Player[i].PlaysUsed != b.Player[i].PlaysUsed {
			return false
		}
	}
	return true
}