// Package testharness provides batch game running for metrics collection.
package testharness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/phil/cardgame/v2/api"
	"github.com/phil/cardgame/v2/game"
	"github.com/phil/cardgame/v2/store"
)

// BatchMetrics holds aggregated metrics from multiple games.
type BatchMetrics struct {
	TotalGames        int                    `json:"total_games"`
	TotalTurns        int                    `json:"total_turns"`
	AvgTurnsPerGame   float64                `json:"avg_turns_per_game"`
	WinRates          map[int]int            `json:"win_rates"` // player -> wins
	ScoreDistribution ScoreDist              `json:"score_distribution"`
	CardPlayCounts    map[string]int         `json:"card_play_counts"` // card key -> times played
	CardWinRates      map[string]CardWinRate `json:"card_win_rates"`
	GameDurationMs    int64                  `json:"game_duration_ms"`
	Timestamp         string                 `json:"timestamp"`
}

type ScoreDist struct {
	Min    int     `json:"min"`
	Max    int     `json:"max"`
	Mean   float64 `json:"mean"`
	Median float64 `json:"median"`
	P90    float64 `json:"p90"`
}

type CardWinRate struct {
	Plays    int     `json:"plays"`
	Wins     int     `json:"wins"`
	WinRate  float64 `json:"win_rate"`
	AvgScore float64 `json:"avg_score_contribution"`
}

// BatchRunnerConfig configures a batch run.
type BatchRunnerConfig struct {
	NumGames        int
	Provider0       DecisionProvider
	Provider1       DecisionProvider
	DeckComposition map[string]int
	BaseURL         string
	Concurrency     int   // number of parallel game runners
	RandomizeDecks  bool  // if true, vary deck composition per game
	RandomSeed      int64 // seed for deck randomization (0 = auto)
}

// GameResultSummary is a lightweight result for aggregation.
type BatchGameResult struct {
	GameID            string
	Winner            int
	Turns             int
	Scores            [2]int
	CardsPlayed       map[string]int    // card key -> count
	PlayerCardsPlayed [2]map[string]int // per player
	DurationMs        int64
}

