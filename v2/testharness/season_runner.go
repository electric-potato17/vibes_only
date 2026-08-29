// Package testharness provides a round-robin season runner with LLM players.
package testharness

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http/httptest"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/phil/cardgame/v2/api"
	"github.com/phil/cardgame/v2/game"
	"github.com/phil/cardgame/v2/store"
)

// ─── Strategy Prompts ──────────────────────────────────────────────────────

// StrategyConfig defines an LLM player's personality/strategy.
type StrategyConfig struct {
	Name          string
	SystemPrompt  string
	Color         string // for logging
}

// AggressiveStrategy focuses on dealing damage fast, buys premium packs.
const AggressiveStrategy = `You are an AGGRESSIVE deckbuilder. Your philosophy: "The best defense is overwhelming offense."
PRIORITIES:
1. Open PREMIUM packs for strong units (red_ally, salvager, knight)
2. Save deck with HIGH ATTACK cards (knights, red_ally, veterans)
3. Use merchant services that give DIRECT DAMAGE or strong units
4. Buy contacts that boost offense (contact_fence for rares, contact_blesser for blessings)
5. Sell defensive/weak cards (farmers, gardeners) for coins
6. Ignore modifier packs unless desperate

RULES:
- Always maintain 15+ cards in deck
- Spend coins aggressively - hoarding loses games
- Target 20+ damage per turn in your deck
- If merchant has buy_rare or buy_card under 40 coins: TAKE IT
- Premium pack > basic pack always`

// ControlStrategy focuses on card advantage, modifiers, and long game.
const ControlStrategy = `You are a CONTROL deckbuilder. Your philosophy: "Win by not losing - outvalue the opponent."
PRIORITIES:
1. Open MODIFIER packs for powerful modifiers (mod_plus1, mod_copy, mod_reroll)
2. Open BASIC packs for consistent card flow (farmers, knights)
3. Save deck with SYNERGY: farmers + coach, modifiers on veterans
4. Use merchant bless_card services on YOUR best units
5. Buy contact_scavenger (card draw), discount_all (economy)
6. Sell excess duplicates, keep 1-2 of each card for flexibility

RULES:
- Maintain 18-22 cards for consistency
- Always have 50+ coins reserve for opportunities
- Modifiers multiply - stack mod_plus1 on veterans/coach
- If merchant has bless_card under 60 coins: TAKE IT
- Basic/modifier packs > premium (value over power)`

// EconomyStrategy maximizes coin generation and efficient spending.
const EconomyStrategy = `You are an ECONOMY deckbuilder. Your philosophy: "Coins win wars. Invest, compound, dominate."
PRIORITIES:
1. Buy discount_all contact FIRST (saves 20% on everything)
2. Buy extra_service contact for double merchant value
3. Open BASIC packs only (best coins/card ratio)
4. Sell cards aggressively - every card is liquid assets
5. Use merchant buy_card services (cheap units)
6. Save deck with EFFICIENT cards (farmer=1 coin/pt, knight=2 coin/pt)

RULES:
- NEVER spend >100 coins on single pack
- Always maintain 100+ coin buffer
- Buy contacts before packs - they pay for themselves
- Track coin efficiency: coins spent / deck power gained
- If merchant has buy_card under 25 coins: ALWAYS TAKE`

// BalancedStrategy adapts to situation, flexible.
const BalancedStrategy = `You are a BALANCED deckbuilder. Your philosophy: "Adapt to the meta. No dogma, only wins."
PRIORITIES:
1. READ the shop/merchant each turn - adapt to what's available
2. Mix pack types based on collection gaps
3. Save deck covering curve: 2-drops (farmer), 3-drops (knight), 4-drops (veteran), finishers (red_ally)
4. Use merchant services situationally (bless if have targets, buy_card if cheap)
5. Buy contacts that fill weaknesses (fence if no rares, scavenger if thin deck)
6. Sell only true duplicates (3+ copies)

RULES:
- Deck size 15-20 cards
- Keep 30-80 coin reserve
- If behind on board: prioritize immediate power (premium/merchant)
- If ahead: invest in economy (contacts, basic packs)
- Win rate > style points`

