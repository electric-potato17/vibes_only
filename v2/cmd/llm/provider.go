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
	"github.com/phil/cardgame/v2/testharness"
)

// Re-export testharness types to avoid duplication.
type (
	Decision       = testharness.Decision
	StateView      = testharness.StateView
	SideView       = testharness.SideView
	CardView       = testharness.CardView
	DecisionProvider = testharness.DecisionProvider
	LoggedDecision = testharness.LoggedDecision
	GameResult     = testharness.GameResult
)