// RunBatch runs multiple games and returns aggregated metrics.
func RunBatch(ctx context.Context, cfg BatchRunnerConfig) (*BatchMetrics, error) {
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 1
	}
	if cfg.NumGames <= 0 {
		cfg.NumGames = 10
	}
	if cfg.Provider0 == nil || cfg.Provider1 == nil {
		return nil, fmt.Errorf("both providers required")
	}
	if len(cfg.DeckComposition) == 0 {
		cfg.DeckComposition = map[string]int{"farmer": 15, "knight": 10}
	}

	// Create store and server once
	s := store.NewMemoryStore()
	server := api.NewServer(s)
	ts := httptest.NewServer(server)
	defer ts.Close()

	// Use provided base URL or test server
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = ts.URL
	}

	// Build combined deck
	var combinedDeck []string
	for k, v := range cfg.DeckComposition {
		for i := 0; i < v; i++ {
			combinedDeck = append(combinedDeck, k)
		}
		for i := 0; i < v; i++ {
			combinedDeck = append(combinedDeck, k)
		}
	}

	// Create a shared RNG for deck randomization
	randSeed := cfg.RandomSeed
	if randSeed == 0 {
		randSeed = time.Now().UnixNano()
	}
	randRNG := game.NewXorShift64(uint64(randSeed))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Worker pool
	type job struct {
		gameNum int
		deck    []string
	}
	type result struct {
		summary *BatchGameResult
		err     error
	}

	jobs := make(chan job, cfg.NumGames)
	results := make(chan result, cfg.NumGames)

	var wg sync.WaitGroup
	for i := 0; i < cfg.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				start := time.Now()
				deck := j.deck
				if deck == nil {
					deck = combinedDeck
				}
				summary, err := runSingleGame(ctx, baseURL, s, j.gameNum, deck, cfg.Provider0, cfg.Provider1)
				if summary != nil {
					summary.DurationMs = time.Since(start).Milliseconds()
				}
				results <- result{summary: summary, err: err}
			}
		}()
	}

	// Send jobs
	for g := 0; g < cfg.NumGames; g++ {
		var deck []string
		if cfg.RandomizeDecks {
			deck = randomizeDeck(combinedDeck, randRNG)
		}
		jobs <- job{gameNum: g, deck: deck}
	}
	close(jobs)

	// Wait for workers
	go func() {
		wg.Wait()
		close(results)
	}()

	// Aggregate
	metrics := &BatchMetrics{
		WinRates:       make(map[int]int),
		CardPlayCounts: make(map[string]int),
		CardWinRates:   make(map[string]CardWinRate),
		Timestamp:      time.Now().Format(time.RFC3339),
	}

	var allScores []int
	var allTurns []int

	for r := range results {
		if r.err != nil {
			fmt.Printf("Game error: %v\n", r.err)
			continue
		}
		sum := r.summary
		metrics.TotalGames++
		metrics.TotalTurns += sum.Turns
		allTurns = append(allTurns, sum.Turns)
		allScores = append(allScores, sum.Scores[0], sum.Scores[1])
		metrics.WinRates[sum.Winner]++
		metrics.GameDurationMs += sum.DurationMs

		// Aggregate card plays
		for card, count := range sum.CardsPlayed {
			metrics.CardPlayCounts[card] += count
		}
		// Per-player card plays for win rates
		for p := 0; p < 2; p++ {
			for card, count := range sum.PlayerCardsPlayed[p] {
				wr := metrics.CardWinRates[card]
				wr.Plays += count
				if sum.Winner == p {
					wr.Wins += count
				}
				// Rough score contribution: total score / cards played
				if count > 0 {
					wr.AvgScore += float64(sum.Scores[p]) / float64(count)
				}
				metrics.CardWinRates[card] = wr
			}
		}
	}

	if metrics.TotalGames > 0 {
		metrics.AvgTurnsPerGame = float64(metrics.TotalTurns) / float64(metrics.TotalGames)
		metrics.ScoreDistribution = computeScoreDist(allScores)
		// Finalize card win rates
		for card, wr := range metrics.CardWinRates {
			if wr.Plays > 0 {
				wr.WinRate = float64(wr.Wins) / float64(wr.Plays)
				wr.AvgScore /= float64(wr.Plays)
			}
			metrics.CardWinRates[card] = wr
		}
	}

	return metrics, nil
}

