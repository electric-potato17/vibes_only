// Package testharness provides built-in decision providers for testing.
package testharness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

// LLMProviderConfig holds configuration for an OpenAI-compatible LLM provider.
type LLMProviderConfig struct {
	BaseURL         string        // e.g., "http://localhost:11434/v1" for ollama, "http://localhost:1234/v1" for LM Studio
	Model           string        // model name (e.g., "glm-4.7-flash:latest")
	APIKey          string        // optional, for LM Studio or other providers that need it
	MaxTokens       int           // max tokens per response (default 256)
	Timeout         time.Duration // request timeout (default 30s)
	SystemPrompt    string        // optional custom system prompt
	DisableThinking bool          // if true, pass chat_template_kwargs.enable_thinking=false (for OMLX/Qwen)
}

// LLMProvider is a DecisionProvider that calls an OpenAI-compatible API.
// Works with ollama, LM Studio, OMLX, and other OpenAI-compatible servers.
// Uses plain JSON output (no function calling required).
type LLMProvider struct {
	client          *http.Client
	baseURL         string
	model           string
	apiKey          string
	maxTokens       int
	systemPrompt    string
	disableThinking bool
}

// NewLLMProvider creates a provider for an OpenAI-compatible API.
// If config.BaseURL is empty, it defaults to ollama at http://localhost:11434/v1.
// If config.Model is empty, it defaults to "glm-4.7-flash:latest".
func NewLLMProvider(config LLMProviderConfig) (*LLMProvider, error) {
	if config.BaseURL == "" {
		config.BaseURL = "http://localhost:11434/v1"
	}
	if config.Model == "" {
		config.Model = "glm-4.7-flash:latest"
	}
	if config.MaxTokens == 0 {
		config.MaxTokens = 256
	}
	if config.Timeout == 0 {
		config.Timeout = 30 * time.Second
	}
	if config.APIKey == "" {
		config.APIKey = os.Getenv("LLM_API_KEY")
	}

	if config.SystemPrompt == "" {
		config.SystemPrompt = defaultSystemPrompt
	}

	return &LLMProvider{
		client:          &http.Client{Timeout: config.Timeout},
		baseURL:         config.BaseURL,
		model:           config.Model,
		apiKey:          config.APIKey,
		maxTokens:       config.MaxTokens,
		systemPrompt:    config.SystemPrompt,
		disableThinking: config.DisableThinking,
	}, nil
}

const defaultSystemPrompt = `You are playing a card game. The state below shows your hand, your board, your opponent's board, current scores, and whose turn it is.

Rules:
- Goal: be the first player to reach 20 score.
- Each turn you may play up to 3 cards from your hand to your board. Cards on the board contribute their score at turn end (e.g. farmer +2).
- You may also discard a hand card to trigger discard effects (e.g. salvager draws you a new card).
- red_ally: scores 1 whenever any card is played (board only).
- red_ally_score: scores 1 whenever any score is gained (chain).
- salvager: draws 1 card whenever any card is discarded.

RESPOND WITH ONLY A SINGLE JSON OBJECT (no markdown, no explanation):
{
  "type": "play_hand" | "discard_hand_card" | "end_turn",
  "hand_indices": [0, 1, 2]  // for play_hand: indices of cards to play
  "hand_index": 0            // for discard: index to discard
}

Examples:
{"type": "play_hand", "hand_indices": [0, 1]}
{"type": "discard_hand_card", "hand_index": 2}
{"type": "end_turn"}

Be brief: prioritize playing high-score cards (knight > farmer) and using red_ally chains when profitable.`

