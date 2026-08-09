package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

// ClaudeProvider is a DecisionProvider that asks the Anthropic Messages API
// for the next action. The state is passed as a structured prompt and the
// model responds with a tool call (action + payload) so we get reliable
// structured output without parsing free-form text.
//
// Requires ANTHROPIC_API_KEY in the environment. If the env var is empty,
// NewClaudeProvider returns an error so the CLI fails fast instead of
// producing silent 401s.
//
// Model defaults to "claude-haiku-4-5" — cheap, fast, and more than capable
// for a card game. Override with WithModel if you want Sonnet/Opus.
//
// Prompt caching: the system prompt and tool definitions are marked with
// cache_control so Anthropic caches them across calls. Subsequent turns
// only pay for the user-message portion (the state JSON), which is the
// dominant cost over a full game.
type ClaudeProvider struct {
	apiKey  string
	model   string
	hc      *http.Client
	baseURL string
}

const defaultClaudeBase = "https://api.anthropic.com/v1"
const defaultClaudeModel = "claude-haiku-4-5"

func NewClaudeProvider() (*ClaudeProvider, error) {
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		return nil, fmt.Errorf("ANTHROPIC_API_KEY not set")
	}
	return &ClaudeProvider{
		apiKey:  key,
		model:   defaultClaudeModel,
		hc:      &http.Client{Timeout: 30 * time.Second},
		baseURL: defaultClaudeBase,
	}, nil
}

// WithModel returns a copy with a different model. Used by tests/CLI.
func (p *ClaudeProvider) WithModel(model string) *ClaudeProvider {
	c := *p
	c.model = model
	return &c
}

// systemPrompt is shared across all Decide calls. Marked with cache_control
// in the request body so Anthropic caches it across calls.
const systemPrompt = `You are playing a card game. The state below shows your hand, your board, your opponent's board, current scores, and whose turn it is.

Rules:
- Goal: be the first player to reach 20 score.
- Each turn you may play up to 3 cards from your hand to your board. Cards on the board contribute their score at turn end (e.g. farmer +2).
- You may also discard a hand card to trigger discard effects (e.g. salvager draws you a new card).
- red_ally: scores 1 whenever any card is played (board only).
- red_ally_score: scores 1 whenever any score is gained (chain).
- salvager: draws 1 card whenever any card is discarded.

Pick exactly one action per turn. Use the play_card tool to play a card from your hand (passing hand_index), discard_hand_card to discard (passing hand_index), or end_turn to end your turn.

Be brief: prioritize playing high-score cards (knight > farmer) and using red_ally chains when profitable.`

// cacheControl is the marker shape for Anthropic's prompt caching. Attached
// to system prompts and tool definitions to cache them across calls.
type cacheControl struct {
	Type string `json:"type"`
}

// claudeRequest is the request body for the Messages API.
type claudeRequest struct {
	Model     string             `json:"model"`
	MaxTokens int                `json:"max_tokens"`
	System    []claudeSystemBlock `json:"system"`
	Tools     []claudeTool       `json:"tools"`
	Messages  []claudeMessage    `json:"messages"`
}

type claudeSystemBlock struct {
	Type         string        `json:"type"`
	Text         string        `json:"text"`
	CacheControl *cacheControl `json:"cache_control,omitempty"`
}

type claudeTool struct {
	Name         string         `json:"name"`
	Description  string         `json:"description,omitempty"`
	InputSchema  map[string]any `json:"input_schema"`
	CacheControl *cacheControl  `json:"cache_control,omitempty"`
}

type claudeMessage struct {
	Role    string           `json:"role"`
	Content []claudeContent  `json:"content"`
}

type claudeContent struct {
	Type  string          `json:"type"`
	Text  string          `json:"text,omitempty"`
	// Tool use fields
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
}

type claudeResponse struct {
	Content []claudeContent `json:"content"`
	Error   *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (p *ClaudeProvider) Decide(ctx context.Context, view StateView) (Decision, error) {
	// Serialize the state to JSON for the user message.
	stateJSON, err := json.Marshal(view)
	if err != nil {
		return Decision{}, fmt.Errorf("marshal state: %w", err)
	}

	// The cache_control marker is a hint to Anthropic's caching layer. Tools
	// are cached together with the system prompt, so we tag the LAST tool
	// (which is enough to mark the whole tools block as cacheable).
	req := claudeRequest{
		Model:     p.model,
		MaxTokens: 256,
		System: []claudeSystemBlock{
			{
				Type:         "text",
				Text:         systemPrompt,
				CacheControl: &cacheControl{Type: "ephemeral"},
			},
		},
		Tools: []claudeTool{
			{
				Name:        "play_card",
				Description: "Play a card from your hand to your board. Costs 1 play (you have 3 per turn).",
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"hand_index": map[string]any{"type": "integer", "minimum": 0},
					},
					"required": []string{"hand_index"},
				},
			},
			{
				Name:        "discard_hand_card",
				Description: "Discard a card from your hand to trigger discard effects.",
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"hand_index": map[string]any{"type": "integer", "minimum": 0},
					},
					"required": []string{"hand_index"},
				},
			},
			{
				Name:        "end_turn",
				Description: "End your turn. Any score from cards on your board is added at turn end.",
				InputSchema: map[string]any{
					"type":       "object",
					"properties": map[string]any{},
				},
			},
		},
		Messages: []claudeMessage{
			{
				Role: "user",
				Content: []claudeContent{
					{Type: "text", Text: fmt.Sprintf("Current game state:\n%s\n\nPick an action.", stateJSON)},
				},
			},
		},
	}
	// Tag the last tool with cache_control so the whole tools array is cached.
	req.Tools[len(req.Tools)-1].CacheControl = &cacheControl{Type: "ephemeral"}

	body, err := json.Marshal(req)
	if err != nil {
		return Decision{}, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/messages", bytes.NewReader(body))
	if err != nil {
		return Decision{}, fmt.Errorf("new request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := p.hc.Do(httpReq)
	if err != nil {
		return Decision{}, fmt.Errorf("call api: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return Decision{}, fmt.Errorf("api status %d", resp.StatusCode)
	}

	var apiResp claudeResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return Decision{}, fmt.Errorf("decode response: %w", err)
	}
	if apiResp.Error != nil {
		return Decision{}, fmt.Errorf("api error: %s", apiResp.Error.Message)
	}

	// Find the tool_use content block. If the model returned plain text
	// instead, surface that as an error so we know we need to refine the
	// prompt or the tool definitions.
	for _, c := range apiResp.Content {
		if c.Type == "tool_use" {
			var input struct {
				HandIndex int `json:"hand_index"`
			}
			if err := json.Unmarshal(c.Input, &input); err != nil {
				return Decision{}, fmt.Errorf("decode tool input: %w", err)
			}
			d := Decision{
				Turn:    view.Turn,
				Player:  view.CurrentTurn,
				Type:    c.Name,
			}
			if c.Name == "play_card" || c.Name == "discard_hand_card" {
				d.Payload = map[string]any{"hand_index": input.HandIndex}
			}
			return d, nil
		}
	}
	return Decision{}, fmt.Errorf("no tool_use in response (model may need better prompting)")
}