func runSingleGame(ctx context.Context, baseURL string, s *store.MemoryStore, gameNum int, combinedDeck []string, p0, p1 DecisionProvider) (*BatchGameResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	// Create players and decks for this game
	p1Obj, err := s.GetOrCreatePlayer(ctx, fmt.Sprintf("batch_p1_g%d", gameNum), "pass")
	if err != nil {
		return nil, err
	}
	p2Obj, err := s.GetOrCreatePlayer(ctx, fmt.Sprintf("batch_p2_g%d", gameNum), "pass")
	if err != nil {
		return nil, err
	}

	d1, err := s.CreateDeck(ctx, p1Obj.ID, fmt.Sprintf("Batch Deck 1 G%d", gameNum))
	if err != nil {
		return nil, err
	}
	d2, err := s.CreateDeck(ctx, p2Obj.ID, fmt.Sprintf("Batch Deck 2 G%d", gameNum))
	if err != nil {
		return nil, err
	}

	deckComp := make(map[string]int)
	for _, key := range combinedDeck {
		deckComp[key]++
	}
	if err := s.SaveDeckCards(ctx, d1.ID, deckComp); err != nil {
		return nil, err
	}
	if err := s.SaveDeckCards(ctx, d2.ID, deckComp); err != nil {
		return nil, err
	}

	gid, err := s.CreateGameWithDeck(ctx, [2]string{d1.ID, d2.ID}, combinedDeck)
	if err != nil {
		return nil, err
	}

	seed := game.SeedFromString(gid)
	startEvent := game.Event{
		Seq: 0, Type: game.EventGameStart, Player: -1, Detail: fmt.Sprintf("batch game %d", gameNum),
		Payload: map[string]any{"shuffle_seed": fmt.Sprintf("%d", seed), "deck": combinedDeck},
	}
	if err := s.AppendEvent(ctx, gid, startEvent); err != nil {
		return nil, err
	}

	runner := NewGameRunner(baseURL)
	result, err := runner.Run(ctx, gid, p0, p1, nil)
	if err != nil {
		return nil, err
	}
	if result.Error != nil {
		return nil, result.Error
	}

	// Extract cards played from decisions
	cardsPlayed := make(map[string]int)
	playerCardsPlayed := [2]map[string]int{
		make(map[string]int),
		make(map[string]int),
	}

	for _, logged := range result.Decisions {
		if logged.Decision.Type == "play_hand" {
			var indices []int
			// Handle both []int and []interface{} payload formats
			if idxIntf, ok := logged.Decision.Payload["hand_indices"].([]interface{}); ok {
				for _, v := range idxIntf {
					if f, ok := v.(float64); ok {
						indices = append(indices, int(f))
					}
				}
			} else if idxInt, ok := logged.Decision.Payload["hand_indices"].([]int); ok {
				indices = idxInt
			}
			if len(indices) > 0 {
				player := logged.Decision.Player
				for _, i := range indices {
					if i >= 0 && i < len(logged.State.You.Hand) {
						cardKey := logged.State.You.Hand[i].Key
						cardsPlayed[cardKey]++
						playerCardsPlayed[player][cardKey]++
					}
				}
			}
		}
	}

	return &BatchGameResult{
		GameID:            gid,
		Winner:            result.Winner,
		Turns:             result.Turns,
		Scores:            result.FinalScores,
		CardsPlayed:       cardsPlayed,
		PlayerCardsPlayed: playerCardsPlayed,
	}, nil
}

func computeScoreDist(scores []int) ScoreDist {
	if len(scores) == 0 {
		return ScoreDist{}
	}
	sort.Ints(scores)
	sum := 0
	for _, s := range scores {
		sum += s
	}
	mean := float64(sum) / float64(len(scores))
	median := float64(scores[len(scores)/2])
	p90Idx := int(float64(len(scores)) * 0.9)
	if p90Idx >= len(scores) {
		p90Idx = len(scores) - 1
	}
	p90 := float64(scores[p90Idx])

	return ScoreDist{
		Min:    scores[0],
		Max:    scores[len(scores)-1],
		Mean:   mean,
		Median: median,
		P90:    p90,
	}
}

// SaveMetrics writes metrics to a JSON file.
func SaveMetrics(metrics *BatchMetrics, path string) error {
	data, err := json.MarshalIndent(metrics, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// randomizeDeck takes a base deck and returns a randomly shuffled variant.
// Uses the shared RNG from the batch runner for deterministic-but-varied output.
func randomizeDeck(base []string, rng *game.XorShift64) []string {
	// List of available card types to mix in
	extraCards := []string{"gardener", "veteran", "coach", "farmer_lord", "modifier_magnet"}

	// Make a copy of the base
	out := make([]string, len(base))
	copy(out, base)

	// Replace ~20% of cards with new cards
	replaceCount := len(out) / 5
	if replaceCount < 1 {
		replaceCount = 1
	}
	for i := 0; i < replaceCount; i++ {
		idx := rng.IntN(len(out))
		newCard := extraCards[rng.IntN(len(extraCards))]
		out[idx] = newCard
	}

	// Fisher-Yates shuffle
	rng.Shuffle(len(out), func(i, j int) {
		out[i], out[j] = out[j], out[i]
	})

	return out
}
