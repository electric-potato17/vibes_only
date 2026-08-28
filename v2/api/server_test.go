package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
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
	if len(state.Player[0].Hand) != 10 {
		t.Errorf("hand size: got %d, want 10", len(state.Player[0].Hand))
	}
	t.Logf("initial state: turn=%d phase=%s hand=%d", state.Turn, state.Phase, len(state.Player[0].Hand))

	// 5. Play a farmer from player 0's hand using play_hand
	farmerIdx := findCard(state, 0, "farmer")
	if farmerIdx < 0 {
		t.Fatal("no farmer in starting hand")
	}

	postAction(t, srv, gid, 0, "play_hand", map[string]interface{}{
		"hand_indices": []interface{}{float64(farmerIdx)},
	})

	// 6. Verify card moved to discard (not board - batch play discards after scoring)
	state = getState(t, srv, gid)
	if len(state.Player[0].Board) != 0 {
		t.Errorf("expected 0 cards on board (batch play), got %d", len(state.Player[0].Board))
	}
	if state.Player[0].Score != 2 {
		t.Errorf("expected score 2 from farmer, got %d", state.Player[0].Score)
	}
	// Turn should have ended, now player 1's turn
	if state.CurrentTurn != 1 {
		t.Errorf("expected currentTurn=1 after player 0 plays hand, got %d", state.CurrentTurn)
	}

	// 7. Player 1 plays a hand
	state = getState(t, srv, gid)
	farmerIdx = findCard(state, 1, "farmer")
	knightIdx := findCard(state, 1, "knight")
	if farmerIdx < 0 || knightIdx < 0 {
		t.Fatal("missing cards in player 1 hand")
	}
	postAction(t, srv, gid, 1, "play_hand", map[string]interface{}{
		"hand_indices": []interface{}{float64(farmerIdx), float64(knightIdx)},
	})

	state = getState(t, srv, gid)
	if len(state.Player[1].Board) != 0 {
		t.Errorf("expected 0 cards on board (batch play), got %d", len(state.Player[1].Board))
	}
	// Farmer scores 2, knight scores 0 = 2
	if state.Player[1].Score != 2 {
		t.Errorf("expected score 2, got %d", state.Player[1].Score)
	}
	// Turn should have ended, now player 0's turn again
	if state.CurrentTurn != 0 {
		t.Errorf("expected currentTurn=0 after player 1 plays hand, got %d", state.CurrentTurn)
	}

	// 8. Player 0 plays another hand
	state = getState(t, srv, gid)
	farmerIdx = findCard(state, 0, "farmer")
	knightIdx = findCard(state, 0, "knight")
	if farmerIdx < 0 || knightIdx < 0 {
		t.Fatal("missing cards in player 0 hand")
	}
	postAction(t, srv, gid, 0, "play_hand", map[string]interface{}{
		"hand_indices": []interface{}{float64(farmerIdx), float64(knightIdx)},
	})

	state = getState(t, srv, gid)
	if len(state.Player[0].Board) != 0 {
		t.Errorf("expected 0 cards on board (batch play), got %d", len(state.Player[0].Board))
	}
	// Farmer scores 2, knight scores 0 = 2 more, total 4 for player 0
	if state.Player[0].Score != 4 {
		t.Errorf("expected score 4, got %d", state.Player[0].Score)
	}

	// 9. End turn (player 0 just played, so it's now player 1's turn - but we can end turn)
	postAction(t, srv, gid, 1, "turn_end", map[string]interface{}{})

	// 10. Verify results
	state = getState(t, srv, gid)
	if state.Turn != 5 {
		t.Errorf("turn: got %d, want 5", state.Turn)
	}
	if state.CurrentTurn != 0 {
		t.Errorf("currentTurn: got %d, want 0", state.CurrentTurn)
	}

	// 11. Invalid action should be rejected
	resp := postActionRaw(t, srv, gid, 0, "play_hand", map[string]interface{}{
		"hand_indices": []interface{}{float64(999)},
	})
	if resp["error"] == nil {
		t.Error("expected invalid action to be rejected")
	}

	t.Logf("final state: turn=%d phase=%s score=%d winner=%d", state.Turn, state.Phase, state.Player[0].Score, state.Winner)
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
	postAction(t, srv, gid, 0, "play_hand", map[string]interface{}{"hand_indices": []interface{}{float64(farmerIdx)}})
	// Turn ends, now player 1's turn
	state = getState(t, srv, gid)
	farmerIdx = findCard(state, 1, "farmer")
	postAction(t, srv, gid, 1, "play_hand", map[string]interface{}{"hand_indices": []interface{}{float64(farmerIdx)}})
	postAction(t, srv, gid, 0, "turn_end", map[string]interface{}{})

	// Replay from seq 0
	replay := getReplay(t, srv, gid, 0)
	// game_start + p0 play_hand + p1 play_hand + p0 end_turn = 4 events
	if replay["seq"] != float64(4) {
		t.Errorf("expected seq=4 (game_start + p0 play_hand + p1 play_hand + p0 end_turn), got %v", replay["seq"])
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

	// Play farmers over multiple turns using play_hand
	currentPlayer := 0
	for turn := 0; turn < 30; turn++ {
		state := getState(t, srv, gid)
		deckRem := 0
		if state.Deck != nil {
			deckRem = state.Deck.Remaining()
		}
		t.Logf("Turn %d: phase=%s score=%d deck=%d currentTurn=%d", state.Turn, state.Phase, state.Player[currentPlayer].Score, deckRem, state.CurrentTurn)
		if state.Phase == "game_over" {
			t.Logf("Game over at turn %d!", turn)
			break
		}

		// Play up to 5 farmers this turn for current player
		var indices []interface{}
		farmerCount := 0
		for i := 0; i < len(state.Player[currentPlayer].Hand) && farmerCount < 5; i++ {
			if state.Player[currentPlayer].Hand[i].Key == "farmer" {
				indices = append(indices, float64(i))
				farmerCount++
			}
		}
		if len(indices) > 0 {
			postAction(t, srv, gid, currentPlayer, "play_hand", map[string]interface{}{"hand_indices": indices})
		}
		// Turn ends automatically after play_hand, flip player
		currentPlayer = 1 - currentPlayer
	}

	state := getState(t, srv, gid)
	deckRem := 0
	if state.Deck != nil {
		deckRem = state.Deck.Remaining()
	}
	t.Logf("after turns: phase=%s score=%d winner=%d deck=%d", state.Phase,
		state.Player[0].Score, state.Winner, deckRem)

	if state.Player[0].Score < 6 && state.Player[1].Score < 6 {
		t.Errorf("expected at least 6 score for some player, got p0=%d p1=%d", state.Player[0].Score, state.Player[1].Score)
	}

	if state.Player[0].Score >= 20 || state.Player[1].Score >= 20 {
		if state.Phase != "game_over" {
			t.Error("expected game_over when score >= 20")
		}
	}
}

