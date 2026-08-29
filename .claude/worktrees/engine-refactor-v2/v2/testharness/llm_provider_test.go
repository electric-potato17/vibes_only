// Package testharness provides built-in decision providers for testing.
package testharness

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLLMProvider_Ollama runs a single game using a local ollama model.
// This test is gated by the LLM_TEST=1 environment variable to avoid
// running in CI or without a local LLM server.
func TestLLMProvider_Ollama(t *testing.T) {
	if os.Getenv("LLM_TEST") != "1" {
		t.Skip("LLM_TEST=1 not set, skipping LLM integration test")
	}

	ctx := context.Background()

	// Create LLM provider pointing at local ollama
	provider, err := NewLLMProvider(LLMProviderConfig{
		BaseURL: "http://localhost:11434/v1",
		Model:   "glm-4.7-flash:latest",
		Timeout: 60 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewLLMProvider: %v", err)
	}

	// Create stub provider for opponent
	stub := NewStubProvider(12345)

	// Run a single game using the batch runner
	metrics, err := RunBatch(ctx, BatchRunnerConfig{
		NumGames:        1,
		Provider0:       provider,
		Provider1:       stub,
		Concurrency:     1,
		DeckComposition: map[string]int{"farmer": 15, "knight": 10},
		RandomSeed:      42,
	})
	if err != nil {
		t.Fatalf("RunBatch: %v", err)
	}

	if metrics.TotalGames != 1 {
		t.Fatalf("expected 1 game, got %d", metrics.TotalGames)
	}

	t.Logf("Game completed: winner=%d, turns=%.1f, duration=%dms",
		metrics.WinRates[0]+metrics.WinRates[1], metrics.AvgTurnsPerGame, metrics.GameDurationMs)
	t.Logf("Score distribution: min=%d max=%d mean=%.1f",
		metrics.ScoreDistribution.Min, metrics.ScoreDistribution.Max, metrics.ScoreDistribution.Mean)
}

// TestLLMProvider_LMStudio runs a single game using LM Studio's OpenAI-compatible server.
// Gated by LLM_TEST=1 and LM_STUDIO=1 environment variables.
func TestLLMProvider_LMStudio(t *testing.T) {
	if os.Getenv("LLM_TEST") != "1" || os.Getenv("LM_STUDIO") != "1" {
		t.Skip("LLM_TEST=1 and LM_STUDIO=1 not set, skipping LM Studio test")
	}

	ctx := context.Background()

	provider, err := NewLLMProvider(LLMProviderConfig{
		BaseURL: "http://localhost:1234/v1",
		Model:   "local-model", // LM Studio serves whatever model is loaded
		Timeout: 60 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewLLMProvider: %v", err)
	}

	stub := NewStubProvider(54321)

	metrics, err := RunBatch(ctx, BatchRunnerConfig{
		NumGames:        1,
		Provider0:       provider,
		Provider1:       stub,
		Concurrency:     1,
		DeckComposition: map[string]int{"farmer": 15, "knight": 10},
		RandomSeed:      42,
	})
	if err != nil {
		t.Fatalf("RunBatch: %v", err)
	}

	if metrics.TotalGames != 1 {
		t.Fatalf("expected 1 game, got %d", metrics.TotalGames)
	}

	t.Logf("Game completed: winner=%d, turns=%.1f, duration=%dms",
		metrics.WinRates[0]+metrics.WinRates[1], metrics.AvgTurnsPerGame, metrics.GameDurationMs)
}

// TestLLMProvider_TwoLLMs runs a game with LLM vs LLM.
// Gated by LLM_TEST=1 and TWO_LLMS=1.
func TestLLMProvider_TwoLLMs(t *testing.T) {
	if os.Getenv("LLM_TEST") != "1" || os.Getenv("TWO_LLMS") != "1" {
		t.Skip("LLM_TEST=1 and TWO_LLMS=1 not set, skipping LLM vs LLM test")
	}

	ctx := context.Background()

	p0, err := NewLLMProvider(LLMProviderConfig{
		BaseURL: "http://localhost:11434/v1",
		Model:   "glm-4.7-flash:latest",
		Timeout: 60 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewLLMProvider p0: %v", err)
	}

	p1, err := NewLLMProvider(LLMProviderConfig{
		BaseURL: "http://localhost:11434/v1",
		Model:   "glm-4.7-flash:latest",
		Timeout: 60 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewLLMProvider p1: %v", err)
	}

	metrics, err := RunBatch(ctx, BatchRunnerConfig{
		NumGames:        1,
		Provider0:       p0,
		Provider1:       p1,
		Concurrency:     1,
		DeckComposition: map[string]int{"farmer": 15, "knight": 10},
		RandomSeed:      42,
	})
	if err != nil {
		t.Fatalf("RunBatch: %v", err)
	}

	if metrics.TotalGames != 1 {
		t.Fatalf("expected 1 game, got %d", metrics.TotalGames)
	}

	t.Logf("LLM vs LLM game completed: turns=%.1f, duration=%dms",
		metrics.AvgTurnsPerGame, metrics.GameDurationMs)
}