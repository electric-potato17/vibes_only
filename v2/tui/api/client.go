// Package api is the TUI's HTTP transport to the v2 server: the wire types
// plus a thin client. Boring on purpose — no retries, no backoff, no UI
// concepts. JSON shapes mirror api/server.go; the server is untouched by
// this package.
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const defaultBase = "http://localhost:8080"

// Client talks to the v2 API.
type Client struct {
	base string
	hc   *http.Client
}

func NewClient(base string) *Client {
	if base == "" {
		base = defaultBase
	}
	return &Client{base: base, hc: &http.Client{Timeout: 5 * time.Second}}
}

// ── Wire types ───────────────────────────────────────────────────────────────

type GameState struct {
	Phase         string  `json:"phase"`
	Turn          int     `json:"turn"`
	CurrentTurn   int     `json:"current_turn"` // whose turn (0 or 1); authoritative
	Player        [2]Side `json:"player"`
	DeckRemaining int     `json:"deck_remaining"`
	DeckTotal     int     `json:"deck_total"`
	Winner        int     `json:"winner"`
}

type Side struct {
	Hand  []Card `json:"hand"`
	Board []Card `json:"board"`
	Score int    `json:"score"`
}

type Card struct {
	ID       string `json:"id"`
	Key      string `json:"key"`
	Duration int    `json:"duration"`
	TmpScore int    `json:"tmp_score"`
	Color    string `json:"color"`
}

type Event struct {
	Type   string `json:"type"`
	CardID string `json:"card_id"`
	Player int    `json:"player"`
	Detail string `json:"detail"`
}

// Action is one intent sent to the server. Callers set Type + Payload;
// stamping Player is the root's job (CONTRACT Part 1).
type Action struct {
	Player  int            `json:"player"`
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload"`
}

type ReplayResp struct {
	State  *GameState `json:"state"`
	Events []Event    `json:"events"`
	Seq    int64      `json:"seq"`
}

// ── Requests ─────────────────────────────────────────────────────────────────

func (c *Client) post(path string, body, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	resp, err := c.hc.Post(c.base+path, "application/json", &buf)
	if err != nil {
		return fmt.Errorf("post %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		json.NewDecoder(resp.Body).Decode(&e)
		return fmt.Errorf("api %s: %s", path, e.Error)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// Quickstart hits POST /api/quickstart, which atomically creates two players,
// two decks (with the default roster), starts a game, and emits the
// game_start event. Returns the new game ID — the only game-creation flow
// the TUI needs; the server owns deck/player setup.
func (c *Client) Quickstart() (string, error) {
	var out struct {
		GameID  string   `json:"game_id"`
		DeckIDs []string `json:"deck_ids"`
	}
	if err := c.post("/api/quickstart", nil, &out); err != nil {
		return "", err
	}
	return out.GameID, nil
}

// State polls GET /api/games/{id}/state for the current world + event log.
func (c *Client) State(gameID string) (*ReplayResp, error) {
	resp, err := c.hc.Get(c.base + "/api/games/" + gameID + "/state")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("state: status %d", resp.StatusCode)
	}
	var out ReplayResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Do POSTs an action; the server validates it and returns the resulting
// world + events, or an error carrying the server's message.
func (c *Client) Do(gameID string, a Action) (*ReplayResp, error) {
	var out ReplayResp
	err := c.post("/api/games/"+gameID+"/action", a, &out)
	return &out, err
}
