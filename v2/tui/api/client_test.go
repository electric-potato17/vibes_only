package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fixture world returned by the stub server.
var fixtureState = GameState{
	Phase:       "play",
	Turn:        3,
	CurrentTurn: 1,
	Player: [2]Side{
		{Hand: []Card{{ID: "c1", Key: "farmer", Duration: 1}}, Board: []Card{}, Score: 4},
		{Hand: []Card{}, Board: []Card{{ID: "c2", Key: "knight", Duration: 2, TmpScore: 1}}, Score: 7},
	},
	DeckRemaining: 12,
	DeckTotal:     24,
	Winner:        -1,
}

func stubServer(t *testing.T, handler http.HandlerFunc) (*Client, *[]*http.Request) {
	t.Helper()
	var hits []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r)
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return NewClient(srv.URL), &hits
}

// TestQuickstartRoundtrip: POST /api/quickstart returns the game id.
func TestQuickstartRoundtrip(t *testing.T) {
	c, hits := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/quickstart" {
			t.Errorf("path = %s, want /api/quickstart", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		json.NewEncoder(w).Encode(map[string]any{"game_id": "g42", "deck_ids": []string{"d1", "d2"}})
	})
	gid, deckIDs, err := c.Quickstart("ai", "random")
	if err != nil || gid != "g42" {
		t.Fatalf("Quickstart() = %q, %v; want g42, nil", gid, err)
	}
	if deckIDs[0] != "d1" || deckIDs[1] != "d2" {
		t.Fatalf("deckIDs = %v, want [d1 d2]", deckIDs)
	}
	if len(*hits) != 1 {
		t.Fatalf("got %d requests, want 1", len(*hits))
	}
}

// TestStateDecodesFixture: GET /api/games/{id}/state decodes into typed
// fields exactly (tags stay in sync with the server's JSON).
func TestStateDecodesFixture(t *testing.T) {
	c, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/games/g7/state" {
			t.Errorf("path = %s, want /api/games/g7/state", r.URL.Path)
		}
		w.Write([]byte(`{"state": {"phase":"play","turn":3,"current_turn":1,"player":[{"hand":[{"id":"c1","key":"farmer","duration":1}],"board":[],"score":4},{"hand":[],"board":[{"id":"c2","key":"knight","duration":2,"tmp_score":1}],"score":7}],"deck_remaining":12,"deck_total":24,"winner":-1}, "events": [{"type":"card_played","card_id":"c1","player":0,"detail":"farmer"}], "seq": 9}`))
	})
	resp, err := c.State("g7")
	if err != nil {
		t.Fatal(err)
	}
	if resp.Seq != 9 || resp.State == nil || len(resp.Events) != 1 {
		t.Fatalf("bad decode: %+v", resp)
	}
	if resp.State.Player[1].Board[0].TmpScore != 1 {
		t.Errorf("tmp_score not decoded: %+v", resp.State.Player[1].Board[0])
	}
	if resp.Events[0] != (Event{Type: "card_played", CardID: "c1", Player: 0, Detail: "farmer"}) {
		t.Errorf("event decode mismatch: %+v", resp.Events[0])
	}
}

// TestDoEncodesAction: the request body carries player/type/payload, and
// hand_order round-trips when present / stays absent when nil.
func TestDoEncodesAction(t *testing.T) {
	var gotBody map[string]any
	c, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/games/g1/action" {
			t.Errorf("path = %s", r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&gotBody)
		json.NewEncoder(w).Encode(map[string]any{"state": fixtureState, "events": []any{}, "seq": 1})
	})

	if _, err := c.Do("g1", Action{Player: 0, Type: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if gotBody["type"] != "end_turn" || gotBody["player"] != float64(0) {
		t.Errorf("end_turn encode: %+v", gotBody)
	}
	if _, present := gotBody["payload"]; !present {
		t.Error("payload field must always be present in the JSON body")
	}
	if _, present := gotBody["hand_order"]; present {
		t.Error("hand_order must not appear unless the caller put it in Payload")
	}

	if _, err := c.Do("g1", Action{Player: 0, Type: "play_hand", Payload: map[string]any{
		"hand_indices": []int{0, 2},
		"hand_order":   []string{"a", "b"},
	}}); err != nil {
		t.Fatal(err)
	}
	p := gotBody["payload"].(map[string]any)
	order := p["hand_order"].([]any)
	if len(order) != 2 || order[1] != "b" {
		t.Errorf("hand_order did not round-trip: %+v", p)
	}
}

// TestPresetsRoundtrip: GET /api/presets returns the preset list.
func TestPresetsRoundtrip(t *testing.T) {
	c, hits := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/presets" {
			t.Errorf("path = %s, want /api/presets", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"presets": []any{
				map[string]any{"id": "starter_balanced", "name": "Balanced", "description": "desc", "cards": map[string]int{"farmer": 10}},
			},
		})
	})
	presets, err := c.Presets()
	if err != nil || len(presets) != 1 || presets[0].ID != "starter_balanced" {
		t.Fatalf("Presets() = %+v, %v", presets, err)
	}
	if len(*hits) != 1 {
		t.Fatalf("got %d requests, want 1", len(*hits))
	}
}