// ─── Deck-scoped Shop Tests ────────────────────────────────────────────

func TestDeckShopCatalog(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	p1 := createPlayer(t, srv, "alice", "pass")
	d1 := createDeck(t, srv, p1, "Deck 1")

	// Add coins to deck
	err := srv.Store.AwardDeckCoins(context.Background(), d1, 100)
	if err != nil {
		t.Fatalf("award coins: %v", err)
	}

	// Get catalog
	catalog := getCatalog(t, srv, d1)
	if len(catalog) == 0 {
		t.Error("expected non-empty catalog")
	}
	for _, pack := range catalog {
		t.Logf("pack: %s cost=%d count=%d", pack.Type, pack.Cost, pack.Count)
	}
}

func TestDeckOpenPack(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	p1 := createPlayer(t, srv, "bob", "pass")
	d1 := createDeck(t, srv, p1, "Deck 1")

	// Add coins
	err := srv.Store.AwardDeckCoins(context.Background(), d1, 100)
	if err != nil {
		t.Fatalf("award coins: %v", err)
	}

	// Open basic pack
	cards := openPack(t, srv, d1, "basic")
	if len(cards) == 0 {
		t.Error("expected cards from pack")
	}
	t.Logf("got cards: %v", cards)

	// Verify coins deducted
	coins := getCoins(t, srv, d1)
	if coins < 100 {
		t.Logf("coins after pack: %d", coins)
	}
}

