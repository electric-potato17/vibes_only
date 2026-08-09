package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/phil/cardgame/v2/api"
)

const defaultBase = "http://localhost:8080"

// ErrNotYourTurn is returned when the server rejects an action because it's
// not the acting player's turn. The play loop treats this as a tolerable
// race condition rather than a fatal error.
var ErrNotYourTurn = api.ErrNotYourTurn

// Client talks to the v2 HTTP API. Minimal — just enough for the play loop.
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

// apiState is the raw JSON shape returned by GET /api/games/{id}/state.
// We map it to StateView locally so callers see a clean struct.
type apiState struct {
	State  apiGameState `json:"state"`
	Events []apiEvent   `json:"events"`
	Seq    int          `json:"seq"`
}

type apiGameState struct {
	Phase         string       `json:"phase"`
	Turn          int          `json:"turn"`
	CurrentTurn   int          `json:"current_turn"`
	DeckRemaining int          `json:"deck_remaining"`
	Winner        int          `json:"winner"`
	Player        [2]apiSide   `json:"player"`
}

type apiSide struct {
	Hand      []apiCard `json:"hand"`
	Board     []apiCard `json:"board"`
	Score     int       `json:"score"`
	PlaysUsed int       `json:"plays_used"`
	MaxPlays  int       `json:"max_plays"`
}

type apiCard struct {
	Key      string `json:"key"`
	Duration int    `json:"duration"`
	TmpScore int    `json:"tmp_score"`
}

type apiEvent struct {
	Type   string `json:"type"`
	Player int    `json:"player"`
	Detail string `json:"detail"`
}

// State fetches the current game state and converts it into a StateView
// from the perspective of the given player (0 or 1).
func (c *Client) State(gameID string, playerIdx int) (StateView, int, error) {
	resp, err := c.hc.Get(c.base + "/api/games/" + gameID + "/state")
	if err != nil {
		return StateView{}, 0, fmt.Errorf("get state: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return StateView{}, 0, fmt.Errorf("state: status %d", resp.StatusCode)
	}
	var raw apiState
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return StateView{}, 0, fmt.Errorf("decode state: %w", err)
	}

	view := StateView{
		GameID:      gameID,
		Turn:        raw.State.Turn,
		Phase:       raw.State.Phase,
		CurrentTurn: raw.State.CurrentTurn,
		DeckLeft:    raw.State.DeckRemaining,
		Winner:      raw.State.Winner,
		You:         sideFromAPI(raw.State.Player[playerIdx]),
		Opponent:    sideFromAPI(raw.State.Player[1-playerIdx]),
	}
	return view, raw.Seq, nil
}

func sideFromAPI(s apiSide) SideView {
	return SideView{
		Hand:      cardsFromAPI(s.Hand),
		Board:     cardsFromAPI(s.Board),
		Score:     s.Score,
		PlaysUsed: s.PlaysUsed,
		MaxPlays:  s.MaxPlays,
	}
}

func cardsFromAPI(cs []apiCard) []CardView {
	out := make([]CardView, len(cs))
	for i, c := range cs {
		out[i] = CardView{Key: c.Key, Duration: c.Duration, TmpScore: c.TmpScore}
	}
	return out
}

// Action posts a decision to the game. Returns the updated state's seq.
//
// If the server rejects the action with a "not your turn" error (HTTP 409),
// the returned error wraps api.ErrNotYourTurn so callers can detect it via
// errors.Is. Typed errors are preferred over string matching.
func (c *Client) Action(gameID string, d Decision) (int, error) {
	body := map[string]any{
		"player":  d.Player,
		"type":    d.Type,
		"payload": d.Payload,
	}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		return 0, err
	}
	resp, err := c.hc.Post(c.base+"/api/games/"+gameID+"/action", "application/json", &buf)
	if err != nil {
		return 0, fmt.Errorf("post action: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e struct{ Error string `json:"error"` }
		_ = json.NewDecoder(resp.Body).Decode(&e)
		// 409 means another player's action raced with ours. Surface the
		// typed error so the play loop can treat it as tolerable.
		if resp.StatusCode == http.StatusConflict {
			return 0, fmt.Errorf("action: %w: %s", api.ErrNotYourTurn, e.Error)
		}
		return 0, fmt.Errorf("action: status %d: %s", resp.StatusCode, e.Error)
	}
	var raw apiState
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return 0, fmt.Errorf("decode action: %w", err)
	}
	return raw.Seq, nil
}