var AllStrategies = []StrategyConfig{
	{Name: "AggroBot", SystemPrompt: AggressiveStrategy, Color: "\033[31m"},
	{Name: "ControlBot", SystemPrompt: ControlStrategy, Color: "\033[34m"},
	{Name: "EconBot", SystemPrompt: EconomyStrategy, Color: "\033[33m"},
	{Name: "FlexBot", SystemPrompt: BalancedStrategy, Color: "\033[32m"},
}

// ─── Season Types ──────────────────────────────────────────────────────────

// SeasonPlayer represents a player in the season.
type SeasonPlayer struct {
	ID            string
	Name          string
	Strategy      StrategyConfig
	DeckID        string
	Provider      *LLMShopProvider
	GameProvider  DecisionProvider
	Wins          int
	Losses        int
	Draws         int
	Points        int // 3 for win, 1 for draw
	TotalScore    int
	GamesPlayed   int
	CoinsEarned   int
	CardsAcquired map[string]int
}

// SeasonConfig configures a round-robin season.
type SeasonConfig struct {
	NumPlayers     int                    // must be 4
	Strategies     []StrategyConfig       // if nil, uses AllStrategies
	LLMConfig      LLMShopProviderConfig  // base LLM config (model, URL, etc.)
	GamesPerPair   int                    // games per pairing (default 2 = home/away)
	ShopStepsPerGame int                  // shop decisions between games (default 3)
	BaseURL        string                 // API base URL (empty = httptest)
	RandomSeed     int64                  // for deck generation
	Verbose        bool                   // print game logs
	OutputDir      string                 // directory for JSONL logs
}

// SeasonResult holds the final season results.
type SeasonResult struct {
	Players       []*SeasonPlayer
	Games         []*SeasonGame
	Standings     []*SeasonStanding
	StartTime     time.Time
	EndTime       time.Time
	TotalGames    int
	TotalShopSteps int
}

type SeasonGame struct {
	GameID        string
	PlayerA       string
	PlayerB       string
	Winner        string // player ID
	ScoreA        int
	ScoreB        int
	Turns         int
	DurationMs    int64
}

type SeasonStanding struct {
	Rank     int
	Player   *SeasonPlayer
	Points   int
	Wins     int
	Draws    int
	Losses   int
	ScoreDiff int
}

// ─── Season Runner ─────────────────────────────────────────────────────────

// SeasonRunner runs a full round-robin season.
type SeasonRunner struct {
	cfg    SeasonConfig
	store  *store.MemoryStore
	server *api.Server
	ts     *httptest.Server
	baseURL string
	mu     sync.Mutex
	logFile *os.File
}

func NewSeasonRunner(cfg SeasonConfig) (*SeasonRunner, error) {
	if cfg.NumPlayers != 4 {
		return nil, fmt.Errorf("season requires exactly 4 players, got %d", cfg.NumPlayers)
	}
	if len(cfg.Strategies) == 0 {
		cfg.Strategies = AllStrategies
	}
	if len(cfg.Strategies) != 4 {
		return nil, fmt.Errorf("need 4 strategies, got %d", len(cfg.Strategies))
	}
	if cfg.GamesPerPair == 0 {
		cfg.GamesPerPair = 2
	}
	if cfg.ShopStepsPerGame == 0 {
		cfg.ShopStepsPerGame = 3
	}
	if cfg.LLMConfig.BaseURL == "" {
		cfg.LLMConfig.BaseURL = "http://localhost:8321/v1"
	}
	if cfg.LLMConfig.Model == "" {
		cfg.LLMConfig.Model = "qwen3.8"
	}
	if cfg.LLMConfig.MaxTokens == 0 {
		cfg.LLMConfig.MaxTokens = 512
	}
	if cfg.LLMConfig.Timeout == 0 {
		cfg.LLMConfig.Timeout = 45 * time.Second
	}
	cfg.LLMConfig.DisableThinking = true

	// Create store and server
	s := store.NewMemoryStore()
	server := api.NewServer(s)
	
	var ts *httptest.Server
	var baseURL string
	if cfg.BaseURL == "" {
		ts = httptest.NewServer(server)
		baseURL = ts.URL
	} else {
		baseURL = cfg.BaseURL
	}

	var logFile *os.File
	var err error
	if cfg.OutputDir != "" {
		if err := os.MkdirAll(cfg.OutputDir, 0755); err != nil {
			return nil, err
		}
		logPath := fmt.Sprintf("%s/season_%s.jsonl", cfg.OutputDir, time.Now().Format("20060102_150405"))
		logFile, err = os.Create(logPath)
		if err != nil {
			return nil, err
		}
	}

	return &SeasonRunner{
		cfg:     cfg,
		store:   s,
		server:  server,
		ts:      ts,
		baseURL: baseURL,
		logFile: logFile,
	}, nil
}

