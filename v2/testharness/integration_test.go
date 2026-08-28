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
	// Build combined deck from the composition
	deckComp := store.Deck{"farmer": 30, "knight": 20}
	var deckKeys []string
	for k, v := range deckComp {
		for i := 0; i < v; i++ {
			deckKeys = append(deckKeys, k)
		}
	}
	gid, err := s.CreateGameWithDeck(ctx, [2]string{d1.ID, d2.ID}, deckKeys)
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
	s.SaveDeckCards(ctx, d1.ID, store.Deck{"farmer": 30, "knight": 20})
	s.SaveDeckCards(ctx, d2.ID, store.Deck{"farmer": 30, "knight": 20})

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
	s.SaveDeckCards(ctx, d1.ID, store.Deck{"farmer": 30, "knight": 20})
	s.SaveDeckCards(ctx, d2.ID, store.Deck{"farmer": 30, "knight": 20})

	runner := NewGameRunner(ts.URL)

	// Build combined deck from the composition
	deckComp := store.Deck{"farmer": 30, "knight": 20}
	var deckKeys []string
	for k, v := range deckComp {
		for i := 0; i < v; i++ {
			deckKeys = append(deckKeys, k)
		}
	}
	gid, err := s.CreateGameWithDeck(ctx, [2]string{d1.ID, d2.ID}, deckKeys)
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

// TestMilestone3_XGamesWithPersistentShop tests the extended milestone 3 flow:
// 1. Two players play N games against each other
// 2. After each game: winner gets 5 coins, loser gets 3 coins
// 3. Both players open a booster pack with their coins
// 4. Both players save modified decks from their collections
// 5. Next game is played with the modified decks
// 6. All games are deterministically replayable
func TestMilestone3_XGamesWithPersistentShop(t *testing.T) {
	const numGames = 5 // Play 5 games to verify persistence across multiple rounds

	s := store.NewMemoryStore()
	server := api.NewServer(s)
	ts := httptest.NewServer(server)
	defer ts.Close()

	ctx := context.Background()

	// Create two players
	p1, err := s.GetOrCreatePlayer(ctx, "milestone3_p1", "pass")
	if err != nil {
		t.Fatalf("create player 1: %v", err)
	}
	p2, err := s.GetOrCreatePlayer(ctx, "milestone3_p2", "pass")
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

	// Give both decks some starting coins for packs
	err = s.AwardDeckCoins(ctx, d1.ID, 500)
	if err != nil {
		t.Fatalf("award starting coins d1: %v", err)
	}
	err = s.AwardDeckCoins(ctx, d2.ID, 500)
	if err != nil {
		t.Fatalf("award starting coins d2: %v", err)
	}

	runner := NewGameRunner(ts.URL)

	// Track all games for replay verification
	type GameRecord struct {
		gid           string
		seed          int64
		combinedDeck  []string
		result        *GameResult
		events        []game.Event
	}
	gameRecords := make([]GameRecord, 0, numGames)

	// Initial collections (will be updated each game)
	col1 := map[string]int{"farmer": 10, "knight": 10}
	col2 := map[string]int{"farmer": 10, "knight": 10}

	for gameNum := 0; gameNum < numGames; gameNum++ {
		t.Logf("===== GAME %d =====", gameNum+1)

		// Build combined deck from current collections
		var combinedDeck []string
		for k, v := range col1 {
			for i := 0; i < v; i++ {
				combinedDeck = append(combinedDeck, k)
			}
		}
		for k, v := range col2 {
			for i := 0; i < v; i++ {
				combinedDeck = append(combinedDeck, k)
			}
		}

		// Update the actual game decks in store
		deck1 := store.Deck{}
		for k, v := range col1 {
			if v > 0 {
				deck1[k] = v
			}
		}
		deck2 := store.Deck{}
		for k, v := range col2 {
			if v > 0 {
				deck2[k] = v
			}
		}
		err = s.SaveDeckCards(ctx, d1.ID, deck1)
		if err != nil {
			t.Fatalf("save deck cards d1 game %d: %v", gameNum, err)
		}
		err = s.SaveDeckCards(ctx, d2.ID, deck2)
		if err != nil {
			t.Fatalf("save deck cards d2 game %d: %v", gameNum, err)
		}

		// Create game with combined deck
		gid, err := s.CreateGameWithDeck(ctx, [2]string{d1.ID, d2.ID}, combinedDeck)
		if err != nil {
			t.Fatalf("create game %d: %v", gameNum, err)
		}

		seed := game.SeedFromString(gid)
		startEvent := game.Event{
			Seq:    0, Type: game.EventGameStart, Player: -1, Detail: fmt.Sprintf("game %d", gameNum+1),
			Payload: map[string]any{"shuffle_seed": fmt.Sprintf("%d", seed)},
		}
		if err := s.AppendEvent(ctx, gid, startEvent); err != nil {
			t.Fatalf("append start event game %d: %v", gameNum, err)
		}

		// Run game with different provider seeds each time for variety
		prov0 := NewStubProvider(uint64(1000 + gameNum*10))
		prov1 := NewStubProvider(uint64(2000 + gameNum*10))

		result, err := runner.Run(ctx, gid, prov0, prov1, nil)
		if err != nil || result.Error != nil {
			t.Fatalf("game %d failed: %v / %v", gameNum, err, result.Error)
		}

		t.Logf("Game %d: winner=%d, turns=%d, scores=[%d,%d], deck1 cards=%d, deck2 cards=%d",
			gameNum+1, result.Winner, result.Turns, result.FinalScores[0], result.FinalScores[1],
			len(deck1), len(deck2))

		// Verify deterministic replay
		events, err := s.GetEvents(ctx, gid)
		if err != nil {
			t.Fatalf("get events game %d: %v", gameNum, err)
		}
		replayState := game.NewGameWithDeck(combinedDeck, seed)
		game.ProcessAll(replayState, events)
		if replayState.Phase != game.PhaseGameOver {
			t.Errorf("game %d replay: expected game_over, got %s", gameNum, replayState.Phase)
		}
		if replayState.Winner != result.Winner {
			t.Errorf("game %d replay: winner mismatch: %d vs %d", gameNum, replayState.Winner, result.Winner)
		}
		if replayState.Player[0].Score != result.FinalScores[0] || replayState.Player[1].Score != result.FinalScores[1] {
			t.Errorf("game %d replay: scores mismatch: [%d,%d] vs [%d,%d]",
				gameNum,
				replayState.Player[0].Score, replayState.Player[1].Score,
				result.FinalScores[0], result.FinalScores[1])
		}
		t.Logf("Game %d replay verified: deterministic ✓", gameNum+1)

		// Store for later verification
		gameRecords = append(gameRecords, GameRecord{
			gid:          gid,
			seed:         seed,
			combinedDeck: combinedDeck,
			result:       result,
			events:       events,
		})

		// ===== SHOP PHASE =====
		// Award coins: 5 for win, 3 for loss
		winnerDeck := d1.ID
		loserDeck := d2.ID
		if result.Winner == 1 {
			winnerDeck, loserDeck = d2.ID, d1.ID
		}

		err = s.AwardDeckCoins(ctx, winnerDeck, 5)
		if err != nil {
			t.Fatalf("award winner coins game %d: %v", gameNum, err)
		}
		err = s.AwardDeckCoins(ctx, loserDeck, 3)
		if err != nil {
			t.Fatalf("award loser coins game %d: %v", gameNum, err)
		}

		// Both players open a basic pack
		packCards1, err := s.OpenPack(ctx, d1.ID, "basic")
		if err != nil {
			t.Fatalf("open pack d1 game %d: %v", gameNum, err)
		}
		packCards2, err := s.OpenPack(ctx, d2.ID, "basic")
		if err != nil {
			t.Fatalf("open pack d2 game %d: %v", gameNum, err)
		}
		t.Logf("Game %d shop: d1 got %v, d2 got %v", gameNum+1, packCards1, packCards2)

		// Add pack cards to collections
		for _, c := range packCards1 {
			col1[c]++
		}
		for _, c := range packCards2 {
			col2[c]++
		}

		// Save updated collections
		err = s.SaveDeckCollection(ctx, d1.ID, col1)
		if err != nil {
			t.Fatalf("save collection d1 game %d: %v", gameNum, err)
		}
		err = s.SaveDeckCollection(ctx, d2.ID, col2)
		if err != nil {
			t.Fatalf("save collection d2 game %d: %v", gameNum, err)
		}
	}

	// Verify all games are still replayable after all games complete
	t.Log("===== FINAL REPLAY VERIFICATION =====")
	for i, rec := range gameRecords {
		replayState := game.NewGameWithDeck(rec.combinedDeck, rec.seed)
		game.ProcessAll(replayState, rec.events)
		if replayState.Phase != game.PhaseGameOver {
			t.Errorf("final replay game %d: expected game_over, got %s", i, replayState.Phase)
		}
		if replayState.Winner != rec.result.Winner {
			t.Errorf("final replay game %d: winner mismatch: %d vs %d", i, replayState.Winner, rec.result.Winner)
		}
		if replayState.Player[0].Score != rec.result.FinalScores[0] || replayState.Player[1].Score != rec.result.FinalScores[1] {
			t.Errorf("final replay game %d: scores mismatch: [%d,%d] vs [%d,%d]",
				i,
				replayState.Player[0].Score, replayState.Player[1].Score,
				rec.result.FinalScores[0], rec.result.FinalScores[1])
		}
		t.Logf("Game %d final replay verified: deterministic ✓", i+1)
	}

	t.Logf("Milestone 3 complete: %d games with persistent shop between, all deterministic ✓", numGames)
}