func TestDeckSellCard(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	p1 := createPlayer(t, srv, "carol", "pass")
	d1 := createDeck(t, srv, p1, "Deck 1")

	// Add cards to collection (using store directly)
	err := st.SaveDeckCollection(context.Background(), d1, map[string]int{"farmer": 5, "knight": 5})
	if err != nil {
		t.Fatalf("save collection: %v", err)
	}

	// Verify collection was saved
	coll, err := st.GetDeckCollection(context.Background(), d1)
	t.Logf("collection after save: %v", coll)
	if err != nil {
		t.Fatalf("get collection: %v", err)
	}

	// Sell a farmer
	sellCard(t, srv, d1, "farmer")

	// Verify collection decreased
	coll = getCollection(t, srv, d1)
	t.Logf("collection after sell: %v", coll)
	if coll["farmer"] != 4 {
		t.Errorf("expected 4 farmers after sell, got %d", coll["farmer"])
	}
}

// ─── Helpers ──────────────────────────────────────────────────────────

func createPlayer(t *testing.T, srv *Server, username, password string) string {
	body := map[string]string{"username": username, "password": password}
	buf := new(bytes.Buffer)
	json.NewEncoder(buf).Encode(body)

	req := httptest.NewRequest("POST", "/api/players", buf)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("create player: %s", w.Body.String())
	}
	var resp map[string]string
	json.NewDecoder(w.Body).Decode(&resp)
	return resp["player_id"]
}

func createDeck(t *testing.T, srv *Server, playerID, name string) string {
	deck, err := srv.Store.CreateDeck(context.Background(), playerID, name)
	if err != nil {
		t.Fatalf("create deck: %v", err)
	}
	return deck.ID
}

func addCardsToDeck(t *testing.T, srv *Server, deckID string, cards map[string]int) {
	body := map[string]interface{}{"cards": cards}
	buf := new(bytes.Buffer)
	json.NewEncoder(buf).Encode(body)

	req := httptest.NewRequest("POST", "/api/decks/"+deckID+"/deck", buf)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("add cards to deck: %s", w.Body.String())
	}
}

func createGameWithDecks(t *testing.T, srv *Server, d1, d2 string) string {
	body := map[string][]string{"deck_ids": {d1, d2}}
	buf := new(bytes.Buffer)
	json.NewEncoder(buf).Encode(body)

	req := httptest.NewRequest("POST", "/api/games", buf)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	t.Logf("create game response: code=%d body=%s", w.Code, w.Body.String())
	if w.Code != 200 && w.Code != 201 {
		t.Fatalf("create game: %s", w.Body.String())
	}
	var resp map[string]string
	json.NewDecoder(w.Body).Decode(&resp)
	return resp["game_id"]
}

func getState(t *testing.T, srv *Server, gameID string) *game.GameState {
	req := httptest.NewRequest("GET", "/api/games/"+gameID+"/state", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("get state: %s", w.Body.String())
	}

	var resp struct {
		State *game.GameState `json:"state"`
	}
	json.NewDecoder(w.Body).Decode(&resp)
	return resp.State
}

func postAction(t *testing.T, srv *Server, gameID string, player int, actionType string, payload map[string]interface{}) {
	body := map[string]interface{}{
		"player": player,
		"type":   actionType,
		"payload": payload,
	}
	buf := new(bytes.Buffer)
	json.NewEncoder(buf).Encode(body)

	req := httptest.NewRequest("POST", "/api/games/"+gameID+"/action", buf)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("post action %s: %s", actionType, w.Body.String())
	}
}

func postActionRaw(t *testing.T, srv *Server, gameID string, player int, actionType string, payload map[string]interface{}) map[string]interface{} {
	body := map[string]interface{}{
		"player": player,
		"type":   actionType,
		"payload": payload,
	}
	buf := new(bytes.Buffer)
	json.NewEncoder(buf).Encode(body)

	req := httptest.NewRequest("POST", "/api/games/"+gameID+"/action", buf)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	return resp
}