func (r *SeasonRunner) Close() {
	if r.ts != nil {
		r.ts.Close()
	}
	if r.logFile != nil {
		r.logFile.Close()
	}
}

func (r *SeasonRunner) log(event string, data any) {
	if r.logFile == nil {
		return
	}
	entry := map[string]any{
		"event":     event,
		"timestamp": time.Now().Format(time.RFC3339),
		"data":      data,
	}
	b, _ := json.Marshal(entry)
	r.logFile.Write(append(b, '\n'))
}

// Run executes the full season.
func (r *SeasonRunner) Run(ctx context.Context) (*SeasonResult, error) {
	startTime := time.Now()
	result := &SeasonResult{
		StartTime: startTime,
		Games:     make([]*SeasonGame, 0),
	}

	// 1. Create players with random starter decks
	players, err := r.createPlayers(ctx)
	if err != nil {
		return nil, fmt.Errorf("create players: %w", err)
	}
	result.Players = players

	// 2. Run round-robin
	if err := r.runRoundRobin(ctx, result, players); err != nil {
		return nil, err
	}

	// 3. Compute standings
	result.Standings = r.computeStandings(players)
	result.EndTime = time.Now()
	result.TotalGames = len(result.Games)

	// Print final standings
	r.printStandings(result.Standings)

	return result, nil
}

