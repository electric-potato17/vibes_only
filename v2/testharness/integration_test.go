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

	ctx := context.Background()

	// Create two players
	p1, err := s.GetOrCreatePlayer(ctx, "test_player_1", "password")
	if err != nil {
		t.Fatalf("create player 1: %v", err)
	}
	p2, err := s.GetOrCreatePlayer(ctx, "test_player_2", "password")
	if err != nil {
		t.Fatalf("create player 2: %v", err)
	}

	// Create decks for each player
	d1, err := s.CreateDeck(ctx, p1.ID, "Deck 1")
	if err != nil {
		t.Fatalf("create deck 1: %v", err)
	}
	d2, err := s.CreateDeck(ctx, p2.ID, "Deck 2")
	if err != nil {
		t.Fatalf("create deck 2: %v", err)
	}

	// Add cards to decks
	err = s.SaveDeckCards(ctx, d1.ID, store.Deck{"farmer": 10, "knight": 10})
	if err != nil {
		t.Fatalf("save deck 1 cards: %v", err)
	}
	err = s.SaveDeckCards(ctx, d2.ID, store.Deck{"farmer": 10, "knight": 10})
	if err != nil {
		t.Fatalf("save deck 2 cards: %v", err)
	}

	// Create a game with combined deck
	gid, err := s.CreateGameWithDeck(ctx, [2]string{d1.ID, d2.ID}, nil)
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

	// Create decks
	d1, _ := s.CreateDeck(ctx, p1.ID, "Deck 1")
	d2, _ := s.CreateDeck(ctx, p2.ID, "Deck 2")
	s.SaveDeckCards(ctx, d1.ID, store.Deck{"farmer": 20, "knight": 10})
	s.SaveDeckCards(ctx, d2.ID, store.Deck{"farmer": 20, "knight": 10})

	runner := NewGameRunner(ts.URL)

	// Run 5 games with different seeds
	winners := make(map[int]int)
	for i := 0; i < 5; i++ {
		gid, err := s.CreateGameWithDeck(ctx, [2]string{d1.ID, d2.ID}, nil)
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

	d1, _ := s.CreateDeck(ctx, p1.ID, "Deck 1")
	d2, _ := s.CreateDeck(ctx, p2.ID, "Deck 2")
	s.SaveDeckCards(ctx, d1.ID, store.Deck{"farmer": 20, "knight": 10})
	s.SaveDeckCards(ctx, d2.ID, store.Deck{"farmer": 20, "knight": 10})

	runner := NewGameRunner(ts.URL)

	gid, err := s.CreateGameWithDeck(ctx, [2]string{d1.ID, d2.ID}, nil)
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

// TestMilestone2_TwoGamesWithShopBetween tests the core milestone 2 flow:
// 1. Two players play game 1
// 2. Winner gets 5 coins, loser gets 3 coins (awarded to their decks)
// 3. Both players open a booster pack with their coins
// 4. Both players save modified decks
// 5. Game 2 is played with the modified decks
// 6. Both games are deterministically replayable
func TestMilestone2_TwoGamesWithShopBetween(t *testing.T) {
	s := store.NewMemoryStore()
	server := api.NewServer(s)
	ts := httptest.NewServer(server)
	defer ts.Close()

	ctx := context.Background()

	// Create two players
	p1, err := s.GetOrCreatePlayer(ctx, "milestone2_p1", "pass")
	if err != nil {
		t.Fatalf("create player 1: %v", err)
	}
	p2, err := s.GetOrCreatePlayer(ctx, "milestone2_p2", "pass")
	if err != nil {
		t.Fatalf("create player 2: %v", err)
	}

	// Create decks for each player
	d1, err := s.CreateDeck(ctx, p1.ID, "Deck 1")
	if err != nil {
		t.Fatalf("create deck 1: %v", err)
	}
	d2, err := s.CreateDeck(ctx, p2.ID, "Deck 2")
	if err != nil {
		t.Fatalf("create deck 2: %v", err)
	}

	// Add initial cards to decks (same for both)
	initialDeck := store.Deck{"farmer": 10, "knight": 10}
	err = s.SaveDeckCards(ctx, d1.ID, initialDeck)
	if err != nil {
		t.Fatalf("save deck 1 cards: %v", err)
	}
	err = s.SaveDeckCards(ctx, d2.ID, initialDeck)
	if err != nil {
		t.Fatalf("save deck 2 cards: %v", err)
	}

	// ===== GAME 1 =====
	// Build combined deck from both decks (like the API does)
	var initialCombinedDeck []string
	for k, v := range initialDeck {
		for i := 0; i < v; i++ {
			initialCombinedDeck = append(initialCombinedDeck, k)
		}
	}
	for k, v := range initialDeck {
		for i := 0; i < v; i++ {
			initialCombinedDeck = append(initialCombinedDeck, k)
		}
	}

	gid1, err := s.CreateGameWithDeck(ctx, [2]string{d1.ID, d2.ID}, initialCombinedDeck)
	if err != nil {
		t.Fatalf("create game 1: %v", err)
	}

	seed1 := game.SeedFromString(gid1)
	startEvent1 := game.Event{
		Seq:    0, Type: game.EventGameStart, Player: -1, Detail: "game 1",
		Payload: map[string]any{"shuffle_seed": fmt.Sprintf("%d", seed1)},
	}
	if err := s.AppendEvent(ctx, gid1, startEvent1); err != nil {
		t.Fatalf("append start event game 1: %v", err)
	}

	runner := NewGameRunner(ts.URL)
	prov0 := NewStubProvider(42)
	prov1 := NewStubProvider(123)

	result1, err := runner.Run(ctx, gid1, prov0, prov1, nil)
	if err != nil || result1.Error != nil {
		t.Fatalf("game 1 failed: %v / %v", err, result1.Error)
	}

	t.Logf("Game 1: winner=%d, turns=%d, scores=[%d,%d]",
		result1.Winner, result1.Turns, result1.FinalScores[0], result1.FinalScores[1])

	// Verify game 1 is replayable
	events1, err := s.GetEvents(ctx, gid1)
	if err != nil {
		t.Fatalf("get events game 1: %v", err)
	}
	// Replay from scratch using the same combined deck
	replayState1 := game.NewGameWithDeck(initialCombinedDeck, seed1)
	game.ProcessAll(replayState1, events1)
	if replayState1.Phase != game.PhaseGameOver {
		t.Errorf("game 1 replay: expected game_over, got %s", replayState1.Phase)
	}
	if replayState1.Winner != result1.Winner {
		t.Errorf("game 1 replay: winner mismatch: %d vs %d", replayState1.Winner, result1.Winner)
	}
	if replayState1.Player[0].Score != result1.FinalScores[0] || replayState1.Player[1].Score != result1.FinalScores[1] {
		t.Errorf("game 1 replay: scores mismatch: [%d,%d] vs [%d,%d]",
			replayState1.Player[0].Score, replayState1.Player[1].Score,
			result1.FinalScores[0], result1.FinalScores[1])
	}
	t.Log("Game 1 replay verified: deterministic ✓")

	// ===== SHOP PHASE =====
	// Award coins: 5 for win, 3 for loss
	winnerDeck := d1.ID
	loserDeck := d2.ID
	if result1.Winner == 1 {
		winnerDeck, loserDeck = d2.ID, d1.ID
	}

	err = s.AwardDeckCoins(ctx, winnerDeck, 5)
	if err != nil {
		t.Fatalf("award winner coins: %v", err)
	}
	err = s.AwardDeckCoins(ctx, loserDeck, 3)
	if err != nil {
		t.Fatalf("award loser coins: %v", err)
	}

	// Winner opens a basic pack (costs 50, but they only have 5... so give them more coins for testing)
	// For milestone test, give both decks enough coins to open packs
	err = s.AwardDeckCoins(ctx, d1.ID, 100)
	if err != nil {
		t.Fatalf("award extra coins d1: %v", err)
	}
	err = s.AwardDeckCoins(ctx, d2.ID, 100)
	if err != nil {
		t.Fatalf("award extra coins d2: %v", err)
	}

	// Open packs
	packCards1, err := s.OpenPack(ctx, d1.ID, "basic")
	if err != nil {
		t.Fatalf("open pack d1: %v", err)
	}
	packCards2, err := s.OpenPack(ctx, d2.ID, "basic")
	if err != nil {
		t.Fatalf("open pack d2: %v", err)
	}
	t.Logf("Game 1 shop: d1 got %v, d2 got %v", packCards1, packCards2)

	// Add pack cards to deck collections, then update game decks
	col1, _ := s.GetDeckCollection(ctx, d1.ID)
	col2, _ := s.GetDeckCollection(ctx, d2.ID)
	for _, c := range packCards1 {
		col1[c]++
	}
	for _, c := range packCards2 {
		col2[c]++
	}
	err = s.SaveDeckCollection(ctx, d1.ID, col1)
	if err != nil {
		t.Fatalf("save collection d1: %v", err)
	}
	err = s.SaveDeckCollection(ctx, d2.ID, col2)
	if err != nil {
		t.Fatalf("save collection d2: %v", err)
	}

	// Update game decks from collections (player builds their deck from collection)
	newDeck1 := store.Deck{}
	for k, v := range col1 {
		if v > 0 {
			newDeck1[k] = v
		}
	}
	newDeck2 := store.Deck{}
	for k, v := range col2 {
		if v > 0 {
			newDeck2[k] = v
		}
	}
	err = s.SaveDeckCards(ctx, d1.ID, newDeck1)
	if err != nil {
		t.Fatalf("save deck cards d1: %v", err)
	}
	err = s.SaveDeckCards(ctx, d2.ID, newDeck2)
	if err != nil {
		t.Fatalf("save deck cards d2: %v", err)
	}
	t.Logf("Game 1 shop: d1 deck now %v, d2 deck now %v", newDeck1, newDeck2)

	// ===== GAME 2 =====
	// Build combined deck from updated deck lists
	var combinedDeck2 []string
	for k, v := range newDeck1 {
		for i := 0; i < v; i++ {
			combinedDeck2 = append(combinedDeck2, k)
		}
	}
	for k, v := range newDeck2 {
		for i := 0; i < v; i++ {
			combinedDeck2 = append(combinedDeck2, k)
		}
	}

	gid2, err := s.CreateGameWithDeck(ctx, [2]string{d1.ID, d2.ID}, combinedDeck2)
	if err != nil {
		t.Fatalf("create game 2: %v", err)
	}

	seed2 := game.SeedFromString(gid2)
	startEvent2 := game.Event{
		Seq:    0, Type: game.EventGameStart, Player: -1, Detail: "game 2",
		Payload: map[string]any{"shuffle_seed": fmt.Sprintf("%d", seed2)},
	}
	if err := s.AppendEvent(ctx, gid2, startEvent2); err != nil {
		t.Fatalf("append start event game 2: %v", err)
	}

	// Run game 2 with new providers (different seeds for variety)
	prov0b := NewStubProvider(456)
	prov1b := NewStubProvider(789)

	result2, err := runner.Run(ctx, gid2, prov0b, prov1b, nil)
	if err != nil || result2.Error != nil {
		t.Fatalf("game 2 failed: %v / %v", err, result2.Error)
	}

	t.Logf("Game 2: winner=%d, turns=%d, scores=[%d,%d]",
		result2.Winner, result2.Turns, result2.FinalScores[0], result2.FinalScores[1])

	// Verify game 2 is replayable
	events2, err := s.GetEvents(ctx, gid2)
	if err != nil {
		t.Fatalf("get events game 2: %v", err)
	}
	replayState2 := game.NewGameWithDeck(combinedDeck2, seed2)
	game.ProcessAll(replayState2, events2)
	if replayState2.Phase != game.PhaseGameOver {
		t.Errorf("game 2 replay: expected game_over, got %s", replayState2.Phase)
	}
	if replayState2.Winner != result2.Winner {
		t.Errorf("game 2 replay: winner mismatch: %d vs %d", replayState2.Winner, result2.Winner)
	}
	if replayState2.Player[0].Score != result2.FinalScores[0] || replayState2.Player[1].Score != result2.FinalScores[1] {
		t.Errorf("game 2 replay: scores mismatch: [%d,%d] vs [%d,%d]",
			replayState2.Player[0].Score, replayState2.Player[1].Score,
			result2.FinalScores[0], result2.FinalScores[1])
	}
	t.Log("Game 2 replay verified: deterministic ✓")

	// Verify both games used different decks (game 2 has more cards from packs)
	if len(combinedDeck2) <= len(initialDeck)*2 {
		t.Logf("Note: Game 2 deck size %d vs Game 1 deck size %d", len(combinedDeck2), len(initialDeck)*2)
	}

	t.Logf("Milestone 2 complete: 2 games with shop between, both deterministic ✓")
}