package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/phil/cardgame/v2/api"
	"github.com/phil/cardgame/v2/game"
	"github.com/phil/cardgame/v2/store"
)

// init loads card templates once for the whole package. MustLoadCards
// panics on the second call, so loading inside TestIntegration_FullGameViaAPI
// would break `go test -count=N`. The other tests in this package
// (stub_test.go) don't load cards but importing init() here is harmless.
func init() {
	game.MustLoadCards("../../card_data.json")
}

// TestIntegration_FullGameViaAPI is the end-to-end smoke test:
//   - spin up the API server in-process
//   - create two players + a game via HTTP
//   - run the stub play loop against the real API
//   - assert the game reaches PhaseGameOver and produces a valid winner
//
// This is what "fully play demo games and works as expected" means: a real
// HTTP round-trip from the LLM client through the API and back, with both
// players taking actions until the game terminates.
func TestIntegration_FullGameViaAPI(t *testing.T) {
	st := store.NewMemoryStore()
	srv := httptest.NewServer(api.NewServer(st))
	defer srv.Close()

	// Create two players and a game via the API
	p0 := mustCreatePlayer(t, srv.URL, "alice", "pass")
	p1 := mustCreatePlayer(t, srv.URL, "bob", "pass")
	gid := mustCreateGame(t, srv.URL, p0, p1)

	if gid == "" {
		t.Fatal("create game returned empty id")
	}
	t.Logf("created game %s between %s and %s", gid, p0, p1)

	// Two independent stub providers, each controlling one player.
	// Different seeds so they play differently.
	p0Prov := NewStubProvider(1)
	p1Prov := NewStubProvider(2)

	c := NewClient(srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Run both players concurrently. Each polls state and acts only when it's
	// their turn (per the loop's own gating).
	errCh := make(chan error, 2)
	go func() { errCh <- Play(ctx, c, gid, 0, p0Prov, &strings.Builder{}, 500) }()
	go func() { errCh <- Play(ctx, c, gid, 1, p1Prov, &strings.Builder{}, 500) }()

	for i := 0; i < 2; i++ {
		if err := <-errCh; err != nil {
			t.Errorf("play loop failed: %v", err)
		}
	}

	// Verify final state via the API
	final, _, err := c.State(gid, 0)
	if err != nil {
		t.Fatalf("final state: %v", err)
	}
	if final.Phase != string(game.PhaseGameOver) {
		t.Errorf("expected phase=game_over, got %s", final.Phase)
	}
	if final.Winner < 0 || final.Winner > 1 {
		t.Errorf("invalid winner %d", final.Winner)
	}
	if final.You.Score < 0 || final.Opponent.Score < 0 {
		t.Errorf("negative score in final state: %+v", final)
	}
	t.Logf("game over: winner=%d, p0_score=%d, p1_score=%d, turns=%d",
		final.Winner, final.You.Score, final.Opponent.Score, final.Turn)
}

// ── HTTP helpers ──────────────────────────────────────────────────────────────

func mustCreatePlayer(t *testing.T, baseURL, username, password string) string {
	t.Helper()
	body := strings.NewReader(`{"username":"` + username + `","password":"` + password + `"}`)
	resp, err := post(baseURL+"/api/players", body)
	if err != nil {
		t.Fatalf("create player: %v", err)
	}
	var out struct{ PlayerID string `json:"player_id"` }
	if err := decodeJSON(resp, &out); err != nil {
		t.Fatalf("decode player: %v", err)
	}
	return out.PlayerID
}

func mustCreateGame(t *testing.T, baseURL, p0, p1 string) string {
	t.Helper()
	body := strings.NewReader(`{"player_ids":["` + p0 + `","` + p1 + `"]}`)
	resp, err := post(baseURL+"/api/games", body)
	if err != nil {
		t.Fatalf("create game: %v", err)
	}
	var out struct{ GameID string `json:"game_id"` }
	if err := decodeJSON(resp, &out); err != nil {
		t.Fatalf("decode game: %v", err)
	}
	return out.GameID
}

// ── HTTP helpers (kept tiny — only what's needed for the integration test) ────

func post(url string, body io.Reader) (*http.Response, error) {
	resp, err := http.Post(url, "application/json", body)
	if err != nil {
		return nil, fmt.Errorf("post %s: %w", url, err)
	}
	return resp, nil
}

func decodeJSON(resp *http.Response, into any) error {
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
	}
	return json.NewDecoder(resp.Body).Decode(into)
}