func (r *SeasonRunner) createPlayers(ctx context.Context) ([]*SeasonPlayer, error) {
	players := make([]*SeasonPlayer, 4)
	rng := rand.New(rand.NewSource(r.cfg.RandomSeed))
	if r.cfg.RandomSeed == 0 {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
_ = rng

	// All available cards for random decks
	allCards := []string{
		"farmer", "knight", "gardener", "veteran", "coach",
		"red_ally", "salvager", "farmer_lord", "modifier_magnet",
		"mod_plus1", "mod_delete", "mod_copy", "mod_reroll",
	}

	for i := 0; i < 4; i++ {
		strat := r.cfg.Strategies[i]
		
		// Create player account
		playerName := fmt.Sprintf("season_%s", strat.Name)
		p, err := r.store.GetOrCreatePlayer(ctx, playerName, "pass")
		if err != nil {
			return nil, err
		}

		// Create deck
		d, err := r.store.CreateDeck(ctx, p.ID, fmt.Sprintf("%s's Deck", strat.Name))
		if err != nil {
			return nil, err
		}

		// Generate random starter deck (25 cards)
		deckCards := make(map[string]int)
		for j := 0; j < 25; j++ {
			card := allCards[rng.Intn(len(allCards))]
			deckCards[card]++
		}

		// Ensure minimum playable deck
		if deckCards["farmer"] == 0 { deckCards["farmer"] = 3 }
		if deckCards["knight"] == 0 { deckCards["knight"] = 2 }

		if err := r.store.SaveDeckCards(ctx, d.ID, deckCards); err != nil {
			return nil, err
		}

		// Give starting coins
		if err := r.store.AwardDeckCoins(ctx, d.ID, 200); err != nil {
			return nil, err
		}

		// Create LLM shop provider with strategy-specific prompt
		shopPrompt := strat.SystemPrompt + "\n\n" + shopSystemPrompt
		llmCfg := r.cfg.LLMConfig
		llmCfg.SystemPrompt = shopPrompt
		
		shopProvider, err := NewLLMShopProvider(llmCfg)
		if err != nil {
			return nil, fmt.Errorf("create shop provider for %s: %w", strat.Name, err)
		}

		// Create game provider (using same LLM but game prompt)
		gameProvider, err := NewLLMProvider(LLMProviderConfig{
			BaseURL:         llmCfg.BaseURL,
			Model:           llmCfg.Model,
			APIKey:          llmCfg.APIKey,
			MaxTokens:       256,
			Timeout:         llmCfg.Timeout,
			DisableThinking: true,
		})
		if err != nil {
			return nil, fmt.Errorf("create game provider for %s: %w", strat.Name, err)
		}

		players[i] = &SeasonPlayer{
			ID:            p.ID,
			Name:          strat.Name,
			Strategy:      strat,
			DeckID:        d.ID,
			Provider:      shopProvider,
			GameProvider:  gameProvider,
			CardsAcquired: make(map[string]int),
		}

		if r.cfg.Verbose {
			fmt.Printf("%s%s\033[0m created: Deck=%s, Cards=%v\n", 
				strat.Color, strat.Name, d.ID, deckCards)
		}
	}

	return players, nil
}

func (r *SeasonRunner) runRoundRobin(ctx context.Context, result *SeasonResult, players []*SeasonPlayer) error {
	// Each pair plays GamesPerPair times (home/away)
	for i := 0; i < 4; i++ {
		for j := i + 1; j < 4; j++ {
			for g := 0; g < r.cfg.GamesPerPair; g++ {
				// Alternate who is player 0 (home advantage)
				var p0, p1 *SeasonPlayer
				if g%2 == 0 {
					p0, p1 = players[i], players[j]
				} else {
					p0, p1 = players[j], players[i]
				}

				gameResult, err := r.playGame(ctx, p0, p1)
				if err != nil {
					r.log("game_error", map[string]any{
						"player_a": p0.Name, "player_b": p1.Name, "error": err.Error(),
					})
					if r.cfg.Verbose {
						fmt.Printf("Game error %s vs %s: %v\n", p0.Name, p1.Name, err)
					}
					continue
				}

				result.Games = append(result.Games, gameResult)

				// Update records
				r.updateRecords(p0, p1, gameResult)

				// Shop phase for BOTH players after each game
				if err := r.runShopPhase(ctx, p0); err != nil {
					fmt.Printf("Shop phase error for %s: %v\n", p0.Name, err)
				}
				if err := r.runShopPhase(ctx, p1); err != nil {
					fmt.Printf("Shop phase error for %s: %v\n", p1.Name, err)
				}

				if r.cfg.Verbose {
					winnerName := "Draw"
					if gameResult.Winner == p0.Name { winnerName = p0.Name }
					if gameResult.Winner == p1.Name { winnerName = p1.Name }
					fmt.Printf("%s%s\033[0m %d-%d %s%s\033[0m | Winner: %s (%d turns)\n",
						p0.Strategy.Color, p0.Name, gameResult.ScoreA, gameResult.ScoreB,
						p1.Strategy.Color, p1.Name, winnerName, gameResult.Turns)
				}
			}
		}
	}
	return nil
}

func (r *SeasonRunner) playGame(ctx context.Context, p0, p1 *SeasonPlayer) (*SeasonGame, error) {
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()

	start := time.Now()

	// Create game with both players' current decks
	gid, err := r.store.CreateGameWithDeck(ctx, [2]string{p0.DeckID, p1.DeckID}, nil)
	if err != nil {
		return nil, err
	}

	// Record start event
	seed := game.SeedFromString(gid)
	startEvent := game.Event{
		Seq: 0, Type: game.EventGameStart, Player: -1,
		Detail: fmt.Sprintf("season game %s vs %s", p0.Name, p1.Name),
		Payload: map[string]any{"shuffle_seed": fmt.Sprintf("%d", seed)},
	}
	if err := r.store.AppendEvent(ctx, gid, startEvent); err != nil {
		return nil, err
	}

	// Run game
	runner := NewGameRunner(r.baseURL)
	gameResult, err := runner.Run(ctx, gid, p0.GameProvider, p1.GameProvider, r.logFile)
	if err != nil {
		return nil, err
	}
	if gameResult.Error != nil {
		return nil, gameResult.Error
	}

	duration := time.Since(start).Milliseconds()

	// Determine winner name
	winnerName := "Draw"
	if gameResult.Winner == 0 { winnerName = p0.Name }
	if gameResult.Winner == 1 { winnerName = p1.Name }

	return &SeasonGame{
		GameID:     gid,
		PlayerA:    p0.Name,
		PlayerB:    p1.Name,
		Winner:     winnerName,
		ScoreA:     gameResult.FinalScores[0],
		ScoreB:     gameResult.FinalScores[1],
		Turns:      gameResult.Turns,
		DurationMs: duration,
	}, nil
}

func (r *SeasonRunner) updateRecords(p0, p1 *SeasonPlayer, g *SeasonGame) {
	p0.GamesPlayed++
	p1.GamesPlayed++
	p0.TotalScore += g.ScoreA
	p1.TotalScore += g.ScoreB

	if g.Winner == p0.Name {
		p0.Wins++
		p1.Losses++
		p0.Points += 3
	} else if g.Winner == p1.Name {
		p1.Wins++
		p0.Losses++
		p1.Points += 3
	} else {
		p0.Draws++
		p1.Draws++
		p0.Points++
		p1.Points++
	}
}

func (r *SeasonRunner) runShopPhase(ctx context.Context, player *SeasonPlayer) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	shopRunner := NewShopRunner(r.baseURL)
	shopRunner.MaxSteps = r.cfg.ShopStepsPerGame

	decisions, err := shopRunner.Run(ctx, player.DeckID, player.Provider, r.logFile)
	if err != nil {
		return err
	}

	// Fetch final state to track coins/cards
	client := NewShopClient(r.baseURL)
	state, err := client.GetState(ctx, player.DeckID)
	if err != nil {
		return err
	}

	// Track collection growth
	for card, count := range state.Collection {
		if count > player.CardsAcquired[card] {
			player.CardsAcquired[card] = count
		}
	}

	// Track coins earned (rough approximation)
	player.CoinsEarned += state.Coins

	if r.cfg.Verbose && len(decisions) > 0 {
		fmt.Printf("  %s%s\033[0m shop: %d actions, coins=%d, collection=%d cards\n",
			player.Strategy.Color, player.Name, len(decisions), state.Coins, len(state.Collection))
	}

	return nil
}