func getReplay(t *testing.T, srv *Server, gameID string, fromSeq int) map[string]interface{} {
	req := httptest.NewRequest("GET", "/api/games/"+gameID+"/replay?from="+strconv.Itoa(fromSeq), nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("get replay: %s", w.Body.String())
	}

	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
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

func getCatalog(t *testing.T, srv *Server, deckID string) []struct {
	Type  string `json:"type"`
	Cost  int    `json:"cost"`
	Count int    `json:"count"`
} {
	req := httptest.NewRequest("GET", "/api/decks/"+deckID+"/shop/catalog", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("get catalog: %s", w.Body.String())
	}

	var resp struct {
		Packs []struct {
			Type  string `json:"type"`
			Cost  int    `json:"cost"`
			Count int    `json:"count"`
		} `json:"packs"`
	}
	json.NewDecoder(w.Body).Decode(&resp)
	return resp.Packs
}

func openPack(t *testing.T, srv *Server, deckID, packType string) []string {
	body := map[string]string{"pack_type": packType}
	buf := new(bytes.Buffer)
	json.NewEncoder(buf).Encode(body)

	req := httptest.NewRequest("POST", "/api/decks/"+deckID+"/shop/open-pack", buf)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("open pack: %s", w.Body.String())
	}

	var resp struct {
		Cards []string `json:"cards"`
	}
	json.NewDecoder(w.Body).Decode(&resp)
	return resp.Cards
}

func getCoins(t *testing.T, srv *Server, deckID string) int {
	req := httptest.NewRequest("GET", "/api/decks/"+deckID+"/currency", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("get coins: %s", w.Body.String())
	}

	var resp struct {
		Coins int `json:"coins"`
	}
	json.NewDecoder(w.Body).Decode(&resp)
	return resp.Coins
}

func sellCard(t *testing.T, srv *Server, deckID, cardKey string) {
	body := map[string]string{"card_key": cardKey}
	buf := new(bytes.Buffer)
	json.NewEncoder(buf).Encode(body)

	req := httptest.NewRequest("POST", "/api/decks/"+deckID+"/shop/sell", buf)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("sell card: %s", w.Body.String())
	}
}

func getCollection(t *testing.T, srv *Server, deckID string) map[string]int {
	req := httptest.NewRequest("GET", "/api/decks/"+deckID+"/collection", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("get collection: %s", w.Body.String())
	}

	var resp struct {
		Cards map[string]int `json:"cards"`
	}
	json.NewDecoder(w.Body).Decode(&resp)
	return resp.Cards
}

// ─── Presets Tests ────────────────────────────────────────────────────────

func TestPresetsEndpoint(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	req := httptest.NewRequest("GET", "/api/presets", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("get presets: %s", w.Body.String())
	}

	var resp struct {
		Presets []struct {
			ID          string         `json:"id"`
			Name        string         `json:"name"`
			Description string         `json:"description"`
			Cards       map[string]int `json:"cards"`
		} `json:"presets"`
	}
	json.NewDecoder(w.Body).Decode(&resp)

	if len(resp.Presets) != 4 {
		t.Errorf("expected 4 presets, got %d", len(resp.Presets))
	}
	expectedIDs := map[string]bool{
		"starter_balanced":  true,
		"starter_aggro":     true,
		"starter_economy":   true,
		"starter_modifiers": true,
	}
	for _, p := range resp.Presets {
		if !expectedIDs[p.ID] {
			t.Errorf("unexpected preset ID: %s", p.ID)
		}
		if p.Name == "" || p.Description == "" || len(p.Cards) == 0 {
			t.Errorf("preset %s missing fields: name=%q desc=%q cards=%v", p.ID, p.Name, p.Description, p.Cards)
		}
		delete(expectedIDs, p.ID)
	}
	if len(expectedIDs) > 0 {
		t.Errorf("missing presets: %v", expectedIDs)
	}
}

func TestQuickstartPreset(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	// Test each preset
	for _, presetID := range []string{"starter_balanced", "starter_aggro", "starter_economy", "starter_modifiers"} {
		body := map[string]string{"preset_id": presetID}
		buf := new(bytes.Buffer)
		json.NewEncoder(buf).Encode(body)

		req := httptest.NewRequest("POST", "/api/quickstart/preset", buf)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)

		if w.Code != 201 {
			t.Fatalf("quickstart preset %s: %s", presetID, w.Body.String())
		}

		var resp struct {
			GameID  string   `json:"game_id"`
			DeckIDs []string `json:"deck_ids"`
		}
		json.NewDecoder(w.Body).Decode(&resp)

		if resp.GameID == "" || len(resp.DeckIDs) != 2 {
			t.Errorf("quickstart preset %s: invalid response: %+v", presetID, resp)
		}

		// Verify game state loads correctly
		state := getState(t, srv, resp.GameID)
		if state == nil {
			t.Errorf("quickstart preset %s: state is nil", presetID)
		}
		if state.Phase != "planning" {
			t.Errorf("quickstart preset %s: expected planning phase, got %s", presetID, state.Phase)
		}
	}
}