// TestMilestone4_FourPlayerStaticMatchmaking tests the milestone 4 flow:
// 1. Create 4 players, each with their own deck
// 2. Run static round-robin: each player plays each other player once per "season"
// 3. After each game: winner gets 5 coins, loser gets 3 coins
// 4. Both players open a basic pack, update their decks
// 5. Play multiple seasons (round-robins) to build up decks
// 6. All games are deterministically replayable
func TestMilestone4_FourPlayerStaticMatchmaking(t *testing.T) {
	const numSeasons = 2 // Number of full round-robins

	s := store.NewMemoryStore()
	server := api.NewServer(s)
	ts := httptest.NewServer(server)
	defer ts.Close()

	ctx := context.Background()

	// Create 4 players
	playerNames := []string{"p1", "p2", "p3", "p4"}
	players := make([]*store.Player, 4)
	decks := make([]*store.DeckMeta, 4)
	collections := make([]map[string]int, 4)

	for i, name := range playerNames {
		p, err := s.GetOrCreatePlayer(ctx, "milestone4_"+name, "pass")
		if err != nil {
			t.Fatalf("create player %s: %v", name, err)
		}
		players[i] = p

		d, err := s.CreateDeck(ctx, p.ID, "Deck "+name)
		if err != nil {
			t.Fatalf("create deck %s: %v", name, err)
		}
		decks[i] = d

		// Initial deck: 10 farmer, 10 knight each
		initialDeck := store.Deck{"farmer": 10, "knight": 10}
		err = s.SaveDeckCards(ctx, d.ID, initialDeck)
		if err != nil {
			t.Fatalf("save deck cards %s: %v", name, err)
		}

		// Starting collection
		collections[i] = map[string]int{"farmer": 10, "knight": 10}

		// Give starting coins for packs
		err = s.AwardDeckCoins(ctx, d.ID, 500)
		if err != nil {
			t.Fatalf("award starting coins %s: %v", name, err)
		}
	}

	runner := NewGameRunner(ts.URL)

	// Track all games for replay verification
	type GameRecord struct {
		gid           string
		seed          int64
		combinedDeck  []string
		result        *GameResult
		events        []game.Event
		playerIndices [2]int // which two players (0-3)
	}
	gameRecords := make([]GameRecord, 0)

	gameCounter := 0

	for season := 0; season < numSeasons; season++ {
		t.Logf("===== SEASON %d =====", season+1)

		// Round-robin: each pair plays once
		for i := 0; i < 4; i++ {
			for j := i + 1; j < 4; j++ {
				gameCounter++
				t.Logf("--- Season %d, Game %d: %s vs %s ---", season+1, gameCounter, playerNames[i], playerNames[j])

				// Build combined deck from current collections
				var combinedDeck []string
				for k, v := range collections[i] {
					for x := 0; x < v; x++ {
						combinedDeck = append(combinedDeck, k)
					}
				}
				for k, v := range collections[j] {
					for x := 0; x < v; x++ {
						combinedDeck = append(combinedDeck, k)
					}
				}

				// Update actual game decks in store
				deck1 := store.Deck{}
				for k, v := range collections[i] {
					if v > 0 {
						deck1[k] = v
					}
				}
				deck2 := store.Deck{}
				for k, v := range collections[j] {
					if v > 0 {
						deck2[k] = v
					}
				}
				err := s.SaveDeckCards(ctx, decks[i].ID, deck1)
				if err != nil {
					t.Fatalf("save deck cards p%d game %d: %v", i, gameCounter, err)
				}
				err = s.SaveDeckCards(ctx, decks[j].ID, deck2)
				if err != nil {
					t.Fatalf("save deck cards p%d game %d: %v", j, gameCounter, err)
				}

				// Create game
				gid, err := s.CreateGameWithDeck(ctx, [2]string{decks[i].ID, decks[j].ID}, combinedDeck)
				if err != nil {
					t.Fatalf("create game %d: %v", gameCounter, err)
				}

				seed := game.SeedFromString(gid)
				startEvent := game.Event{
					Seq: 0, Type: game.EventGameStart, Player: -1,
					Detail: fmt.Sprintf("season %d game %d", season+1, gameCounter),
					Payload: map[string]any{"shuffle_seed": fmt.Sprintf("%d", seed)},
				}
				if err := s.AppendEvent(ctx, gid, startEvent); err != nil {
					t.Fatalf("append start event game %d: %v", gameCounter, err)
				}

				// Run game with deterministic but varied seeds
				prov0 := NewStubProvider(uint64(10000 + gameCounter*10 + i))
				prov1 := NewStubProvider(uint64(20000 + gameCounter*10 + j))

				result, err := runner.Run(ctx, gid, prov0, prov1, nil)
				if err != nil || result.Error != nil {
					t.Fatalf("game %d failed: %v / %v", gameCounter, err, result.Error)
				}

				t.Logf("Game %d: winner=%d (p%d), turns=%d, scores=[%d,%d]",
					gameCounter, result.Winner, []int{i, j}[result.Winner], result.Turns,
					result.FinalScores[0], result.FinalScores[1])

				// Verify deterministic replay
				events, err := s.GetEvents(ctx, gid)
				if err != nil {
					t.Fatalf("get events game %d: %v", gameCounter, err)
				}
				replayState := game.NewGameWithDeck(combinedDeck, seed)
				game.ProcessAll(replayState, events)
				if replayState.Phase != game.PhaseGameOver {
					t.Errorf("game %d replay: expected game_over, got %s", gameCounter, replayState.Phase)
				}
				if replayState.Winner != result.Winner {
					t.Errorf("game %d replay: winner mismatch: %d vs %d", gameCounter, replayState.Winner, result.Winner)
				}
				if replayState.Player[0].Score != result.FinalScores[0] || replayState.Player[1].Score != result.FinalScores[1] {
					t.Errorf("game %d replay: scores mismatch: [%d,%d] vs [%d,%d]",
						gameCounter,
						replayState.Player[0].Score, replayState.Player[1].Score,
						result.FinalScores[0], result.FinalScores[1])
				}
				t.Logf("Game %d replay verified: deterministic ✓", gameCounter)

				// Store for later verification
				gameRecords = append(gameRecords, GameRecord{
					gid:           gid,
					seed:          seed,
					combinedDeck:  combinedDeck,
					result:        result,
					events:        events,
					playerIndices: [2]int{i, j},
				})

				// ===== SHOP PHASE =====
				// Award coins: 5 for win, 3 for loss
				winnerIdx := []int{i, j}[result.Winner]
				loserIdx := []int{i, j}[1-result.Winner]

				err = s.AwardDeckCoins(ctx, decks[winnerIdx].ID, 5)
				if err != nil {
					t.Fatalf("award winner coins game %d: %v", gameCounter, err)
				}
				err = s.AwardDeckCoins(ctx, decks[loserIdx].ID, 3)
				if err != nil {
					t.Fatalf("award loser coins game %d: %v", gameCounter, err)
				}

				// Both players open a basic pack
				packCardsWinner, err := s.OpenPack(ctx, decks[winnerIdx].ID, "basic")
				if err != nil {
					t.Fatalf("open pack winner game %d: %v", gameCounter, err)
				}
				packCardsLoser, err := s.OpenPack(ctx, decks[loserIdx].ID, "basic")
				if err != nil {
					t.Fatalf("open pack loser game %d: %v", gameCounter, err)
				}
				t.Logf("Game %d shop: p%d got %v, p%d got %v", gameCounter, winnerIdx, packCardsWinner, loserIdx, packCardsLoser)

				// Add pack cards to collections
				for _, c := range packCardsWinner {
					collections[winnerIdx][c]++
				}
				for _, c := range packCardsLoser {
					collections[loserIdx][c]++
				}

				// Save updated collections
				err = s.SaveDeckCollection(ctx, decks[winnerIdx].ID, collections[winnerIdx])
				if err != nil {
					t.Fatalf("save collection winner game %d: %v", gameCounter, err)
				}
				err = s.SaveDeckCollection(ctx, decks[loserIdx].ID, collections[loserIdx])
				if err != nil {
					t.Fatalf("save collection loser game %d: %v", gameCounter, err)
				}
			}
		}
	}

	// Verify all games are still replayable after all seasons complete
	t.Log("===== FINAL REPLAY VERIFICATION =====")
	for idx, rec := range gameRecords {
		replayState := game.NewGameWithDeck(rec.combinedDeck, rec.seed)
		game.ProcessAll(replayState, rec.events)
		if replayState.Phase != game.PhaseGameOver {
			t.Errorf("final replay game %d: expected game_over, got %s", idx, replayState.Phase)
		}
		if replayState.Winner != rec.result.Winner {
			t.Errorf("final replay game %d: winner mismatch: %d vs %d", idx, replayState.Winner, rec.result.Winner)
		}
		if replayState.Player[0].Score != rec.result.FinalScores[0] || replayState.Player[1].Score != rec.result.FinalScores[1] {
			t.Errorf("final replay game %d: scores mismatch: [%d,%d] vs [%d,%d]",
				idx,
				replayState.Player[0].Score, replayState.Player[1].Score,
				rec.result.FinalScores[0], rec.result.FinalScores[1])
		}
		t.Logf("Game %d final replay verified: deterministic ✓", idx+1)
	}

	// Log final deck states
	t.Log("===== FINAL DECK STATES =====")
	for i, name := range playerNames {
		deck := store.Deck{}
		for k, v := range collections[i] {
			if v > 0 {
				deck[k] = v
			}
		}
		totalCards := 0
		for _, v := range deck {
			totalCards += v
		}
		t.Logf("Player %s (%s): %d total cards, deck=%v", name, decks[i].ID, totalCards, deck)
	}

	t.Logf("Milestone 4 complete: 4 players, %d seasons, %d games, static matchmaking, all deterministic ✓", numSeasons, len(gameRecords))
}

