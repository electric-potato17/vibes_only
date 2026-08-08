// Package testharness provides a framework for running automated game tests
// with pluggable decision providers and evaluators.
package testharness

import (
	"context"
	"encoding/json"
	"io"
)

// Decision is one move the provider chose. We log every Decision so the trace
// can be replayed. The chosen action has the same shape as the API action
// payload (player + type + payload).
type Decision struct {
	Turn   int            `json:"turn"`
	Player int            `json:"player"`
	Type   string         `json:"type"`
	Payload map[string]any `json:"payload,omitempty"`
}

// StateView is a minimal view of the game state the provider needs to decide.
type StateView struct {
	GameID      string   `json:"game_id"`
	Turn        int      `json:"turn"`
	Phase       string   `json:"phase"`
	CurrentTurn int      `json:"current_turn"`
	DeckLeft    int      `json:"deck_remaining"`
	Winner      int      `json:"winner"`
	You         SideView `json:"you"`
	Opponent    SideView `json:"opponent"`
}

type SideView struct {
	Hand      []CardView `json:"hand"`
	Board     []CardView `json:"board"`
	Score     int        `json:"score"`
	PlaysUsed int        `json:"plays_used"`
	MaxPlays  int        `json:"max_plays"`
}

type CardView struct {
	Key      string `json:"key"`
	Duration int    `json:"duration"`
	TmpScore int    `json:"tmp_score"`
}

// DecisionProvider picks the next action given the current state.
// Implementations should be deterministic from (seed, state) where possible.
type DecisionProvider interface {
	Decide(ctx context.Context, view StateView) (Decision, error)
}

// LoggedDecision is a decision with its associated state, for JSONL logging.
type LoggedDecision struct {
	Event    string    `json:"event"`
	State    StateView `json:"state"`
	Decision Decision  `json:"decision"`
}

// LogDecision writes one JSONL line summarizing the state and the decision.
func LogDecision(w io.Writer, view StateView, d Decision) error {
	entry := LoggedDecision{
		Event:    "decision",
		State:    view,
		Decision: d,
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}

// GameResult captures the outcome of a game for evaluation.
type GameResult struct {
	GameID      string
	Winner      int          // -1 = draw, 0 or 1 = player index
	Turns       int
	FinalScores [2]int
	FinalState  StateView
	Decisions   []LoggedDecision // full trace
	Error       error          // non-nil if game failed
}