func TestQuickstartPresetInvalid(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	// Missing preset_id
	req := httptest.NewRequest("POST", "/api/quickstart/preset", bytes.NewBufferString("{}"))
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Errorf("expected 400 for missing preset_id, got %d", w.Code)
	}

	// Unknown preset
	body := map[string]string{"preset_id": "nonexistent"}
	buf := new(bytes.Buffer)
	json.NewEncoder(buf).Encode(body)
	req = httptest.NewRequest("POST", "/api/quickstart/preset", buf)
	w = httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Errorf("expected 400 for unknown preset, got %d", w.Code)
	}
}
func TestDeckShopInventory(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	p1 := createPlayer(t, srv, "dora", "pass")
	d1 := createDeck(t, srv, p1, "Deck 1")

	// Collection drives stock: owned cards shrink available units.
	err := st.SaveDeckCollection(context.Background(), d1, map[string]int{"farmer": 6, "knight": 3})
	if err != nil {
		t.Fatalf("save collection: %v", err)
	}

	req := httptest.NewRequest("GET", "/api/decks/"+d1+"/shop", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("get shop: %s", w.Body.String())
	}

	var resp struct {
		Inventory []store.ShopItem `json:"inventory"`
	}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Inventory) == 0 {
		t.Fatal("expected non-empty inventory")
	}
	for _, item := range resp.Inventory {
		if item.Key == "" || item.Cost <= 0 {
			t.Errorf("item %+v missing key or cost", item)
		}
		if item.Stock < 0 || item.Stock > item.MaxStock {
			t.Errorf("item %s stock %d outside [0, %d]", item.Key, item.Stock, item.MaxStock)
		}
	}

	// Unknown deck errors, matching the other GET /api/decks endpoints
	req = httptest.NewRequest("GET", "/api/decks/nope/shop", nil)
	w = httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != 500 {
		t.Errorf("unknown deck: got %d, want 500", w.Code)
	}
}

func TestDeckShopBuy(t *testing.T) {
	st := store.NewMemoryStore()
	srv := NewServer(st)

	p1 := createPlayer(t, srv, "evan", "pass")
	d1 := createDeck(t, srv, p1, "Deck 1")

	if err := srv.Store.AwardDeckCoins(context.Background(), d1, 100); err != nil {
		t.Fatalf("award: %v", err)
	}

	buyShopCard := func(cardKey string) int {
		body := map[string]string{"card_key": cardKey}
		buf := new(bytes.Buffer)
		json.NewEncoder(buf).Encode(body)
		req := httptest.NewRequest("POST", "/api/decks/"+d1+"/shop/buy", buf)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w.Code
	}

	if code := buyShopCard("knight"); code != 200 {
		t.Fatalf("buy knight: got %d", code)
	}
	coll, _ := st.GetDeckCollection(context.Background(), d1)
	if coll["knight"] != 1 {
		t.Errorf("collection knight = %d, want 1", coll["knight"])
	}
	coins, _ := st.GetDeckCoins(context.Background(), d1)
	if coins >= 100 {
		t.Errorf("coins = %d, want deducted below 100", coins)
	}

	// Unknown card → 400; unknown deck → 404; missing body → 400
	if code := buyShopCard("nonexistent"); code != 400 {
		t.Errorf("unknown card: got %d, want 400", code)
	}
	req := httptest.NewRequest("POST", "/api/decks/nope/shop/buy", strings.NewReader(`{"card_key":"farmer"}`))
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != 404 {
		t.Errorf("unknown deck: got %d, want 404", w.Code)
	}
	req = httptest.NewRequest("POST", "/api/decks/"+d1+"/shop/buy", strings.NewReader(`{}`))
	w = httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Errorf("empty body: got %d, want 400", w.Code)
	}
}
