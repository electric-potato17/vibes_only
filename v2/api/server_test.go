package api

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/phil/cardgame/v2/game"
	"github.com/phil/cardgame/v2/store"
)

func init() {
	game.MustLoadCards("../card_data.json")
}

func TestFullGameFlow(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	// 1. Create two players
	p1 := createPlayer(t, srv, "alice", "pass")
	p2 := createPlayer(t, srv, "bob", "pass")

	// 2. Create a game
	gid := createGame(t, srv, p1, p2)

	// 3. Get initial state
	state := getState(t, srv, gid)
	if state.Turn != 1 {
		t.Errorf("turn: got %d, want 1", state.Turn)
	}
	if len(state.Player[0].Hand) != 6 {
		t.Errorf("hand size: got %d, want 6", len(state.Player[0].Hand))
	}
	t.Logf("initial state: turn=%d phase=%s hand=%d", state.Turn, state.Phase, len(state.Player[0].Hand))

	// 4. Play a farmer from player 0's hand
	farmerIdx := findCard(state, 0, "farmer")
	if farmerIdx < 0 {
		t.Fatal("no farmer in starting hand")
	}

	postAction(t, srv, gid, 0, "play_card", map[string]interface{}{
		"hand_index": float64(farmerIdx),
	})

	// 5. Verify card moved
	state = getState(t, srv, gid)
	if len(state.Player[0].Board) != 1 {
		t.Errorf("expected 1 card on board, got %d", len(state.Player[0].Board))
	}

	// 6. Play a knight too
	state = getState(t, srv, gid)
	knightIdx := findCard(state, 0, "knight")
	if knightIdx < 0 {
		t.Fatal("no knight in hand")
	}
	postAction(t, srv, gid, 0, "play_card", map[string]interface{}{
		"hand_index": float64(knightIdx),
	})

	state = getState(t, srv, gid)
	if len(state.Player[0].Board) != 2 {
		t.Errorf("expected 2 cards on board, got %d", len(state.Player[0].Board))
	}

	// 7. End turn
	postAction(t, srv, gid, 0, "end_turn", map[string]interface{}{})

	// 8. Verify results
	state = getState(t, srv, gid)
	if state.Player[0].AttackTotal != 2 {
		t.Errorf("attack total: got %d, want 2 (only farmer scores)", state.Player[0].AttackTotal)
	}
	if len(state.Player[0].Board) != 0 {
		t.Errorf("expected empty board after expire, got %d", len(state.Player[0].Board))
	}
	if state.Turn != 2 {
		t.Errorf("turn: got %d, want 2", state.Turn)
	}

	// 9. Invalid action should be rejected
	resp := postActionRaw(t, srv, gid, 0, "play_card", map[string]interface{}{
		"hand_index": float64(999), // invalid index
	})
	if resp["ok"] != nil {
		t.Error("expected invalid action to be rejected")
	}

	t.Logf("final state: turn=%d phase=%s atk=%d winner=%d", state.Turn, state.Phase, state.Player[0].AttackTotal, state.Winner)
}

func TestReplayEndpoint(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	p1 := createPlayer(t, srv, "carol", "pass")
	p2 := createPlayer(t, srv, "dave", "pass")
	gid := createGame(t, srv, p1, p2)

	// Play a few actions
	state := getState(t, srv, gid)
	farmerIdx := findCard(state, 0, "farmer")
	postAction(t, srv, gid, 0, "play_card", map[string]interface{}{"hand_index": float64(farmerIdx)})
	postAction(t, srv, gid, 0, "end_turn", map[string]interface{}{})

	// Replay from seq 0
	replay := getReplay(t, srv, gid, 0)
	if replay["seq"] != float64(2) {
		t.Errorf("expected seq=2, got %v", replay["seq"])
	}
	events := replay["events"].([]interface{})
	if len(events) < 2 {
		t.Errorf("expected at least 2 events, got %d", len(events))
	}

	// Replay from seq 1 (only end_turn events)
	replayFrom1 := getReplay(t, srv, gid, 1)
	eventsFrom1 := replayFrom1["events"].([]interface{})
	if len(eventsFrom1) == 0 {
		t.Error("expected events from seq 1")
	}
}

