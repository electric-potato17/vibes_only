package api

import (
	"bytes"
	"context"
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

	// 2. Create decks for each player
	d1 := createDeck(t, srv, p1, "Deck 1")
	d2 := createDeck(t, srv, p2, "Deck 2")

	// Add some cards to decks
	addCardsToDeck(t, srv, d1, map[string]int{"farmer": 10, "knight": 10})
	addCardsToDeck(t, srv, d2, map[string]int{"farmer": 10, "knight": 10})

	// 3. Create a game with deck IDs
	gid := createGameWithDecks(t, srv, d1, d2)

	// 4. Get initial state
	state := getState(t, srv, gid)
	if state.Turn != 1 {
		t.Errorf("turn: got %d, want 1", state.Turn)
	}
	if len(state.Player[0].Hand) != 6 {
		t.Errorf("hand size: got %d, want 6", len(state.Player[0].Hand))
	}
	t.Logf("initial state: turn=%d phase=%s hand=%d", state.Turn, state.Phase, len(state.Player[0].Hand))

	// 5. Play a farmer from player 0's hand
	farmerIdx := findCard(state, 0, "farmer")
	if farmerIdx < 0 {
		t.Fatal("no farmer in starting hand")
	}

	postAction(t, srv, gid, 0, "play_card", map[string]interface{}{
		"hand_index": float64(farmerIdx),
	})

	// 6. Verify card moved
	state = getState(t, srv, gid)
	if len(state.Player[0].Board) != 1 {
		t.Errorf("expected 1 card on board, got %d", len(state.Player[0].Board))
	}

	// 7. Play a knight too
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

	// 8. End turn
	postAction(t, srv, gid, 0, "end_turn", map[string]interface{}{})

	// 9. Verify results
	state = getState(t, srv, gid)
	if state.Player[0].Score != 2 {
		t.Errorf("attack total: got %d, want 2 (only farmer scores)", state.Player[0].Score)
	}
	if len(state.Player[0].Board) != 0 {
		t.Errorf("expected empty board after expire, got %d", len(state.Player[0].Board))
	}
	if state.Turn != 2 {
		t.Errorf("turn: got %d, want 2", state.Turn)
	}

	// 10. Invalid action should be rejected
	resp := postActionRaw(t, srv, gid, 0, "play_card", map[string]interface{}{
		"hand_index": float64(999), // invalid index
	})
	if resp["error"] == nil {
		t.Error("expected invalid action to be rejected")
	}

	t.Logf("final state: turn=%d phase=%s atk=%d winner=%d", state.Turn, state.Phase, state.Player[0].Score, state.Winner)
}

func TestReplayEndpoint(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	p1 := createPlayer(t, srv, "carol", "pass")
	p2 := createPlayer(t, srv, "dave", "pass")
	d1 := createDeck(t, srv, p1, "Deck 1")
	d2 := createDeck(t, srv, p2, "Deck 2")
	addCardsToDeck(t, srv, d1, map[string]int{"farmer": 10, "knight": 10})
	addCardsToDeck(t, srv, d2, map[string]int{"farmer": 10, "knight": 10})
	gid := createGameWithDecks(t, srv, d1, d2)

	// Play a few actions
	state := getState(t, srv, gid)
	farmerIdx := findCard(state, 0, "farmer")
	postAction(t, srv, gid, 0, "play_card", map[string]interface{}{"hand_index": float64(farmerIdx)})
	postAction(t, srv, gid, 0, "end_turn", map[string]interface{}{})

	// Replay from seq 0
	replay := getReplay(t, srv, gid, 0)
	if replay["seq"] != float64(3) {
		t.Errorf("expected seq=3 (game_start + play_card + end_turn), got %v", replay["seq"])
	}
	events := replay["events"].([]interface{})
	if len(events) < 2 {
		t.Errorf("expected at least 2 events, got %d", len(events))
	}

	// Replay from seq 1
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
	d1 := createDeck(t, srv, p1, "Deck 1")
	d2 := createDeck(t, srv, p2, "Deck 2")
	addCardsToDeck(t, srv, d1, map[string]int{"farmer": 15, "knight": 5})
	addCardsToDeck(t, srv, d2, map[string]int{"farmer": 15, "knight": 5})
	gid := createGameWithDecks(t, srv, d1, d2)

	// Play farmers over multiple turns
	endTurnPlayer := 0
	for turn := 0; turn < 15; turn++ {
		state := getState(t, srv, gid)
		t.Logf("Turn %d: phase=%s atk=%d deck=%d currentTurn=%d", state.Turn, state.Phase, state.Player[0].Score, state.DeckRemaining, state.CurrentTurn)
		if state.Phase == "game_over" {
			t.Logf("Game over at turn %d!", turn)
			break
		}

		// Play 1 farmer this turn for player 0
		for i := 0; i < len(state.Player[0].Hand); i++ {
			if state.Player[0].Hand[i].Key == "farmer" {
				postAction(t, srv, gid, 0, "play_card", map[string]interface{}{
					"hand_index": float64(i),
				})
				break
			}
		}

		postAction(t, srv, gid, endTurnPlayer, "end_turn", map[string]interface{}{})
		endTurnPlayer = 1 - endTurnPlayer
	}

	state := getState(t, srv, gid)
	t.Logf("after %d turns: phase=%s atk=%d winner=%d deck=%d", state.Turn, state.Phase,
		state.Player[0].Score, state.Winner, state.DeckRemaining)

	if state.Player[0].Score < 6 {
		t.Errorf("expected at least 6 attack, got %d", state.Player[0].Score)
	}

	if state.Player[0].Score >= 20 {
		if state.Phase != "game_over" {
			t.Error("expected game_over when attack >= 20")
		}
	}
}

