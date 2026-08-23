// Package testharness provides batch game running tests.
package testharness

import (
	"context"
	"testing"
	"time"
)

func TestBatchRunner_StubProviders(t *testing.T) {
	ctx := context.Background()

	prov0 := NewStubProvider(12345)
	prov1 := NewStubProvider(54321)

	metrics, err := RunBatch(ctx, BatchRunnerConfig{
		NumGames:       50,
		Provider0:      prov0,
		Provider1:      prov1,
		DeckComposition: map[string]int{"farmer": 15, "knight": 10},
		Concurrency:    4,
	})
	if err != nil {
		t.Fatalf("RunBatch: %v", err)
	}

	if metrics.TotalGames != 50 {
		t.Errorf("expected 50 games, got %d", metrics.TotalGames)
	}

	t.Logf("Games: %d, Avg turns: %.1f, Duration: %dms",
		metrics.TotalGames, metrics.AvgTurnsPerGame, metrics.GameDurationMs)
	t.Logf("Win rates: %v", metrics.WinRates)
	t.Logf("Score dist: min=%d max=%d mean=%.1f median=%.1f p90=%.1f",
		metrics.ScoreDistribution.Min, metrics.ScoreDistribution.Max,
		metrics.ScoreDistribution.Mean, metrics.ScoreDistribution.Median, metrics.ScoreDistribution.P90)
	t.Logf("Card plays: %v", metrics.CardPlayCounts)
	for card, wr := range metrics.CardWinRates {
		t.Logf("  %s: plays=%d wins=%d winRate=%.2f avgScore=%.1f",
			card, wr.Plays, wr.Wins, wr.WinRate, wr.AvgScore)
	}

	// Save metrics
	err = SaveMetrics(metrics, "/tmp/batch_metrics.json")
	if err != nil {
		t.Fatalf("SaveMetrics: %v", err)
	}
}

func TestBatchRunner_RuleProviders(t *testing.T) {
	ctx := context.Background()

	prov0 := NewRuleProvider("aggressive")
	prov1 := NewRuleProvider("conservative")

	metrics, err := RunBatch(ctx, BatchRunnerConfig{
		NumGames:       20,
		Provider0:      prov0,
		Provider1:      prov1,
		DeckComposition: map[string]int{"farmer": 15, "knight": 10},
		Concurrency:    2,
	})
	if err != nil {
		t.Fatalf("RunBatch: %v", err)
	}

	t.Logf("Aggressive vs Conservative: Games=%d, Avg turns=%.1f",
		metrics.TotalGames, metrics.AvgTurnsPerGame)
	t.Logf("Win rates: %v", metrics.WinRates)
	t.Logf("Card plays: %v", metrics.CardPlayCounts)
	for card, wr := range metrics.CardWinRates {
		t.Logf("  %s: plays=%d winRate=%.2f", card, wr.Plays, wr.WinRate)
	}

	err = SaveMetrics(metrics, "/tmp/batch_metrics_rule.json")
	if err != nil {
		t.Fatalf("SaveMetrics: %v", err)
	}
}

func TestBatchRunner_BalancedVsAggressive(t *testing.T) {
	ctx := context.Background()

	prov0 := NewRuleProvider("balanced")
	prov1 := NewRuleProvider("aggressive")

	metrics, err := RunBatch(ctx, BatchRunnerConfig{
		NumGames:       30,
		Provider0:      prov0,
		Provider1:      prov1,
		DeckComposition: map[string]int{"farmer": 15, "knight": 10},
		Concurrency:    3,
	})
	if err != nil {
		t.Fatalf("RunBatch: %v", err)
	}

	t.Logf("Balanced vs Aggressive: Games=%d, Avg turns=%.1f",
		metrics.TotalGames, metrics.AvgTurnsPerGame)
	t.Logf("Win rates: %v", metrics.WinRates)
	for card, wr := range metrics.CardWinRates {
		t.Logf("  %s: plays=%d winRate=%.2f avgScore=%.1f", card, wr.Plays, wr.WinRate, wr.AvgScore)
	}

	err = SaveMetrics(metrics, "/tmp/batch_metrics_balanced_vs_aggressive.json")
	if err != nil {
		t.Fatalf("SaveMetrics: %v", err)
	}
}

