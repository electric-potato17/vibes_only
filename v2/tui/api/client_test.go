package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	gid, err := c.Quickstart()
	if err != nil || gid != "g42" {
		t.Fatalf("Quickstart() = %q, %v; want g42, nil", gid, err)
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
	if _, err := c.State("nope"); err == nil || err.Error() != "state: status 404" {
		t.Errorf("404 path err = %v, want status 404 message", err)
	}
	if _, err := c.State("bad"); err == nil {
		t.Error("garbage JSON should error")
	}
	if _, err := c.Quickstart(); err == nil {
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