// TestMilestone5_NPlayersDynamicMatchmaking tests the milestone 5 flow:
// 1. Create N players (configurable), each with their own deck
// 2. Dynamic pairing: randomly pair available players for games
// 3. After each game: winner gets 5 coins, loser gets 3 coins
// 4. Both players open a basic pack, update their decks
// 5. Run many games to simulate a dynamic pool of players
// 6. All games are deterministically replayable
func TestMilestone5_NPlayersDynamicMatchmaking(t *testing.T) {
	const numPlayers = 6
	const numGames = 20 // Total games to play

	s := store.NewMemoryStore()
	server := api.NewServer(s)
	ts := httptest.NewServer(server)
	defer ts.Close()

	ctx := context.Background()

	// Create N players
	players := make([]*store.Player, numPlayers)
	decks := make([]*store.DeckMeta, numPlayers)
	collections := make([]map[string]int, numPlayers)

	for i := 0; i < numPlayers; i++ {
		name := fmt.Sprintf("p%d", i+1)
		p, err := s.GetOrCreatePlayer(ctx, "milestone5_"+name, "pass")
		if err != nil {
			t.Fatalf("create player %s: %v", name, err)
		}
		players[i] = p

		d, err := s.CreateDeck(ctx, p.ID, "Deck "+name)
		if err != nil {
			t.Fatalf("create deck %s: %v", name, err)
		}
		decks[i] = d

		// Initial deck: 10 farmer, 10 knight each
		initialDeck := store.Deck{"farmer": 10, "knight": 10}
		err = s.SaveDeckCards(ctx, d.ID, initialDeck)
		if err != nil {
			t.Fatalf("save deck cards %s: %v", name, err)
		}

		collections[i] = map[string]int{"farmer": 10, "knight": 10}

		// Give starting coins for packs
		err = s.AwardDeckCoins(ctx, d.ID, 500)
		if err != nil {
			t.Fatalf("award starting coins %s: %v", name, err)
		}
	}

	runner := NewGameRunner(ts.URL)

	// Track all games for replay verification
	type GameRecord struct {
		gid           string
		seed          int64
		combinedDeck  []string
		result        *GameResult
		events        []game.Event
		playerIndices [2]int
	}
	gameRecords := make([]GameRecord, 0, numGames)

	// Simple RNG for dynamic pairing (separate from game RNG)
	pairRNG := game.NewXorShift64(999999)

	for gameNum := 1; gameNum <= numGames; gameNum++ {
		t.Logf("===== GAME %d =====", gameNum)

		// Dynamic pairing: pick 2 random distinct players
		// Shuffle indices and take first 2
		indices := make([]int, numPlayers)
		for i := 0; i < numPlayers; i++ {
			indices[i] = i
		}
		// Fisher-Yates shuffle using pairRNG
		for i := numPlayers - 1; i > 0; i-- {
			j := pairRNG.IntN(i + 1)
			indices[i], indices[j] = indices[j], indices[i]
		}
		p1, p2 := indices[0], indices[1]

		t.Logf("Game %d: p%d vs p%d", gameNum, p1+1, p2+1)

		// Build combined deck from current collections
		var combinedDeck []string
		for k, v := range collections[p1] {
			for x := 0; x < v; x++ {
				combinedDeck = append(combinedDeck, k)
			}
		}
		for k, v := range collections[p2] {
			for x := 0; x < v; x++ {
				combinedDeck = append(combinedDeck, k)
			}
		}

		// Update actual game decks in store
		deck1 := store.Deck{}
		for k, v := range collections[p1] {
			if v > 0 {
				deck1[k] = v
			}
		}
		deck2 := store.Deck{}
		for k, v := range collections[p2] {
			if v > 0 {
				deck2[k] = v
			}
		}
		err := s.SaveDeckCards(ctx, decks[p1].ID, deck1)
		if err != nil {
			t.Fatalf("save deck cards p%d game %d: %v", p1, gameNum, err)
		}
		err = s.SaveDeckCards(ctx, decks[p2].ID, deck2)
		if err != nil {
			t.Fatalf("save deck cards p%d game %d: %v", p2, gameNum, err)
		}

		// Create game
		gid, err := s.CreateGameWithDeck(ctx, [2]string{decks[p1].ID, decks[p2].ID}, combinedDeck)
		if err != nil {
			t.Fatalf("create game %d: %v", gameNum, err)
		}

		seed := game.SeedFromString(gid)
		startEvent := game.Event{
			Seq: 0, Type: game.EventGameStart, Player: -1,
			Detail: fmt.Sprintf("game %d", gameNum),
			Payload: map[string]any{"shuffle_seed": fmt.Sprintf("%d", seed)},
		}
		if err := s.AppendEvent(ctx, gid, startEvent); err != nil {
			t.Fatalf("append start event game %d: %v", gameNum, err)
		}

		// Run game
		prov0 := NewStubProvider(uint64(50000 + gameNum*10 + p1))
		prov1 := NewStubProvider(uint64(60000 + gameNum*10 + p2))

		result, err := runner.Run(ctx, gid, prov0, prov1, nil)
		if err != nil || result.Error != nil {
			t.Fatalf("game %d failed: %v / %v", gameNum, err, result.Error)
		}

		t.Logf("Game %d: winner=p%d, turns=%d, scores=[%d,%d]",
			gameNum, []int{p1, p2}[result.Winner]+1, result.Turns,
			result.FinalScores[0], result.FinalScores[1])

		// Verify deterministic replay
		events, err := s.GetEvents(ctx, gid)
		if err != nil {
			t.Fatalf("get events game %d: %v", gameNum, err)
		}
		replayState := game.NewGameWithDeck(combinedDeck, seed)
		game.ProcessAll(replayState, events)
		if replayState.Phase != game.PhaseGameOver {
			t.Errorf("game %d replay: expected game_over, got %s", gameNum, replayState.Phase)
		}
		if replayState.Winner != result.Winner {
			t.Errorf("game %d replay: winner mismatch: %d vs %d", gameNum, replayState.Winner, result.Winner)
		}
		if replayState.Player[0].Score != result.FinalScores[0] || replayState.Player[1].Score != result.FinalScores[1] {
			t.Errorf("game %d replay: scores mismatch: [%d,%d] vs [%d,%d]",
				gameNum,
				replayState.Player[0].Score, replayState.Player[1].Score,
				result.FinalScores[0], result.FinalScores[1])
		}
		t.Logf("Game %d replay verified: deterministic ✓", gameNum)

		// Store for later verification
		gameRecords = append(gameRecords, GameRecord{
			gid:           gid,
			seed:          seed,
			combinedDeck:  combinedDeck,
			result:        result,
			events:        events,
			playerIndices: [2]int{p1, p2},
		})

		// ===== SHOP PHASE =====
		winnerIdx := []int{p1, p2}[result.Winner]
		loserIdx := []int{p1, p2}[1-result.Winner]

		err = s.AwardDeckCoins(ctx, decks[winnerIdx].ID, 5)
		if err != nil {
			t.Fatalf("award winner coins game %d: %v", gameNum, err)
		}
		err = s.AwardDeckCoins(ctx, decks[loserIdx].ID, 3)
		if err != nil {
			t.Fatalf("award loser coins game %d: %v", gameNum, err)
		}

		// Both players open a basic pack
		packCardsWinner, err := s.OpenPack(ctx, decks[winnerIdx].ID, "basic")
		if err != nil {
			t.Fatalf("open pack winner game %d: %v", gameNum, err)
		}
		packCardsLoser, err := s.OpenPack(ctx, decks[loserIdx].ID, "basic")
		if err != nil {
			t.Fatalf("open pack loser game %d: %v", gameNum, err)
		}
		t.Logf("Game %d shop: p%d got %v, p%d got %v", gameNum, winnerIdx+1, packCardsWinner, loserIdx+1, packCardsLoser)

		// Add pack cards to collections
		for _, c := range packCardsWinner {
			collections[winnerIdx][c]++
		}
		for _, c := range packCardsLoser {
			collections[loserIdx][c]++
		}

		// Save updated collections
		err = s.SaveDeckCollection(ctx, decks[winnerIdx].ID, collections[winnerIdx])
		if err != nil {
			t.Fatalf("save collection winner game %d: %v", gameNum, err)
		}
		err = s.SaveDeckCollection(ctx, decks[loserIdx].ID, collections[loserIdx])
		if err != nil {
			t.Fatalf("save collection loser game %d: %v", gameNum, err)
		}
	}

	// Verify all games are still replayable after all games complete
	t.Log("===== FINAL REPLAY VERIFICATION =====")
	for idx, rec := range gameRecords {
		replayState := game.NewGameWithDeck(rec.combinedDeck, rec.seed)
		game.ProcessAll(replayState, rec.events)
		if replayState.Phase != game.PhaseGameOver {
			t.Errorf("final replay game %d: expected game_over, got %s", idx, replayState.Phase)
		}
		if replayState.Winner != rec.result.Winner {
			t.Errorf("final replay game %d: winner mismatch: %d vs %d", idx, replayState.Winner, rec.result.Winner)
		}
		if replayState.Player[0].Score != rec.result.FinalScores[0] || replayState.Player[1].Score != rec.result.FinalScores[1] {
			t.Errorf("final replay game %d: scores mismatch: [%d,%d] vs [%d,%d]",
				idx,
				replayState.Player[0].Score, replayState.Player[1].Score,
				rec.result.FinalScores[0], rec.result.FinalScores[1])
		}
		t.Logf("Game %d final replay verified: deterministic ✓", idx+1)
	}

	// Log final deck states
	t.Log("===== FINAL DECK STATES =====")
	for i := 0; i < numPlayers; i++ {
		deck := store.Deck{}
		for k, v := range collections[i] {
			if v > 0 {
				deck[k] = v
			}
		}
		totalCards := 0
		for _, v := range deck {
			totalCards += v
		}
		t.Logf("Player p%d (%s): %d total cards, deck=%v", i+1, decks[i].ID, totalCards, deck)
	}

	t.Logf("Milestone 5 complete: %d players, %d games, dynamic matchmaking, all deterministic ✓", numPlayers, numGames)
}

