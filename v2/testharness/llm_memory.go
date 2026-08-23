// Package testharness provides memory persistence for LLM agents across games.
package testharness

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// CardEval represents learned evaluation of a card.
type CardEval struct {
	AvgScorePerPlay float64 `json:"avg_score_per_play"`
	WinRateWhenPlayed float64 `json:"win_rate_when_played"`
	TimesPlayed     int     `json:"times_played"`
	TimesWon        int     `json:"times_won"`
}

// ShopPrefs represents learned shop preferences.
type ShopPrefs struct {
	PreferredPackTypes []string `json:"preferred_pack_types"`
	SellThreshold      int      `json:"sell_threshold"` // score below which to sell
	RerollAggressiveness float64 `json:"reroll_aggressiveness"`
}

// GameResultSummary is a compact record of a game outcome.
type GameResultSummary struct {
	GameID      string  `json:"game_id"`
	Won         bool    `json:"won"`
	Turns       int     `json:"turns"`
	FinalScore  int     `json:"final_score"`
	OppScore    int     `json:"opp_score"`
	Strategy    string  `json:"strategy"`
}

// AgentMemory holds persistent state for an LLM agent across games.
type AgentMemory struct {
	mu                 sync.RWMutex
	DeckComposition    map[string]int       `json:"deck_composition"`
	WinLossRecord      []GameResultSummary  `json:"win_loss_record"`
	PreferredStrategy  string               `json:"preferred_strategy"`
	CardEvaluations    map[string]CardEval  `json:"card_evaluations"`
	ShopPreferences    ShopPrefs            `json:"shop_preferences"`
	GameCount          int                  `json:"game_count"`
	TotalWins          int                  `json:"total_wins"`
	TotalLosses        int                  `json:"total_losses"`
}

// NewAgentMemory creates a new memory with defaults.
func NewAgentMemory() *AgentMemory {
	return &AgentMemory{
		DeckComposition:  make(map[string]int),
		WinLossRecord:    make([]GameResultSummary, 0),
		CardEvaluations:  make(map[string]CardEval),
		ShopPreferences: ShopPrefs{
			PreferredPackTypes:    []string{"basic"},
			SellThreshold:         1,
			RerollAggressiveness:  0.3,
		},
		PreferredStrategy: "balanced",
	}
}

// RecordGame updates memory with a game result.
func (m *AgentMemory) RecordGame(summary GameResultSummary) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.GameCount++
	if summary.Won {
		m.TotalWins++
	} else {
		m.TotalLosses++
	}
	m.WinLossRecord = append(m.WinLossRecord, summary)

	// Keep only last 50 games
	if len(m.WinLossRecord) > 50 {
		m.WinLossRecord = m.WinLossRecord[len(m.WinLossRecord)-50:]
	}
}

// UpdateDeckComposition updates the known deck composition.
func (m *AgentMemory) UpdateDeckComposition(deck map[string]int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.DeckComposition = deck
}

// UpdateCardEval updates evaluation for a card.
func (m *AgentMemory) UpdateCardEval(cardKey string, won bool, scoreGained int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	eval := m.CardEvaluations[cardKey]
	eval.TimesPlayed++
	if won {
		eval.TimesWon++
	}
	eval.WinRateWhenPlayed = float64(eval.TimesWon) / float64(eval.TimesPlayed)
	// Simple running average
	eval.AvgScorePerPlay = (eval.AvgScorePerPlay*float64(eval.TimesPlayed-1) + float64(scoreGained)) / float64(eval.TimesPlayed)
	m.CardEvaluations[cardKey] = eval
}

// GetCardEval returns evaluation for a card.
func (m *AgentMemory) GetCardEval(cardKey string) CardEval {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.CardEvaluations[cardKey]
}

// GetWinRate returns overall win rate.
func (m *AgentMemory) GetWinRate() float64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.GameCount == 0 {
		return 0
	}
	return float64(m.TotalWins) / float64(m.GameCount)
}

// GetRecentForm returns win rate over last N games.
func (m *AgentMemory) GetRecentForm(n int) float64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.WinLossRecord) == 0 {
		return 0
	}
	start := len(m.WinLossRecord) - n
	if start < 0 {
		start = 0
	}
	wins := 0
	for i := start; i < len(m.WinLossRecord); i++ {
		if m.WinLossRecord[i].Won {
			wins++
		}
	}
	return float64(wins) / float64(len(m.WinLossRecord)-start)
}

// FormatForPrompt returns a summary string for the gameplay prompt.
func (m *AgentMemory) FormatForPrompt() (deckComp, winLoss, strategy string) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Deck composition
	var deckParts []string
	for k, v := range m.DeckComposition {
		deckParts = append(deckParts, fmt.Sprintf("%s:%d", k, v))
	}
	deckComp = "{" + strings.Join(deckParts, ", ") + "}"

	// Win/loss record
	winLoss = fmt.Sprintf("%dW/%dL (%.1f%%)", m.TotalWins, m.TotalLosses, m.GetWinRate()*100)

	// Strategy notes
	strategy = m.PreferredStrategy
	if m.GameCount > 0 {
		strategy += fmt.Sprintf(" | recent form: %.1f%%", m.GetRecentForm(10)*100)
	}
	return
}

// Save writes memory to a JSON file.
func (m *AgentMemory) Save(path string) error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}

	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

// LoadAgentMemory reads memory from a JSON file.
func LoadAgentMemory(path string) (*AgentMemory, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return NewAgentMemory(), nil
		}
		return nil, err
	}

	var m AgentMemory
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}

	// Ensure maps are initialized
	if m.DeckComposition == nil {
		m.DeckComposition = make(map[string]int)
	}
	if m.WinLossRecord == nil {
		m.WinLossRecord = make([]GameResultSummary, 0)
	}
	if m.CardEvaluations == nil {
		m.CardEvaluations = make(map[string]CardEval)
	}
	if m.ShopPreferences.PreferredPackTypes == nil {
		m.ShopPreferences.PreferredPackTypes = []string{"basic"}
	}
	if m.ShopPreferences.SellThreshold == 0 {
		m.ShopPreferences.SellThreshold = 1
	}
	if m.PreferredStrategy == "" {
		m.PreferredStrategy = "balanced"
	}

	return &m, nil
}