// ─── Deck-scoped Shop Tests ────────────────────────────────────────────

func TestDeckShopCatalog(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	p1 := createPlayer(t, srv, "alice", "pass")
	d1 := createDeck(t, srv, p1, "Deck 1")

	resp := doGet(t, srv, "/api/decks/"+d1+"/shop/catalog")
	packs, ok := resp["packs"].([]interface{})
	if !ok {
		t.Fatalf("expected packs array, got %T", resp["packs"])
	}
	if len(packs) == 0 {
		t.Error("expected at least one pack")
	}
}

func TestDeckOpenPack(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	p1 := createPlayer(t, srv, "alice", "pass")
	d1 := createDeck(t, srv, p1, "Deck 1")

	// Award some coins to the deck
	err := st.AwardDeckCoins(context.Background(), d1, 100)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	// Open a basic pack
	body := map[string]string{"pack_type": "basic"}
	resp := doPost(t, srv, "/api/decks/"+d1+"/shop/open-pack", body)
	if resp["error"] != nil {
		t.Fatalf("open pack failed: %v", resp["error"])
	}

	cards, ok := resp["cards"].([]interface{})
	if !ok || len(cards) != 5 {
		t.Errorf("expected 5 cards, got %v", cards)
	}

	// Verify coins deducted
	coinsResp := doGet(t, srv, "/api/decks/"+d1+"/currency")
	coins, ok := coinsResp["coins"].(float64)
	if !ok {
		t.Fatalf("expected coins as number, got %T", coinsResp["coins"])
	}
	if coins != 50 {
		t.Errorf("expected 50 coins remaining, got %v", coins)
	}

	// Check collection updated
	collectionResp := doGet(t, srv, "/api/decks/"+d1+"/collection")
	collection, ok := collectionResp["cards"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected cards map, got %T", collectionResp["cards"])
	}
	total := 0
	for _, v := range collection {
		count := int(v.(float64))
		total += count
	}
	if total != 5 {
		t.Errorf("expected 5 cards in collection, got %d", total)
	}
}

func TestDeckSellCard(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	p1 := createPlayer(t, srv, "alice", "pass")
	d1 := createDeck(t, srv, p1, "Deck 1")

	// Add cards to collection and some coins
	err := st.SaveDeckCollection(context.Background(), d1, map[string]int{"farmer": 3, "knight": 1})
	if err != nil {
		t.Fatalf("SaveDeckCollection: %v", err)
	}
	err = st.AwardDeckCoins(context.Background(), d1, 10)
	if err != nil {
		t.Fatalf("AwardDeckCoins: %v", err)
	}

	// Sell a farmer
	body := map[string]string{"card_key": "farmer"}
	resp := doPost(t, srv, "/api/decks/"+d1+"/shop/sell", body)
	if resp["error"] != nil {
		t.Fatalf("sell failed: %v", resp["error"])
	}

	coinsEarned := resp["coins_earned"].(float64)
	if coinsEarned != 1 {
		t.Errorf("expected 1 coin for farmer, got %v", coinsEarned)
	}

	// Verify coins increased
	coinsResp := doGet(t, srv, "/api/decks/"+d1+"/currency")
	coins := int(coinsResp["coins"].(float64))
	if coins != 11 {
		t.Errorf("expected 11 coins, got %d", coins)
	}

	// Verify collection decreased
	collectionResp := doGet(t, srv, "/api/decks/"+d1+"/collection")
	collection := collectionResp["cards"].(map[string]interface{})
	if int(collection["farmer"].(float64)) != 2 {
		t.Errorf("expected 2 farmers remaining, got %v", collection["farmer"])
	}
}

// ─── Helpers ────────────────────────────────────────────────────────────

func doGet(t *testing.T, srv *Server, path string) map[string]interface{} {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	return resp
}

func createPlayer(t *testing.T, srv *Server, username, password string) string {
	t.Helper()
	body := map[string]string{"username": username, "password": password}
	resp := doPost(t, srv, "/api/players", body)
	return resp["player_id"].(string)
}

func createDeck(t *testing.T, srv *Server, playerID, name string) string {
	t.Helper()
	// Use store directly since we don't have an HTTP endpoint for CreateDeck yet
	st := srv.Store
	deck, err := st.CreateDeck(context.Background(), playerID, name)
	if err != nil {
		t.Fatalf("CreateDeck: %v", err)
	}
	return deck.ID
}

func addCardsToDeck(t *testing.T, srv *Server, deckID string, cards map[string]int) {
	t.Helper()
	st := srv.Store
	err := st.SaveDeckCards(context.Background(), deckID, store.Deck(cards))
	if err != nil {
		t.Fatalf("SaveDeckCards: %v", err)
	}
}

func createGameWithDecks(t *testing.T, srv *Server, deckID1, deckID2 string) string {
	t.Helper()
	body := map[string]interface{}{"deck_ids": []string{deckID1, deckID2}}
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
	if _, hasState := resp["state"]; !hasState {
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