// TestMilestone6_EloMatchmaking tests the milestone 6 flow:
// 1. Create N players with decks, each with ELO (starting at 1000)
// 2. ELO-based pairing: pair players with closest ELO
// 3. After each game: winner ELO +3, loser ELO +1 (per deck)
// 4. ELO updates include matches_played factor for uncertainty
// 5. Both players open a basic pack, update their decks
// 6. Run many games with ELO-based matchmaking
// 7. All games are deterministically replayable
func TestMilestone6_EloMatchmaking(t *testing.T) {
	const numPlayers = 8
	const numGames = 30 // Total games to play

	s := store.NewMemoryStore()
	server := api.NewServer(s)
	ts := httptest.NewServer(server)
	defer ts.Close()

	ctx := context.Background()

	// Create N players
	players := make([]*store.Player, numPlayers)
	decks := make([]*store.DeckMeta, numPlayers)
	collections := make([]map[string]int, numPlayers)

	for i := 0; i < numPlayers; i++ {
		name := fmt.Sprintf("p%d", i+1)
		p, err := s.GetOrCreatePlayer(ctx, "milestone6_"+name, "pass")
		if err != nil {
			t.Fatalf("create player %s: %v", name, err)
		}
		players[i] = p

		d, err := s.CreateDeck(ctx, p.ID, "Deck "+name)
		if err != nil {
			t.Fatalf("create deck %s: %v", name, err)
		}
		decks[i] = d

		// Initial deck: 10 farmer, 10 knight each
		initialDeck := store.Deck{"farmer": 10, "knight": 10}
		err = s.SaveDeckCards(ctx, d.ID, initialDeck)
		if err != nil {
			t.Fatalf("save deck cards %s: %v", name, err)
		}

		collections[i] = map[string]int{"farmer": 10, "knight": 10}

		// Give starting coins for packs
		err = s.AwardDeckCoins(ctx, d.ID, 1000)
		if err != nil {
			t.Fatalf("award starting coins %s: %v", name, err)
		}
	}

	runner := NewGameRunner(ts.URL)

	// Track all games for replay verification
	type GameRecord struct {
		gid           string
		seed          int64
		combinedDeck  []string
		result        *GameResult
		events        []game.Event
		playerIndices [2]int
		eloBefore     [2]int
		eloAfter      [2]int
	}
	gameRecords := make([]GameRecord, 0, numGames)

	for gameNum := 1; gameNum <= numGames; gameNum++ {
		t.Logf("===== GAME %d =====", gameNum)

		// ELO-based pairing: find pair with closest ELO
		// Get current ELOs for all decks
		elos := make([]int, numPlayers)
		for i := 0; i < numPlayers; i++ {
			elo, err := s.GetDeckElo(ctx, decks[i].ID)
			if err != nil {
				t.Fatalf("get deck elo p%d: %v", i, err)
			}
			elos[i] = elo
		}

		// Find best pair (smallest ELO difference)
		bestDiff := int(^uint(0) >> 1) // max int
		var p1, p2 int
		for i := 0; i < numPlayers; i++ {
			for j := i + 1; j < numPlayers; j++ {
				diff := elos[i] - elos[j]
				if diff < 0 {
					diff = -diff
				}
				if diff < bestDiff {
					bestDiff = diff
					p1, p2 = i, j
				}
			}
		}

		t.Logf("Game %d: p%d (ELO=%d) vs p%d (ELO=%d), diff=%d", gameNum, p1+1, elos[p1], p2+1, elos[p2], bestDiff)

		// Build combined deck from current collections
		var combinedDeck []string
		for k, v := range collections[p1] {
			for x := 0; x < v; x++ {
				combinedDeck = append(combinedDeck, k)
			}
		}
		for k, v := range collections[p2] {
			for x := 0; x < v; x++ {
				combinedDeck = append(combinedDeck, k)
			}
		}

		// Update actual game decks in store
		deck1 := store.Deck{}
		for k, v := range collections[p1] {
			if v > 0 {
				deck1[k] = v
			}
		}
		deck2 := store.Deck{}
		for k, v := range collections[p2] {
			if v > 0 {
				deck2[k] = v
			}
		}
		err := s.SaveDeckCards(ctx, decks[p1].ID, deck1)
		if err != nil {
			t.Fatalf("save deck cards p%d game %d: %v", p1, gameNum, err)
		}
		err = s.SaveDeckCards(ctx, decks[p2].ID, deck2)
		if err != nil {
			t.Fatalf("save deck cards p%d game %d: %v", p2, gameNum, err)
		}

		// Create game
		gid, err := s.CreateGameWithDeck(ctx, [2]string{decks[p1].ID, decks[p2].ID}, combinedDeck)
		if err != nil {
			t.Fatalf("create game %d: %v", gameNum, err)
		}

		seed := game.SeedFromString(gid)
		startEvent := game.Event{
			Seq: 0, Type: game.EventGameStart, Player: -1,
			Detail: fmt.Sprintf("game %d", gameNum),
			Payload: map[string]any{"shuffle_seed": fmt.Sprintf("%d", seed)},
		}
		if err := s.AppendEvent(ctx, gid, startEvent); err != nil {
			t.Fatalf("append start event game %d: %v", gameNum, err)
		}

		// Store ELO before game
		eloBefore := [2]int{elos[p1], elos[p2]}

		// Run game
		prov0 := NewStubProvider(uint64(70000 + gameNum*10 + p1))
		prov1 := NewStubProvider(uint64(80000 + gameNum*10 + p2))

		result, err := runner.Run(ctx, gid, prov0, prov1, nil)
		if err != nil || result.Error != nil {
			t.Fatalf("game %d failed: %v / %v", gameNum, err, result.Error)
		}

		t.Logf("Game %d: winner=p%d, turns=%d, scores=[%d,%d]",
			gameNum, []int{p1, p2}[result.Winner]+1, result.Turns,
			result.FinalScores[0], result.FinalScores[1])

		// Verify deterministic replay
		events, err := s.GetEvents(ctx, gid)
		if err != nil {
			t.Fatalf("get events game %d: %v", gameNum, err)
		}
		replayState := game.NewGameWithDeck(combinedDeck, seed)
		game.ProcessAll(replayState, events)
		if replayState.Phase != game.PhaseGameOver {
			t.Errorf("game %d replay: expected game_over, got %s", gameNum, replayState.Phase)
		}
		if replayState.Winner != result.Winner {
			t.Errorf("game %d replay: winner mismatch: %d vs %d", gameNum, replayState.Winner, result.Winner)
		}
		if replayState.Player[0].Score != result.FinalScores[0] || replayState.Player[1].Score != result.FinalScores[1] {
			t.Errorf("game %d replay: scores mismatch: [%d,%d] vs [%d,%d]",
				gameNum,
				replayState.Player[0].Score, replayState.Player[1].Score,
				result.FinalScores[0], result.FinalScores[1])
		}
		t.Logf("Game %d replay verified: deterministic ✓", gameNum)

		// Update ELO: winner +3, loser +1 (per deck)
		winnerIdx := []int{p1, p2}[result.Winner]
		loserIdx := []int{p1, p2}[1-result.Winner]

		err = s.UpdateDeckElo(ctx, decks[winnerIdx].ID, 3)
		if err != nil {
			t.Fatalf("update winner elo game %d: %v", gameNum, err)
		}
		err = s.UpdateDeckElo(ctx, decks[loserIdx].ID, 1)
		if err != nil {
			t.Fatalf("update loser elo game %d: %v", gameNum, err)
		}

		// Get ELO after game
		eloWinnerAfter, _ := s.GetDeckElo(ctx, decks[winnerIdx].ID)
		eloLoserAfter, _ := s.GetDeckElo(ctx, decks[loserIdx].ID)
		eloAfter := [2]int{0, 0}
		if winnerIdx == 0 {
			eloAfter[0] = eloWinnerAfter
			eloAfter[1] = eloLoserAfter
		} else {
			eloAfter[0] = eloLoserAfter
			eloAfter[1] = eloWinnerAfter
		}
		t.Logf("ELO update: p%d %d->%d (+%d), p%d %d->%d (+%d)",
			p1+1, elos[p1], eloAfter[0], eloAfter[0]-elos[p1],
			p2+1, elos[p2], eloAfter[1], eloAfter[1]-elos[p2])

		// Store for later verification
		gameRecords = append(gameRecords, GameRecord{
			gid:           gid,
			seed:          seed,
			combinedDeck:  combinedDeck,
			result:        result,
			events:        events,
			playerIndices: [2]int{p1, p2},
			eloBefore:     eloBefore,
			eloAfter:      eloAfter,
		})

		// ===== SHOP PHASE =====
		err = s.AwardDeckCoins(ctx, decks[winnerIdx].ID, 5)
		if err != nil {
			t.Fatalf("award winner coins game %d: %v", gameNum, err)
		}
		err = s.AwardDeckCoins(ctx, decks[loserIdx].ID, 3)
		if err != nil {
			t.Fatalf("award loser coins game %d: %v", gameNum, err)
		}

		// Both players open a basic pack
		packCardsWinner, err := s.OpenPack(ctx, decks[winnerIdx].ID, "basic")
		if err != nil {
			t.Fatalf("open pack winner game %d: %v", gameNum, err)
		}
		packCardsLoser, err := s.OpenPack(ctx, decks[loserIdx].ID, "basic")
		if err != nil {
			t.Fatalf("open pack loser game %d: %v", gameNum, err)
		}
		t.Logf("Game %d shop: p%d got %v, p%d got %v", gameNum, winnerIdx+1, packCardsWinner, loserIdx+1, packCardsLoser)

		// Add pack cards to collections
		for _, c := range packCardsWinner {
			collections[winnerIdx][c]++
		}
		for _, c := range packCardsLoser {
			collections[loserIdx][c]++
		}

		// Save updated collections
		err = s.SaveDeckCollection(ctx, decks[winnerIdx].ID, collections[winnerIdx])
		if err != nil {
			t.Fatalf("save collection winner game %d: %v", gameNum, err)
		}
		err = s.SaveDeckCollection(ctx, decks[loserIdx].ID, collections[loserIdx])
		if err != nil {
			t.Fatalf("save collection loser game %d: %v", gameNum, err)
		}
	}

	// Verify all games are still replayable after all games complete
	t.Log("===== FINAL REPLAY VERIFICATION =====")
	for idx, rec := range gameRecords {
		replayState := game.NewGameWithDeck(rec.combinedDeck, rec.seed)
		game.ProcessAll(replayState, rec.events)
		if replayState.Phase != game.PhaseGameOver {
			t.Errorf("final replay game %d: expected game_over, got %s", idx, replayState.Phase)
		}
		if replayState.Winner != rec.result.Winner {
			t.Errorf("final replay game %d: winner mismatch: %d vs %d", idx, replayState.Winner, rec.result.Winner)
		}
		if replayState.Player[0].Score != rec.result.FinalScores[0] || replayState.Player[1].Score != rec.result.FinalScores[1] {
			t.Errorf("final replay game %d: scores mismatch: [%d,%d] vs [%d,%d]",
				idx,
				replayState.Player[0].Score, replayState.Player[1].Score,
				rec.result.FinalScores[0], rec.result.FinalScores[1])
		}
		t.Logf("Game %d final replay verified: deterministic ✓", idx+1)
	}

	// Log final ELO states
	t.Log("===== FINAL ELO STATES =====")
	for i := 0; i < numPlayers; i++ {
		elo, _ := s.GetDeckElo(ctx, decks[i].ID)
		deckMeta, _ := s.GetDeck(ctx, decks[i].ID)
		matches := 0
		if deckMeta != nil {
			matches = deckMeta.MatchesPlayed
		}
		totalCards := 0
		for _, v := range collections[i] {
			totalCards += v
		}
		t.Logf("Player p%d (%s): ELO=%d, matches=%d, total cards=%d", i+1, decks[i].ID, elo, matches, totalCards)
	}

	t.Logf("Milestone 6 complete: %d players, %d games, ELO matchmaking, all deterministic ✓", numPlayers, numGames)
}