// openAIRequest is the request body for OpenAI-compatible chat completions API.
// OMLX extends this with chat_template_kwargs for thinking control.
type openAIRequest struct {
	Model              string          `json:"model"`
	MaxTokens          int             `json:"max_tokens"`
	Messages           []openAIMessage `json:"messages"`
	ChatTemplateKwargs map[string]bool `json:"chat_template_kwargs,omitempty"`
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIResponse struct {
	Choices []openAIChoice `json:"choices"`
	Error   *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type openAIChoice struct {
	Message openAIMessage `json:"message"`
}

// Decide implements DecisionProvider by calling the OpenAI-compatible API.
func (p *LLMProvider) Decide(ctx context.Context, view StateView) (Decision, error) {
	// Serialize the state to JSON for the user message.
	stateJSON, err := json.MarshalIndent(view, "", "  ")
	if err != nil {
		return Decision{}, fmt.Errorf("marshal state: %w", err)
	}

	req := openAIRequest{
		Model:     p.model,
		MaxTokens: p.maxTokens,
		Messages: []openAIMessage{
			{Role: "system", Content: p.systemPrompt},
			{Role: "user", Content: fmt.Sprintf("Current game state:\n%s\n\nOutput ONLY the JSON action.", string(stateJSON))},
		},
	}
	if p.disableThinking {
		req.ChatTemplateKwargs = map[string]bool{"enable_thinking": false}
	}

	body, err := json.Marshal(req)
	if err != nil {
		return Decision{}, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Decision{}, fmt.Errorf("new request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return Decision{}, fmt.Errorf("call api: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e struct{ Error struct{ Message string `json:"message"` } `json:"error"` }
		_ = json.NewDecoder(resp.Body).Decode(&e)
		return Decision{}, fmt.Errorf("api status %d: %s", resp.StatusCode, e.Error.Message)
	}

	var apiResp openAIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return Decision{}, fmt.Errorf("decode response: %w", err)
	}
	if apiResp.Error != nil {
		return Decision{}, fmt.Errorf("api error: %s", apiResp.Error.Message)
	}
	if len(apiResp.Choices) == 0 {
		return Decision{}, fmt.Errorf("no choices in response")
	}

	msg := apiResp.Choices[0].Message
	content := strings.TrimSpace(msg.Content)

	// Extract JSON from response (handle markdown code blocks)
	content = extractJSON(content)

	var action struct {
		Type        string `json:"type"`
		HandIndices []int  `json:"hand_indices"`
		HandIndex   int    `json:"hand_index"`
	}
	if err := json.Unmarshal([]byte(content), &action); err != nil {
		return Decision{}, fmt.Errorf("parse JSON action: %w (got: %s)", err, content)
	}

	d := Decision{
		Turn:    view.Turn,
		Player:  view.CurrentTurn,
		Type:    action.Type,
	}
	switch action.Type {
	case "play_hand":
		if len(action.HandIndices) == 0 {
			return Decision{}, fmt.Errorf("play_hand requires hand_indices")
		}
		d.Payload = map[string]any{"hand_indices": action.HandIndices}
	case "discard_hand_card":
		d.Payload = map[string]any{"hand_index": action.HandIndex}
	case "end_turn":
		d.Payload = map[string]any{}
	default:
		return Decision{}, fmt.Errorf("unknown action type: %s", action.Type)
	}
	return d, nil
}

// extractJSON extracts JSON from response, handling markdown code blocks.
func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	// Remove markdown code blocks
	if strings.HasPrefix(s, "```") {
		lines := strings.Split(s, "\n")
		var jsonLines []bool
		inCode := false
		for _, line := range lines {
			if strings.HasPrefix(line, "```") {
				inCode = !inCode
				continue
			}
			if inCode {
				jsonLines = append(jsonLines, true)
			} else {
				jsonLines = append(jsonLines, false)
			}
		}
		var out []string
		for i, line := range lines {
			if jsonLines[i] {
				out = append(out, line)
			}
		}
		s = strings.Join(out, "\n")
	}
	// Find first { and last }
	first := strings.Index(s, "{")
	last := strings.LastIndex(s, "}")
	if first >= 0 && last > first {
		s = s[first : last+1]
	}
	return strings.TrimSpace(s)
}