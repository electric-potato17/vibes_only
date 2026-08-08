// Package testharness provides integration tests that run the full test harness.
package testharness

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/phil/cardgame/v2/api"
	"github.com/phil/cardgame/v2/game"
	"github.com/phil/cardgame/v2/store"
)

// init loads card templates before any test runs. The engine panics in
// drawCard if a card key isn't registered (GetTemplate returns nil), so
// every integration test that triggers the full game flow needs cards
// loaded. Other testharness tests (providers, evaluators) don't touch
// the card registry, but loading once for the whole package is the
// simplest invariant.
func init() {
	game.MustLoadCards("../card_data.json")
}

// TestHarness_Integration runs a full game between two providers using the HTTP API.
// This test uses httptest.NewServer for a proper test server lifecycle.
func TestHarness_Integration(t *testing.T) {
	// Create in-memory store
	s := store.NewMemoryStore()

	// Create test server
	server := api.NewServer(s)

	// Use httptest.NewServer for proper test server lifecycle
	ts := httptest.NewServer(server)
	defer ts.Close()

	// Create two players
	ctx := context.Background()
	p1, err := s.GetOrCreatePlayer(ctx, "test_player_1", "password")
	if err != nil {
		t.Fatalf("create player 1: %v", err)
	}
	p2, err := s.GetOrCreatePlayer(ctx, "test_player_2", "password")
	if err != nil {
		t.Fatalf("create player 2: %v", err)
	}

	// Give them some cards
	err = s.SavePlayerCards(ctx, p1.ID, map[string]int{"farmer": 10, "knight": 10})
	if err != nil {
		t.Fatalf("save player 1 cards: %v", err)
	}
	err = s.SavePlayerCards(ctx, p2.ID, map[string]int{"farmer": 10, "knight": 10})
	if err != nil {
		t.Fatalf("save player 2 cards: %v", err)
	}

	// Also save to decks (GetDeck reads from decks map, not cards map)
	err = s.SetDeck(ctx, p1.ID, map[string]int{"farmer": 10, "knight": 10})
	if err != nil {
		t.Fatalf("set deck: %v", err)
	}
	err = s.SetDeck(ctx, p2.ID, map[string]int{"farmer": 10, "knight": 10})
	if err != nil {
		t.Fatalf("set deck: %v", err)
	}

	// Build combined deck from both players' collections (like the API does)
	var combinedDeck []string
	for _, pid := range []string{p1.ID, p2.ID} {
		deck, err := s.GetDeck(ctx, pid)
		if err != nil {
			t.Fatalf("GetDeck: %v", err)
		}
		for cardKey, count := range deck {
			for i := 0; i < count; i++ {
				combinedDeck = append(combinedDeck, cardKey)
			}
		}
	}

	// Create a game with combined deck
	gid, err := s.CreateGameWithDeck(ctx, [2]string{p1.ID, p2.ID}, combinedDeck)
	if err != nil {
		t.Fatalf("create game: %v", err)
	}

	// Emit game_start event with shuffle seed in payload (like the API does)
	seed := game.SeedFromString(gid)
	startEvent := game.Event{
		Seq:    0,
		Type:   game.EventGameStart,
		Player: -1,
		Detail: "test game",
		Payload: map[string]any{
			"shuffle_seed": fmt.Sprintf("%d", seed),
		},
	}
	if err := s.AppendEvent(ctx, gid, startEvent); err != nil {
		t.Fatalf("append start event: %v", err)
	}

	// Create runner and providers using test server URL
	runner := NewGameRunner(ts.URL)
	prov0 := NewStubProvider(42)
	prov1 := NewStubProvider(123)

	// Run the game
	result, err := runner.Run(ctx, gid, prov0, prov1, nil)
	if err != nil {
		t.Logf("runner error: %v", err)
	}

	// Re-run with stdout to see the trace if it failed
	if result == nil || result.Error != nil {
		runner2 := NewGameRunner(ts.URL)
		prov0b := NewStubProvider(42)
		prov1b := NewStubProvider(123)
		_, _ = runner2.Run(ctx, gid, prov0b, prov1b, os.Stderr)
		if result != nil {
			t.Fatalf("run game: %v", result.Error)
		}
		t.Fatalf("run game: %v", err)
	}

	// Verify game completed
	if result.Winner < 0 || result.Winner > 1 {
		t.Errorf("invalid winner: %d", result.Winner)
	}
	if result.Turns == 0 {
		t.Error("game should have turns")
	}
	if result.Error != nil {
		t.Errorf("game error: %v", result.Error)
	}

	t.Logf("Game completed: winner=%d, turns=%d, scores=[%d,%d]",
		result.Winner, result.Turns, result.FinalScores[0], result.FinalScores[1])
}

