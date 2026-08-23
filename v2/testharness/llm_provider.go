// Package testharness provides the LLMProvider for AI players using LLMs.
package testharness

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// LLMProviderConfig holds configuration for the LLM provider.
type LLMProviderConfig struct {
	Client      LLMClient
	PlayerIndex int
	Memory      *AgentMemory
	Prompts     *PromptTemplates
	MemoryPath  string // optional: path to persist memory
	Debug       bool   // log prompts/responses
}

// LLMProvider implements DecisionProvider using an LLM.
type LLMProvider struct {
	client      LLMClient
	playerIndex int
	memory      *AgentMemory
	prompts     *PromptTemplates
	memoryPath  string
	debug       bool
}

// NewLLMProvider creates a new LLM provider.
func NewLLMProvider(cfg LLMProviderConfig) *LLMProvider {
	if cfg.Prompts == nil {
		cfg.Prompts = NewPromptTemplates()
	}
	if cfg.Memory == nil {
		cfg.Memory = NewAgentMemory()
	}
	return &LLMProvider{
		client:      cfg.Client,
		playerIndex: cfg.PlayerIndex,
		memory:      cfg.Memory,
		prompts:     cfg.Prompts,
		memoryPath:  cfg.MemoryPath,
		debug:       cfg.Debug,
	}
}

// Decide implements DecisionProvider.
func (p *LLMProvider) Decide(ctx context.Context, view StateView) (Decision, error) {
	// Only act on our turn
	if view.CurrentTurn != p.playerIndex {
		return Decision{Turn: view.Turn, Player: view.CurrentTurn, Type: "end_turn"}, nil
	}

	// Game over
	if view.Phase == "game_over" {
		return Decision{Turn: view.Turn, Player: p.playerIndex, Type: "end_turn"}, nil
	}

	// Build prompt data
	_, winLoss, strategy := p.memory.FormatForPrompt()
	data := GameplayPromptData{
		PlayerIndex:     p.playerIndex,
		Turn:            view.Turn,
		Phase:           view.Phase,
		MyScore:         view.You.Score,
		OppScore:        view.Opponent.Score,
		Hand:            view.You.Hand,
		Board:           view.You.Board,
		OpponentBoard:   view.Opponent.Board,
		DeckRemaining:   view.DeckLeft,
		PlaysUsed:       view.You.PlaysUsed,
		MaxPlays:        view.You.MaxPlays,
		DeckComposition: p.memory.DeckComposition,
		WinLossRecord:   winLoss,
		StrategyNotes:   strategy,
	}

	prompt := p.prompts.FormatGameplayPrompt(data)

	if p.debug {
		fmt.Printf("[LLM P%d] Prompt:\n%s\n", p.playerIndex, prompt)
	}

	// Get completion
	response, err := p.client.Complete(ctx, prompt)
	if err != nil {
		// Fallback: end turn
		return Decision{Turn: view.Turn, Player: p.playerIndex, Type: "end_turn"}, nil
	}

	if p.debug {
		fmt.Printf("[LLM P%d] Response: %s\n", p.playerIndex, response)
	}

	// Parse JSON response
	decision, err := p.parseResponse(response, view.Turn)
	if err != nil {
		if p.debug {
			fmt.Printf("[LLM P%d] Parse error: %v, raw: %s\n", p.playerIndex, err, response)
		}
		// Fallback
		return Decision{Turn: view.Turn, Player: p.playerIndex, Type: "end_turn"}, nil
	}

	return decision, nil
}

// LLMResponse is the expected JSON response from the LLM.
type LLMResponse struct {
	Action    string                 `json:"action"`
	Payload   map[string]interface{} `json:"payload,omitempty"`
	Reasoning string                 `json:"reasoning,omitempty"`
}

func (p *LLMProvider) parseResponse(response string, turn int) (Decision, error) {
	// Extract JSON from response (might have extra text)
	jsonStr := extractJSON(response)
	if jsonStr == "" {
		return Decision{}, fmt.Errorf("no JSON found in response")
	}

	var llmResp LLMResponse
	if err := json.Unmarshal([]byte(jsonStr), &llmResp); err != nil {
		return Decision{}, fmt.Errorf("unmarshal: %w", err)
	}

	// Validate action
	validActions := map[string]bool{
		"play_hand":         true,
		"end_turn":          true,
		"discard_hand_card": true,
	}
	if !validActions[llmResp.Action] {
		return Decision{}, fmt.Errorf("invalid action: %s", llmResp.Action)
	}

	return Decision{
		Turn:    turn,
		Player:  p.playerIndex,
		Type:    llmResp.Action,
		Payload: llmResp.Payload,
	}, nil
}

// extractJSON finds the first JSON object in a string.
func extractJSON(s string) string {
	start := strings.Index(s, "{")
	if start == -1 {
		return ""
	}
	depth := 0
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return ""
}

// RecordGameResult updates memory with game outcome.
// Call this after each game completes.
func (p *LLMProvider) RecordGameResult(result *GameResult) {
	won := result.Winner == p.playerIndex
	summary := GameResultSummary{
		GameID:     result.GameID,
		Won:        won,
		Turns:      result.Turns,
		FinalScore: result.FinalScores[p.playerIndex],
		OppScore:   result.FinalScores[1-p.playerIndex],
		Strategy:   p.memory.PreferredStrategy,
	}
	p.memory.RecordGame(summary)

	// Update card evaluations from decisions
	for _, logged := range result.Decisions {
		if logged.Decision.Type == "play_hand" {
			if indices, ok := logged.Decision.Payload["hand_indices"].([]interface{}); ok {
				for _, idx := range indices {
					if handIdx, ok := idx.(float64); ok {
						i := int(handIdx)
						if i >= 0 && i < len(logged.State.You.Hand) {
							cardKey := logged.State.You.Hand[i].Key
							p.memory.UpdateCardEval(cardKey, won, 1)
						}
					}
				}
			}
		}
	}

	// Persist if path configured
	if p.memoryPath != "" {
		_ = p.memory.Save(p.memoryPath)
	}
}

// ShopDecide makes shop phase decisions (not part of DecisionProvider interface).
// Returns a sequence of shop actions.
func (p *LLMProvider) ShopDecide(ctx context.Context, gameNum int, won bool, coins int, collection, deck map[string]int, catalog []PackInfo) ([]Decision, error) {
	data := ShopPromptData{
		GameNum:     gameNum,
		Won:         won,
		Coins:       coins,
		Collection:  collection,
		Deck:        deck,
		PackCatalog: catalog,
	}
	prompt := p.prompts.FormatShopPrompt(data)

	if p.debug {
		fmt.Printf("[LLM P%d Shop] Prompt:\n%s\n", p.playerIndex, prompt)
	}

	response, err := p.client.Complete(ctx, prompt)
	if err != nil {
		return []Decision{{Type: "done"}}, nil
	}

	if p.debug {
		fmt.Printf("[LLM P%d Shop] Response: %s\n", p.playerIndex, response)
	}

	// Parse - could be multiple actions, but for now just one
	jsonStr := extractJSON(response)
	if jsonStr == "" {
		return []Decision{{Type: "done"}}, nil
	}

	var shopResp LLMResponse
	if err := json.Unmarshal([]byte(jsonStr), &shopResp); err != nil {
		return []Decision{{Type: "done"}}, nil
	}

	return []Decision{{
		Turn:    gameNum,
		Player:  p.playerIndex,
		Type:    shopResp.Action,
		Payload: shopResp.Payload,
	}}, nil
}