// Package main is the llm CLI: a play-loop client that drives a v2 game via
// the HTTP API. The "decision" of what action to take is delegated to a
// DecisionProvider — the stub provider picks actions deterministically from
// a seeded RNG, and a real LLM provider (Claude, OpenAI, etc.) can be
// plugged in by satisfying the same interface.
//
// All decisions are logged in JSONL to stdout so the trace can be replayed
// or fed to a model later for training.
package main

import (
	"context"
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
// It mirrors the JSON the API returns, but with only the fields a decision
// function needs — keeps providers focused.
type StateView struct {
	GameID      string  `json:"game_id"`
	Turn        int     `json:"turn"`
	Phase       string  `json:"phase"`
	CurrentTurn int     `json:"current_turn"`
	DeckLeft    int     `json:"deck_remaining"`
	Winner      int     `json:"winner"`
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
// Implementations should be deterministic from (seed, state) where possible —
// the stub provider is; an LLM provider typically isn't.
type DecisionProvider interface {
	Decide(ctx context.Context, view StateView) (Decision, error)
}