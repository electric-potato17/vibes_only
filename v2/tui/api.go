// Package main is the card game TUI. It is a thin renderer over the v2 HTTP API:
// it polls state, plays events, sends actions. No game logic lives here.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

const defaultBase = "http://localhost:8080"

// Client talks to the v2 API. It mirrors the JSON shapes from api/server.go.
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

// ── API types (duplicated here so the TUI has zero deps on the engine) ───────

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

type Action struct {
	Player  int            `json:"player"`
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload"`
}

type ReplayResp struct {
	State  *GameState `json:"state"`
	Events []Event    `json:"events"`
	Seq    int        `json:"seq"`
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
// two decks (with the default 24-card roster), starts a game, and emits the
// game_start event. Returns the new game ID. This is the only game-creation
// flow the TUI needs — the server owns deck/player setup.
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

func (c *Client) Action(gameID string, a Action) (*ReplayResp, error) {
	var out ReplayResp
	err := c.post("/api/games/"+gameID+"/action", a, &out)
	return &out, err
}

// ── Card data ────────────────────────────────────────────────────────────────
// Loaded from card_data.json (same file the server uses). Falls back to the
// two starter cards so the TUI renders something even if run from another dir.

type cardDef struct {
	Name        string   `json:"name"`
	Score       int      `json:"score"`
	Duration    int      `json:"duration"`
	Effects     []string `json:"effects"`
	Description string   `json:"description"`
	Color       string   `json:"color"`
}

var cardData = map[string]cardDef{}

var fallbackCards = map[string]cardDef{
	"farmer": {Name: "Farmer", Score: 2, Duration: 1, Effects: []string{"score"}},
	"knight": {Name: "Knight", Score: 3, Duration: 1},
}

// cardIcons maps card keys to a small emoji so the TUI is more readable.
// Unknown keys fall back to 🃏.
var cardIcons = map[string]string{
	"farmer": "🌾", "knight": "⚔️", "wizard": "🧙", "dog": "🐶", "pirate": "🏴‍☠️",
	"scientist": "🔬", "cat": "🐱", "bird": "🐦", "fish": "🐟", "tree": "🌳",
	"flower": "🌸", "rock": "🪨", "crystal": "💎", "dragon": "🐉", "goblin": "👺",
}

func loadCards() {
	// Try the server's data file in the working dir first, then fall back to
	// the sibling dir used when running from v2/tui.
	for _, path := range []string{"card_data.json", "../card_data.json"} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if err := json.Unmarshal(data, &cardData); err != nil {
			cardData = fallbackCards
			return
		}
		return
	}
	cardData = fallbackCards
}

func cardName(key string) string {
	if d, ok := cardData[key]; ok && d.Name != "" {
		return d.Name
	}
	return key
}

func cardScore(key string) int {
	if d, ok := cardData[key]; ok {
		return d.Score
	}
	return 0
}

func cardIcon(key string) string {
	if ic, ok := cardIcons[key]; ok {
		return ic
	}
	return "🃏"
}

// cardColor returns the card's faction/text color from its static definition,
// if present (used by the info panel's metadata summary).
func cardColor(key string) string {
	if d, ok := cardData[key]; ok && d.Color != "" {
		return d.Color
	}
	return ""
}
