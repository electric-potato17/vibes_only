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
	Phase         string `json:"phase"`
	Turn          int    `json:"turn"`
	Player        [2]Side `json:"player"`
	DeckRemaining int    `json:"deck_remaining"`
	DeckTotal     int    `json:"deck_total"`
	Winner        int    `json:"winner"`
}

type Side struct {
	Hand        []Card `json:"hand"`
	Board       []Card `json:"board"`
	AttackTotal int    `json:"attack_total"`
	PlaysUsed   int    `json:"plays_used"`
	MaxPlays    int    `json:"max_plays"`
}

type Card struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	Duration  int    `json:"duration"`
	TmpAttack int    `json:"tmp_attack"`
	Color     string `json:"color"`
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
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		return err
	}
	resp, err := c.hc.Post(c.base+path, "application/json", &buf)
	if err != nil {
		return fmt.Errorf("post %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e struct{ Error string `json:"error"` }
		json.NewDecoder(resp.Body).Decode(&e)
		return fmt.Errorf("api %s: %s", path, e.Error)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func (c *Client) CreatePlayer(username, password string) (string, error) {
	var out struct {
		PlayerID string `json:"player_id"`
	}
	err := c.post("/api/players", map[string]string{"username": username, "password": password}, &out)
	return out.PlayerID, err
}

func (c *Client) CreateGame(p0, p1 string) (string, error) {
	var out struct {
		GameID string `json:"game_id"`
	}
	err := c.post("/api/games", map[string]any{"player_ids": []string{p0, p1}}, &out)
	return out.GameID, err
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
	Attack      int      `json:"attack"`
	Cost        int      `json:"cost"`
	Duration    int      `json:"duration"`
	Effects     []string `json:"effects"`
	Description string   `json:"description"`
}

var cardData = map[string]cardDef{}

var fallbackCards = map[string]cardDef{
	"farmer": {Name: "Farmer", Attack: 2, Cost: 4, Duration: 1, Effects: []string{"score"}},
	"knight": {Name: "Knight", Attack: 3, Cost: 2, Duration: 1},
}

// cardIcons maps card keys to a small emoji so the TUI is more readable.
// Unknown keys fall back to 🃏.
var cardIcons = map[string]string{
	"farmer": "🌾", "knight": "⚔️", "wizard": "🧙", "dog": "🐶", "pirate": "🏴‍☠️",
	"scientist": "🔬", "cat": "🐱", "bird": "🐦", "fish": "🐟", "tree": "🌳",
	"flower": "🌸", "rock": "🪨", "crystal": "💎", "dragon": "🐉", "goblin": "👺",
}

func loadCards() {
	data, err := os.ReadFile("card_data.json")
	if err != nil {
		cardData = fallbackCards
		return
	}
	if err := json.Unmarshal(data, &cardData); err != nil {
		cardData = fallbackCards
	}
}

func cardName(key string) string {
	if d, ok := cardData[key]; ok && d.Name != "" {
		return d.Name
	}
	return key
}

func cardAttack(key string) int {
	if d, ok := cardData[key]; ok {
		return d.Attack
	}
	return 0
}

func cardIcon(key string) string {
	if ic, ok := cardIcons[key]; ok {
		return ic
	}
	return "🃏"
}
