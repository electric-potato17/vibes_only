// Package testharness provides the game runner that orchestrates two providers
// playing against each other via the HTTP API.
package testharness

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const defaultBase = "http://localhost:8080"

// ErrNotYourTurn is returned when the server rejects an action because it's
// not the acting player's turn.
type ErrNotYourTurn struct {
	Msg string
}

func (e *ErrNotYourTurn) Error() string { return e.Msg }

// IsNotYourTurn checks if an error is a NotYourTurn error.
func IsNotYourTurn(err error) bool {
	_, ok := err.(*ErrNotYourTurn)
	return ok
}

// Client talks to the v2 HTTP API.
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

// State fetches the current game state and converts it into a StateView.
func (c *Client) State(ctx context.Context, gameID string, playerIdx int) (StateView, int, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.base+"/api/games/"+gameID+"/state", nil)
	if err != nil {
		return StateView{}, 0, fmt.Errorf("create request: %w", err)
	}
	resp, err := c.hc.Do(req)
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
// The main game loop uses exactly two event types (game_start / play_hand);
// legacy provider decisions (end_turn, discard_hand_card, discard) are
// translated here: end_turn → empty play_hand pass, discard → play_hand with
// discard_indices. This keeps older LLM/rule providers working against the
// simplified API without changing their Decide() contracts.
func (c *Client) Action(ctx context.Context, gameID string, d Decision) (int, error) {
	actionType := d.Type
	payload := d.Payload
	switch d.Type {
	case "end_turn":
		actionType = "play_hand"
		payload = map[string]any{"hand_indices": []any{}}
	case "discard", "discard_hand_card":
		actionType = "play_hand"
		handIdx := 0
		if v, ok := d.Payload["hand_index"]; ok {
			switch n := v.(type) {
			case float64:
				handIdx = int(n)
			case int:
				handIdx = n
			}
		}
		payload = map[string]any{"hand_indices": []any{}, "discard_indices": []any{float64(handIdx)}}
	}
	body := map[string]any{
		"player":  d.Player,
		"type":    actionType,
		"payload": payload,
	}
	var buf []byte
	var err error
	buf, err = json.Marshal(body)
	if err != nil {
		return 0, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.base+"/api/games/"+gameID+"/action", io.NopCloser(&bytesReader{buf: buf}))
	if err != nil {
		return 0, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, fmt.Errorf("post action: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e struct{ Error string `json:"error"` }
		_ = json.NewDecoder(resp.Body).Decode(&e)
		if resp.StatusCode == http.StatusConflict {
			return 0, &ErrNotYourTurn{Msg: e.Error}
		}
		return 0, fmt.Errorf("action: status %d: %s", resp.StatusCode, e.Error)
	}
	var raw apiState
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return 0, fmt.Errorf("decode action: %w", err)
	}
	return raw.Seq, nil
}

type bytesReader struct {
	buf  []byte
	pos  int
}

func (b *bytesReader) Read(p []byte) (int, error) {
	if b.pos >= len(b.buf) {
		return 0, io.EOF
	}
	n := copy(p, b.buf[b.pos:])
	b.pos += n
	return n, nil
}

func (b *bytesReader) Close() error { return nil }

// PollInterval is how long we wait between polls when it's not our turn.
const PollInterval = 50 * time.Millisecond

// GameRunner runs a game between two providers.
type GameRunner struct {
	Client   *Client
	MaxTurns int // safety net
}

// NewGameRunner creates a runner with default settings.
func NewGameRunner(baseURL string) *GameRunner {
	return &GameRunner{
		Client:   NewClient(baseURL),
		MaxTurns: 500, // generous cap
	}
}

// Run plays a game between two providers and returns the result.
func (r *GameRunner) Run(ctx context.Context, gameID string, p0, p1 DecisionProvider, log io.Writer) (*GameResult, error) {
	result := &GameResult{
		GameID:    gameID,
		Decisions: make([]LoggedDecision, 0),
	}

	for turn := 0; turn < r.MaxTurns; turn++ {
		view0, _, err := r.Client.State(ctx, gameID, 0)
		if err != nil {
			result.Error = fmt.Errorf("turn %d: state: %w", turn, err)
			return result, result.Error
		}

		if finished := checkGameOver(result, view0, log); finished {
			return result, nil
		}

		// Run one turn for player 0
		if view0.CurrentTurn == 0 {
			err = r.runPlayerTurn(ctx, gameID, 0, p0, view0, log, result)
			if err != nil {
				result.Error = err
				return result, err
			}
			continue
		}

		// Run one turn for player 1
		view1, _, err := r.Client.State(ctx, gameID, 1)
		if err != nil {
			result.Error = fmt.Errorf("turn %d: state: %w", turn, err)
			return result, result.Error
		}

		// Game might have ended on player 0's previous turn — check after
		// the second state fetch too, otherwise we'd send another action
		// that the server rejects with 500 ("game is over").
		if finished := checkGameOver(result, view1, log); finished {
			return result, nil
		}

		if view1.CurrentTurn == 1 {
			err = r.runPlayerTurn(ctx, gameID, 1, p1, view1, log, result)
			if err != nil {
				result.Error = err
				return result, err
			}
			continue
		}

		// Neither player's turn? Shouldn't happen. Wait and retry.
		select {
		case <-ctx.Done():
			result.Error = ctx.Err()
			return result, ctx.Err()
		case <-time.After(PollInterval):
		}
		turn-- // don't count this as a turn
	}

	result.Error = fmt.Errorf("game did not terminate in %d polls", r.MaxTurns)
	return result, result.Error
}

// checkGameOver records the final state on result and returns true if the
// game has ended. Caller decides whether to keep going based on the return.
func checkGameOver(result *GameResult, view StateView, log io.Writer) bool {
	if view.Phase != "game_over" {
		return false
	}
	result.Winner = view.Winner
	result.Turns = view.Turn
	result.FinalScores = [2]int{view.You.Score, view.Opponent.Score}
	result.FinalState = view
	if log != nil {
		fmt.Fprintf(log, `{"event":"game_over","turn":%d,"winner":%d}`+"\n", view.Turn, view.Winner)
	}
	return true
}

func (r *GameRunner) runPlayerTurn(ctx context.Context, gameID string, playerIdx int, p DecisionProvider, view StateView, log io.Writer, result *GameResult) error {
	decision, err := p.Decide(ctx, view)
	if err != nil {
		return fmt.Errorf("decide: %w", err)
	}

	// Always record decision for replay/analysis
	result.Decisions = append(result.Decisions, LoggedDecision{
		Event:    "decision",
		State:    view,
		Decision: decision,
	})

	// Optionally write to log
	if log != nil {
		if err := LogDecision(log, view, decision); err != nil {
			return fmt.Errorf("log: %w", err)
		}
	}

	_, err = r.Client.Action(ctx, gameID, decision)
	if err != nil {
		// Tolerable race: NotYourTurn
		if IsNotYourTurn(err) {
			// Diagnostic: emit a one-line log so we can see when the runner
			// is silently swallowing a 409. Without this, a stuck game
			// (runner looping on NotYourTurn) looks identical to a slow game.
			if log != nil {
				fmt.Fprintf(log, `{"event":"action_rejected","turn":%d,"player":%d,"reason":"%s"}`+"\n",
					view.Turn, playerIdx, err.Error())
			}
			return nil // caller will retry
		}
		return fmt.Errorf("action: %w", err)
	}
	return nil
}