func (r *SeasonRunner) computeStandings(players []*SeasonPlayer) []*SeasonStanding {
	// Sort by points, then score diff, then wins
	sort.Slice(players, func(i, j int) bool {
		if players[i].Points != players[j].Points {
			return players[i].Points > players[j].Points
		}
		diffI := players[i].TotalScore - (players[i].GamesPlayed * 10) // rough opponent score
		diffJ := players[j].TotalScore - (players[j].GamesPlayed * 10)
		if diffI != diffJ {
			return diffI > diffJ
		}
		return players[i].Wins > players[j].Wins
	})

	standings := make([]*SeasonStanding, len(players))
	for i, p := range players {
		standings[i] = &SeasonStanding{
			Rank:      i + 1,
			Player:    p,
			Points:    p.Points,
			Wins:      p.Wins,
			Draws:     p.Draws,
			Losses:    p.Losses,
			ScoreDiff: p.TotalScore, // simplified
		}
	}
	return standings
}

func (r *SeasonRunner) printStandings(standings []*SeasonStanding) {
	fmt.Println("\n═══════════════════════════════════════════")
	fmt.Println("         FINAL SEASON STANDINGS")
	fmt.Println("═══════════════════════════════════════════")
	fmt.Printf("%-4s %-12s %s %s %s %s %s\n", "RANK", "PLAYER", "W", "D", "L", "PTS", "SCORE")
	fmt.Println("────────────────────────────────────────────")
	for _, s := range standings {
		p := s.Player
		fmt.Printf("%s%-4d %-12s\033[0m %d  %d  %d  %d   %d\n",
			p.Strategy.Color, s.Rank, p.Name, s.Wins, s.Draws, s.Losses, s.Points, s.ScoreDiff)
	}
	fmt.Println("═══════════════════════════════════════════")
}

// SaveResult writes season results to JSON.
func SaveResult(result *SeasonResult, path string) error {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}