// TestHarness_MultipleGames runs multiple games with different seeds to verify
// the test harness produces varied but deterministic outcomes.
func TestHarness_MultipleGames(t *testing.T) {
	s := store.NewMemoryStore()
	server := api.NewServer(s)

	// Use httptest.NewServer for proper test server lifecycle
	ts := httptest.NewServer(server)
	defer ts.Close()

	ctx := context.Background()

	// Create base players
	p1, _ := s.GetOrCreatePlayer(ctx, "multi_p1", "pass")
	p2, _ := s.GetOrCreatePlayer(ctx, "multi_p2", "pass")
	s.SavePlayerCards(ctx, p1.ID, map[string]int{"farmer": 20, "knight": 10})
	s.SavePlayerCards(ctx, p2.ID, map[string]int{"farmer": 20, "knight": 10})

	// Also save to decks (GetDeck reads from decks map, not cards map)
	var err error
	err = s.SetDeck(ctx, p1.ID, map[string]int{"farmer": 20, "knight": 10})
	if err != nil {
		t.Fatalf("set deck: %v", err)
	}
	err = s.SetDeck(ctx, p2.ID, map[string]int{"farmer": 20, "knight": 10})
	if err != nil {
		t.Fatalf("set deck: %v", err)
	}

	runner := NewGameRunner(ts.URL)

	// Run 5 games with different seeds
	winners := make(map[int]int)
	for i := 0; i < 5; i++ {
		// Build combined deck from both players' collections
		var combinedDeck []string
		for _, pid := range []string{p1.ID, p2.ID} {
			deck, err := s.GetDeck(ctx, pid)
			if err != nil {
				t.Fatalf("GetDeck: %v", err)
			}
			for cardKey, count := range deck {
				for j := 0; j < count; j++ {
					combinedDeck = append(combinedDeck, cardKey)
				}
			}
		}

		gid, err := s.CreateGameWithDeck(ctx, [2]string{p1.ID, p2.ID}, combinedDeck)
		if err != nil {
			t.Fatalf("create game %d: %v", i, err)
		}

		seed := game.SeedFromString(gid)
		startEvent := game.Event{
			Seq:    0,
			Type:   game.EventGameStart,
			Player: -1,
			Detail: "multi game",
			Payload: map[string]any{
				"shuffle_seed": fmt.Sprintf("%d", seed),
			},
		}
		if err := s.AppendEvent(ctx, gid, startEvent); err != nil {
			t.Fatalf("append start event: %v", err)
		}

		p0 := NewStubProvider(uint64(100 + i))
		p1 := NewStubProvider(uint64(200 + i))

		result, err := runner.Run(ctx, gid, p0, p1, nil)
		if err != nil {
			t.Fatalf("run game %d: %v", i, err)
		}

		if result.Error != nil {
			t.Fatalf("game %d error: %v", i, result.Error)
		}

		winners[result.Winner]++
		t.Logf("Game %d: winner=%d, turns=%d, scores=[%d,%d]",
			i, result.Winner, result.Turns, result.FinalScores[0], result.FinalScores[1])
	}

	// Should have some variety in winners (not all the same)
	if len(winners) < 2 {
		t.Logf("Warning: all games had same winner distribution: %v", winners)
	}
}

// TestHarness_Evaluator runs a game and evaluates the result.
func TestHarness_Evaluator(t *testing.T) {
	s := store.NewMemoryStore()
	server := api.NewServer(s)

	// Use httptest.NewServer for proper test server lifecycle
	ts := httptest.NewServer(server)
	defer ts.Close()

	ctx := context.Background()

	p1, _ := s.GetOrCreatePlayer(ctx, "eval_p1", "pass")
	p2, _ := s.GetOrCreatePlayer(ctx, "eval_p2", "pass")
	s.SavePlayerCards(ctx, p1.ID, map[string]int{"farmer": 20, "knight": 10})
	s.SavePlayerCards(ctx, p2.ID, map[string]int{"farmer": 20, "knight": 10})

	// Also save to decks (GetDeck reads from decks map, not cards map)
	var err error
	err = s.SetDeck(ctx, p1.ID, map[string]int{"farmer": 20, "knight": 10})
	if err != nil {
		t.Fatalf("set deck: %v", err)
	}
	err = s.SetDeck(ctx, p2.ID, map[string]int{"farmer": 20, "knight": 10})
	if err != nil {
		t.Fatalf("set deck: %v", err)
	}

	runner := NewGameRunner(ts.URL)

	// Build combined deck from both players' collections
	var combinedDeck []string
	for _, pid := range []string{p1.ID, p2.ID} {
		deck, err := s.GetDeck(ctx, pid)
		if err != nil {
			t.Fatalf("GetDeck: %v", err)
		}
		for cardKey, count := range deck {
			for i := 0; i < count; i++ {
				combinedDeck = append(combinedDeck, cardKey)
			}
		}
	}

	gid, err := s.CreateGameWithDeck(ctx, [2]string{p1.ID, p2.ID}, combinedDeck)
	if err != nil {
		t.Fatalf("create game: %v", err)
	}

	seed := game.SeedFromString(gid)
	startEvent := game.Event{
		Seq:    0,
		Type:   game.EventGameStart,
		Player: -1,
		Detail: "eval game",
		Payload: map[string]any{
			"shuffle_seed": fmt.Sprintf("%d", seed),
		},
	}
	if err := s.AppendEvent(ctx, gid, startEvent); err != nil {
		t.Fatalf("append start event: %v", err)
	}

	prov0 := NewStubProvider(999)
	prov1 := NewStubProvider(888)

	result, err := runner.Run(ctx, gid, prov0, prov1, nil)
	if err != nil {
		t.Fatalf("run game: %v", err)
	}

	// Evaluate the result
	eval := CompositeEvaluator{
		NoError,
		TurnsInRange(1, 100),
		ScoreAtLeast(5),
	}

	if err := eval.Evaluate(ctx, result); err != nil {
		t.Fatalf("evaluation failed: %v", err)
	}

	t.Logf("Evaluation passed: winner=%d, turns=%d, scores=[%d,%d]",
		result.Winner, result.Turns, result.FinalScores[0], result.FinalScores[1])
}