// TestLocalDecksRoundtrip: GET /api/local/decks decodes run summaries.
func TestLocalDecksRoundtrip(t *testing.T) {
	c, hits := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/local/decks" {
			t.Errorf("path = %s, want /api/local/decks", r.URL.Path)
		}
		json.NewEncoder(w).Encode(map[string]any{"decks": []map[string]any{
			{"id": "d1", "name": "Balanced Starter", "enemy": "static", "coins": 5, "matches_played": 2, "cards": 28, "created_at": "t1", "updated_at": "t2"},
		}})
	})
	runs, err := c.LocalDecks()
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].ID != "d1" || runs[0].Enemy != "static" || runs[0].MatchesPlayed != 2 {
		t.Fatalf("runs = %+v, want one static run d1", runs)
	}
	if len(*hits) != 1 {
		t.Fatalf("got %d requests, want 1", len(*hits))
	}
}

// TestResumeDeckRoundtrip: POST /api/quickstart/resume sends deck_id.
func TestResumeDeckRoundtrip(t *testing.T) {
	c, hits := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/quickstart/resume" {
			t.Errorf("path = %s, want /api/quickstart/resume", r.URL.Path)
		}
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["deck_id"] != "d-run" {
			t.Errorf("body deck_id = %q, want d-run", body["deck_id"])
		}
		json.NewEncoder(w).Encode(map[string]any{"game_id": "g99", "deck_ids": []string{"d-run", "d2"}})
	})
	gid, deckIDs, err := c.ResumeDeck("d-run")
	if err != nil || gid != "g99" {
		t.Fatalf("ResumeDeck() = %q, %v; want g99, nil", gid, err)
	}
	if deckIDs[0] != "d-run" || deckIDs[1] != "d2" {
		t.Fatalf("deckIDs = %v, want [d-run d2]", deckIDs)
	}
	if len(*hits) != 1 {
		t.Fatalf("got %d requests, want 1", len(*hits))
	}
}

// TestErrorPaths: 404 surfaces as an error carrying the server's message;
// garbage JSON fails decoding rather than panicking.
func TestErrorPaths(t *testing.T) {
	c, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/games/nope/state":
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"error": "game not found"})
		case "/api/games/bad/state":
			w.Write([]byte("not json at all"))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})
	if _, err := c.State("nope"); err == nil || !strings.Contains(err.Error(), "game not found") {
		t.Errorf("404 path err = %v, want server message", err)
	}
	if _, err := c.State("bad"); err == nil {
		t.Error("garbage JSON should error")
	}
	if _, _, err := c.Quickstart("ai", "random"); err == nil {
		t.Error("teapot should error")
	}

	doErr := func(w http.ResponseWriter, r *http.Request) {}
	_ = doErr
	dc, _ := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]string{"error": "not your turn"})
	})
	if _, err := dc.Do("x", Action{Type: "end_turn"}); err == nil || err.Error() != "api /api/games/x/action: not your turn" {
		t.Errorf("Do error surface = %v, want server message verbatim", err)
	}
}

// ─── Merchant Tests ─────────────────────────────────────────────────────────────

