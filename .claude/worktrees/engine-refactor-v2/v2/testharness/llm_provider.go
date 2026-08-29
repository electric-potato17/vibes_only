// Package testharness provides built-in decision providers for testing.
package testharness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

// LLMProviderConfig holds configuration for an OpenAI-compatible LLM provider.
type LLMProviderConfig struct {
	BaseURL     string        // e.g., "http://localhost:11434/v1" for ollama, "http://localhost:1234/v1" for LM Studio
	Model       string        // model name (e.g., "glm-4.7-flash:latest")
	APIKey      string        // optional, for LM Studio or other providers that need it
	MaxTokens   int           // max tokens per response (default 256)
	Timeout     time.Duration // request timeout (default 30s)
	SystemPrompt string       // optional custom system prompt
}

// LLMProvider is a DecisionProvider that calls an OpenAI-compatible API.
// Works with ollama, LM Studio, and other OpenAI-compatible servers.
type LLMProvider struct {
	client   *http.Client
	baseURL  string
	model    string
	apiKey   string
	maxTokens int
	systemPrompt string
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
		// Allow empty for ollama; some providers need a dummy key
		config.APIKey = os.Getenv("LLM_API_KEY")
	}

	if config.SystemPrompt == "" {
		config.SystemPrompt = defaultSystemPrompt
	}

	return &LLMProvider{
		client:   &http.Client{Timeout: config.Timeout},
		baseURL:  config.BaseURL,
		model:    config.Model,
		apiKey:   config.APIKey,
		maxTokens: config.MaxTokens,
		systemPrompt: config.SystemPrompt,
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

Pick exactly one action per turn. Use the play_card tool to play a card from your hand (passing hand_index), discard_hand_card to discard (passing hand_index), or end_turn to end your turn.

Be brief: prioritize playing high-score cards (knight > farmer) and using red_ally chains when profitable.`

// openAIRequest is the request body for OpenAI-compatible chat completions API.
type openAIRequest struct {
	Model    string          `json:"model"`
	MaxTokens int            `json:"max_tokens"`
	Messages []openAIMessage `json:"messages"`
	Tools    []openAITool    `json:"tools,omitempty"`
}

type openAIMessage struct {
	Role    string        `json:"role"`
	Content string        `json:"content,omitempty"`
	ToolCalls []openAIToolCall `json:"tool_calls,omitempty"`
}

type openAITool struct {
	Type     string       `json:"type"`
	Function openAIToolFn `json:"function"`
}

type openAIToolFn struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type openAIToolCall struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Function openAIToolCallFn `json:"function"`
}

type openAIToolCallFn struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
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

	// Build tools for function calling
	tools := []openAITool{
		{
			Type: "function",
			Function: openAIToolFn{
				Name:        "play_card",
				Description: "Play a card from your hand to your board. Costs 1 play (you have 3 per turn).",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"hand_index": map[string]any{"type": "integer", "minimum": 0},
					},
					"required": []string{"hand_index"},
				},
			},
		},
		{
			Type: "function",
			Function: openAIToolFn{
				Name:        "discard_hand_card",
				Description: "Discard a card from your hand to trigger discard effects.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"hand_index": map[string]any{"type": "integer", "minimum": 0},
					},
					"required": []string{"hand_index"},
				},
			},
		},
		{
			Type: "function",
			Function: openAIToolFn{
				Name:        "end_turn",
				Description: "End your turn. Any score from cards on your board is added at turn end.",
				Parameters: map[string]any{
					"type":       "object",
					"properties": map[string]any{},
				},
			},
		},
	}

	req := openAIRequest{
		Model:    p.model,
		MaxTokens: p.maxTokens,
		Messages: []openAIMessage{
			{Role: "system", Content: p.systemPrompt},
			{Role: "user", Content: fmt.Sprintf("Current game state:\n%s\n\nPick an action.", string(stateJSON))},
		},
		Tools: tools,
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

	// Check for tool calls
	if len(msg.ToolCalls) > 0 {
		tc := msg.ToolCalls[0]
		var input struct {
			HandIndex int `json:"hand_index"`
		}
		if err := json.Unmarshal(tc.Function.Arguments, &input); err != nil {
			return Decision{}, fmt.Errorf("decode tool input: %w", err)
		}
		d := Decision{
			Turn:    view.Turn,
			Player:  view.CurrentTurn,
			Type:    tc.Function.Name,
		}
		if tc.Function.Name == "play_card" || tc.Function.Name == "discard_hand_card" {
			d.Payload = map[string]any{"hand_index": input.HandIndex}
		}
		return d, nil
	}

	// No tool call - model returned plain text. Try to parse as JSON or fallback.
	// This happens if the model doesn't support function calling.
	return Decision{}, fmt.Errorf("no tool_use in response (model may not support function calling)")
}