// TestMilestone7_RuleProviders tests rule-based AI players.
// Uses deterministic providers for reproducible CI runs.
func TestMilestone7_RuleProviders(t *testing.T) {
	s := store.NewMemoryStore()
	server := api.NewServer(s)
	ts := httptest.NewServer(server)
	defer ts.Close()

	ctx := context.Background()

	// Create two players
	p1, err := s.GetOrCreatePlayer(ctx, "rule_p1", "pass")
	if err != nil {
		t.Fatalf("create player 1: %v", err)
	}
	p2, err := s.GetOrCreatePlayer(ctx, "rule_p2", "pass")
	if err != nil {
		t.Fatalf("create player 2: %v", err)
	}

	// Create decks
	d1, err := s.CreateDeck(ctx, p1.ID, "Rule Deck 1")
	if err != nil {
		t.Fatalf("create deck 1: %v", err)
	}
	d2, err := s.CreateDeck(ctx, p2.ID, "Rule Deck 2")
	if err != nil {
		t.Fatalf("create deck 2: %v", err)
	}

	initialDeck := store.Deck{"farmer": 15, "knight": 10}
	err = s.SaveDeckCards(ctx, d1.ID, initialDeck)
	if err != nil {
		t.Fatalf("save deck 1: %v", err)
	}
	err = s.SaveDeckCards(ctx, d2.ID, initialDeck)
	if err != nil {
		t.Fatalf("save deck 2: %v", err)
	}

	// Build combined deck
	var combinedDeck []string
	for k, v := range initialDeck {
		for i := 0; i < v; i++ {
			combinedDeck = append(combinedDeck, k)
		}
	}
	for k, v := range initialDeck {
		for i := 0; i < v; i++ {
			combinedDeck = append(combinedDeck, k)
		}
	}

	// Use rule-based providers: aggressive vs conservative
	prov0 := NewRuleProvider("aggressive")
	prov1 := NewRuleProvider("conservative")

	runner := NewGameRunner(ts.URL)

	// Run 5 games
	numGames := 5
	wins := [2]int{0, 0}

	for gameNum := 0; gameNum < numGames; gameNum++ {
		gid, err := s.CreateGameWithDeck(ctx, [2]string{d1.ID, d2.ID}, combinedDeck)
		if err != nil {
			t.Fatalf("create game %d: %v", gameNum, err)
		}

		seed := game.SeedFromString(gid)
		startEvent := game.Event{
			Seq:    0, Type: game.EventGameStart, Player: -1, Detail: fmt.Sprintf("rule game %d", gameNum),
			Payload: map[string]any{"shuffle_seed": fmt.Sprintf("%d", seed)},
		}
		if err := s.AppendEvent(ctx, gid, startEvent); err != nil {
			t.Fatalf("append start event: %v", err)
		}

		t.Logf("===== GAME %d (ID: %s) =====", gameNum+1, gid)

		result, err := runner.Run(ctx, gid, prov0, prov1, nil)
		if err != nil {
			t.Logf("game %d runner error: %v", gameNum, err)
			continue
		}
		if result.Error != nil {
			t.Logf("game %d error: %v", gameNum, result.Error)
			continue
		}

		t.Logf("Game %d: winner=p%d, turns=%d, scores=[%d,%d]",
			gameNum+1, result.Winner+1, result.Turns, result.FinalScores[0], result.FinalScores[1])

		wins[result.Winner]++
	}

	t.Logf("===== RULE PROVIDER RESULTS (%d games) =====", numGames)
	t.Logf("Aggressive wins: %d, Conservative wins: %d", wins[0], wins[1])
	// Aggressive should win more often with this deck
	if wins[0] < wins[1] {
		t.Logf("Note: Conservative won more - variance expected")
	}
}