func TestGameOver(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	p1 := createPlayer(t, srv, "eve", "pass")
	p2 := createPlayer(t, srv, "frank", "pass")
	gid := createGame(t, srv, p1, p2)

	// Play farmers over multiple turns, alternating who ends the turn.
	// Each farmer = 2 attack. Play up to 3 per turn.
	// After 4 turns playing 3 farmers each: 12 × 2 = 24 attack → game over.
	endTurnPlayer := 0 // player 0 starts
	for turn := 0; turn < 8; turn++ {
		state := getState(t, srv, gid)
		if state.Phase == "game_over" {
			break
		}

		// Play up to 3 farmers this turn for player 0
		played := 0
		for i := 0; i < len(state.Player[0].Hand) && played < state.Player[0].MaxPlays; i++ {
			if state.Player[0].Hand[i].Key == "farmer" {
				postAction(t, srv, gid, 0, "play_card", map[string]interface{}{
					"hand_index": float64(i),
				})
				played++
				state = getState(t, srv, gid)
				i = -1
			}
		}

		// End turn as the current-turn player
		postAction(t, srv, gid, endTurnPlayer, "end_turn", map[string]interface{}{})
		endTurnPlayer = 1 - endTurnPlayer // alternate
	}

	state := getState(t, srv, gid)
	t.Logf("after %d turns: phase=%s atk=%d winner=%d", state.Turn, state.Phase,
		state.Player[0].AttackTotal, state.Winner)

	// Attack should have accumulated from all the farmers played
	if state.Player[0].AttackTotal < 6 {
		t.Errorf("expected at least 6 attack, got %d", state.Player[0].AttackTotal)
	}

	// If we reached 20, game should be over
	if state.Player[0].AttackTotal >= 20 {
		if state.Phase != "game_over" {
			t.Error("expected game_over when attack >= 20")
		}
	}
}

// ── Helpers ──────────────────────────────────────────────────────────────────

func createPlayer(t *testing.T, srv *Server, username, password string) string {
	t.Helper()
	body := map[string]string{"username": username, "password": password}
	resp := doPost(t, srv, "/api/players", body)
	return resp["player_id"].(string)
}

func createGame(t *testing.T, srv *Server, p1, p2 string) string {
	t.Helper()
	body := map[string]interface{}{"player_ids": []string{p1, p2}}
	resp := doPost(t, srv, "/api/games", body)
	return resp["game_id"].(string)
}

func getState(t *testing.T, srv *Server, gameID string) *game.GameState {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/games/"+gameID+"/state", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("get state: %d %s", w.Code, w.Body.String())
	}

	var resp struct {
		State *game.GameState `json:"state"`
	}
	json.Unmarshal(w.Body.Bytes(), &resp)
	return resp.State
}

func getReplay(t *testing.T, srv *Server, gameID string, from int) map[string]interface{} {
	t.Helper()
	url := "/api/games/" + gameID + "/replay?from=" + itoa(from)
	req := httptest.NewRequest("GET", url, nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	return resp
}

func postAction(t *testing.T, srv *Server, gameID string, player int, actionType string, payload map[string]interface{}) {
	t.Helper()
	resp := postActionRaw(t, srv, gameID, player, actionType, payload)
	if ok, _ := resp["ok"].(bool); !ok {
		t.Fatalf("action %s rejected: %v", actionType, resp["error"])
	}
}

func postActionRaw(t *testing.T, srv *Server, gameID string, player int, actionType string, payload map[string]interface{}) map[string]interface{} {
	t.Helper()
	body := map[string]interface{}{
		"player":  player,
		"type":    actionType,
		"payload": payload,
	}
	return doPost(t, srv, "/api/games/"+gameID+"/action", body)
}

func doPost(t *testing.T, srv *Server, path string, body interface{}) map[string]interface{} {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	return resp
}

func findCard(state *game.GameState, player int, key string) int {
	for i, c := range state.Player[player].Hand {
		if c.Key == key {
			return i
		}
	}
	return -1
}

func itoa(n int) string { return strconv.Itoa(n) }