// Run a quick overnight-style test with more games
func TestBatchRunner_Overnight(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping overnight test in short mode")
	}

	ctx := context.Background()

	// New cards available: gardener, veteran, coach, farmer_lord, modifier_magnet
	// Test multiple matchups with varied deck compositions
	matchups := []struct {
		name    string
		p0      DecisionProvider
		p1      DecisionProvider
		games   int
		deck    map[string]int
		random  bool
	}{
		// Baseline: stub vs stub
		{"stub_vs_stub", NewStubProvider(111), NewStubProvider(222), 100, nil, true},
		// Rule provider matchups
		{"aggressive_vs_conservative", NewRuleProvider("aggressive"), NewRuleProvider("conservative"), 100, nil, true},
		{"balanced_vs_aggressive", NewRuleProvider("balanced"), NewRuleProvider("aggressive"), 100, nil, true},
		// New provider matchups
		{"tempo_vs_aggressive", NewTempoProvider(777), NewRuleProvider("aggressive"), 100, nil, true},
		{"value_vs_aggressive", NewValueProvider(888), NewRuleProvider("aggressive"), 100, nil, true},
		{"synergy_vs_aggressive", NewCardSynergyProvider(999), NewRuleProvider("aggressive"), 100, nil, true},
		// New card matchups with randomized decks
		{"mixed_deck_balanced", NewRuleProvider("balanced"), NewRuleProvider("balanced"), 100,
			map[string]int{"farmer": 12, "knight": 8, "gardener": 3, "veteran": 3, "coach": 2, "farmer_lord": 2}, true},
		{"new_cards_aggressive", NewRuleProvider("aggressive"), NewRuleProvider("conservative"), 100,
			map[string]int{"farmer": 10, "knight": 10, "gardener": 4, "veteran": 4, "coach": 2}, false},
		{"all_new_cards_stub", NewStubProvider(333), NewStubProvider(444), 100,
			map[string]int{"farmer": 10, "knight": 10, "gardener": 5, "veteran": 5, "coach": 5, "farmer_lord": 3, "modifier_magnet": 2}, false},
		// New provider vs new provider
		{"tempo_vs_value", NewTempoProvider(1111), NewValueProvider(2222), 100, nil, true},
		{"synergy_vs_tempo", NewCardSynergyProvider(3333), NewTempoProvider(4444), 100, nil, true},
	}

	for _, m := range matchups {
		t.Run(m.name, func(t *testing.T) {
			start := time.Now()
			deck := m.deck
			if deck == nil {
				deck = map[string]int{"farmer": 15, "knight": 10}
			}
			metrics, err := RunBatch(ctx, BatchRunnerConfig{
				NumGames:          m.games,
				Provider0:         m.p0,
				Provider1:         m.p1,
				DeckComposition:   deck,
				Concurrency:       4,
				RandomizeDecks:    m.random,
			})
			if err != nil {
				t.Fatalf("RunBatch: %v", err)
			}
			duration := time.Since(start)

			t.Logf("%s: %d games in %v (%.1f games/sec)",
				m.name, metrics.TotalGames, duration, float64(metrics.TotalGames)/duration.Seconds())
			t.Logf("  Win rates: %v", metrics.WinRates)
			t.Logf("  Avg turns: %.1f", metrics.AvgTurnsPerGame)
			t.Logf("  Score dist: mean=%.1f median=%.1f p90=%.1f",
				metrics.ScoreDistribution.Mean, metrics.ScoreDistribution.Median, metrics.ScoreDistribution.P90)
			t.Logf("  Card plays: %v", metrics.CardPlayCounts)
			for card, wr := range metrics.CardWinRates {
				t.Logf("  %s: plays=%d winRate=%.2f avgScore=%.1f", card, wr.Plays, wr.WinRate, wr.AvgScore)
			}

			err = SaveMetrics(metrics, "/tmp/batch_metrics_"+m.name+".json")
			if err != nil {
				t.Fatalf("SaveMetrics: %v", err)
			}
		})
	}
}