func TestGetMerchantRoundtrip(t *testing.T) {
	c, hits := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/decks/d1/merchant" {
			t.Errorf("path = %s, want /api/decks/d1/merchant", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"deck_id":  "d1",
			"type":     "peddler",
			"name":     "Old Pete",
			"dialogue": "Cards for coin, friend!",
			"seed":     12345,
			"services": []any{
				map[string]any{"type": "buy_card", "cost": 23, "description": "Random unit card"},
				map[string]any{"type": "buy_pack", "cost": 50, "description": "Basic booster pack", "pack_type": "basic"},
			},
		})
	})
	visit, err := c.GetMerchant("d1")
	if err != nil || visit == nil {
		t.Fatalf("GetMerchant() = %+v, %v", visit, err)
	}
	if visit.Name != "Old Pete" || visit.Type != "peddler" || len(visit.Services) != 2 {
		t.Errorf("unexpected visit: %+v", visit)
	}
	if visit.Services[0].Type != "buy_card" || visit.Services[0].Cost != 23 {
		t.Errorf("service 0: %+v", visit.Services[0])
	}
	if visit.Services[1].PackType != "basic" {
		t.Errorf("service 1 pack_type: %+v", visit.Services[1])
	}
	if len(*hits) != 1 {
		t.Fatalf("got %d requests, want 1", len(*hits))
	}
}

func TestExecuteServiceRoundtrip(t *testing.T) {
	c, hits := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/decks/d1/merchant/service" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		var body map[string]int
		json.NewDecoder(r.Body).Decode(&body)
		if body["service_index"] != 0 {
			t.Errorf("service_index = %d, want 0", body["service_index"])
		}
		json.NewEncoder(w).Encode(map[string]any{
			"visit": map[string]any{
				"deck_id":  "d1",
				"type":     "peddler",
				"name":     "Old Pete",
				"dialogue": "Cards for coin, friend!",
				"seed":     12345,
				"services": []any{
					map[string]any{"type": "buy_pack", "cost": 50, "description": "Basic booster pack", "pack_type": "basic"},
				},
			},
			"result": map[string]any{
				"success":      true,
				"message":      "Purchased farmer for 23💰",
				"coins_change": -23,
				"cards_gained": []string{"farmer"},
			},
		})
	})
	visit, result, err := c.ExecuteService("d1", 0)
	if err != nil || visit == nil || result == nil {
		t.Fatalf("ExecuteService() = %+v, %+v, %v", visit, result, err)
	}
	if !result.Success || result.CoinsChange != -23 || len(result.CardsGained) != 1 {
		t.Errorf("unexpected result: %+v", result)
	}
	if len(visit.Services) != 1 || visit.Services[0].Type != "buy_pack" {
		t.Errorf("visit services not updated: %+v", visit.Services)
	}
	if len(*hits) != 1 {
		t.Fatalf("got %d requests, want 1", len(*hits))
	}
}

func TestGetContactsRoundtrip(t *testing.T) {
	c, hits := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/decks/d1/contacts" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"contacts": []string{"contact_fence", "discount_all"},
		})
	})
	contacts, err := c.GetContacts("d1")
	if err != nil || contacts == nil {
		t.Fatalf("GetContacts() = %+v, %v", contacts, err)
	}
	if len(contacts) != 2 || contacts[0] != "contact_fence" {
		t.Errorf("unexpected contacts: %v", contacts)
	}
	if len(*hits) != 1 {
		t.Fatalf("got %d requests, want 1", len(*hits))
	}
}

func TestBuyContactRoundtrip(t *testing.T) {
	c, hits := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/decks/d1/contacts" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["contact_id"] != "contact_blesser" {
			t.Errorf("contact_id = %q, want contact_blesser", body["contact_id"])
		}
		json.NewEncoder(w).Encode(map[string]any{
			"contacts": []string{"contact_fence", "discount_all", "contact_blesser"},
		})
	})
	contacts, err := c.BuyContact("d1", "contact_blesser")
	if err != nil || contacts == nil {
		t.Fatalf("BuyContact() = %+v, %v", contacts, err)
	}
	if len(contacts) != 3 || contacts[2] != "contact_blesser" {
		t.Errorf("unexpected contacts: %v", contacts)
	}
	if len(*hits) != 1 {
		t.Fatalf("got %d requests, want 1", len(*hits))
	}
}
