// Package testharness provides LLM client implementations for AI players.
package testharness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// LLMClient is the interface for getting completions from an LLM.
type LLMClient interface {
	Complete(ctx context.Context, prompt string) (string, error)
}

// OpenAICompatibleClient talks to any OpenAI-compatible API (lmstudio, ollama, etc.).
type OpenAICompatibleClient struct {
	BaseURL      string
	Model        string
	APIKey       string
	HTTPClient   *http.Client
	Temperature  float64
	MaxTokens    int
	UseStructuredOutput bool
}

func NewOpenAICompatibleClient(baseURL, model, apiKey string) *OpenAICompatibleClient {
	if baseURL == "" {
		baseURL = "http://localhost:1234/v1"
	}
	return &OpenAICompatibleClient{
		BaseURL:              baseURL,
		Model:                model,
		APIKey:               apiKey,
		HTTPClient:           &http.Client{Timeout: 120 * time.Second},
		Temperature:          0.1,
		MaxTokens:            200,
		UseStructuredOutput:  true,
	}
}

type openAIRequest struct {
	Model            string              `json:"model"`
	Messages         []openAIMessage     `json:"messages"`
	Temperature      float64             `json:"temperature"`
	MaxTokens        int                 `json:"max_tokens"`
	ResponseFormat   *openAIResponseFormat `json:"response_format,omitempty"`
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIResponseFormat struct {
	Type       string             `json:"type"`
	JSONSchema *openAIJSONSchema  `json:"json_schema,omitempty"`
}

type openAIJSONSchema struct {
	Name   string                 `json:"name"`
	Schema map[string]interface{} `json:"schema"`
	Strict bool                   `json:"strict"`
}

type openAIResponse struct {
	Choices []openAIChoice `json:"choices"`
	Error   *openAIError   `json:"error,omitempty"`
}

type openAIChoice struct {
	Message openAIMessage `json:"message"`
}

type openAIError struct {
	Message string `json:"message"`
}

func (c *OpenAICompatibleClient) Complete(ctx context.Context, prompt string) (string, error) {
	// Split prompt into system and user parts if it contains a delimiter
	systemPrompt := "You are playing a card game. Reply with JSON only."
	userPrompt := prompt

	// If prompt contains our delimiter, split it
	if idx := strings.Index(prompt, "\n\n---\n\n"); idx != -1 {
		systemPrompt = prompt[:idx]
		userPrompt = prompt[idx+6:]
	}

	messages := []openAIMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	}

	reqBody := openAIRequest{
		Model:       c.Model,
		Messages:    messages,
		Temperature: c.Temperature,
		MaxTokens:   c.MaxTokens,
	}

	// Add structured output format for gameplay decisions
	if c.UseStructuredOutput && strings.Contains(userPrompt, "play_hand") {
		reqBody.ResponseFormat = &openAIResponseFormat{
			Type: "json_schema",
			JSONSchema: &openAIJSONSchema{
				Name: "play_action",
				Schema: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"action": map[string]interface{}{
							"type": "string",
							"enum": []string{"play_hand", "end_turn", "discard_hand_card"},
						},
						"payload": map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"hand_indices": map[string]interface{}{
									"type":  "array",
									"items": map[string]interface{}{"type": "integer"},
								},
								"hand_index": map[string]interface{}{
									"type": "integer",
								},
							},
						},
					},
					"required":             []string{"action", "payload"},
					"additionalProperties": false,
				},
				Strict: true,
			},
		}
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+"/chat/completions", bytes.NewReader(jsonBody))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	var oaiResp openAIResponse
	if err := json.Unmarshal(body, &oaiResp); err != nil {
		return "", fmt.Errorf("unmarshal response: %w", err)
	}

	if oaiResp.Error != nil {
		return "", fmt.Errorf("api error: %s", oaiResp.Error.Message)
	}

	if len(oaiResp.Choices) == 0 {
		return "", fmt.Errorf("no choices in response")
	}

	return oaiResp.Choices[0].Message.Content, nil
}

// TinyTownHTTPClient talks to a TinyTown runner HTTP server.
type TinyTownHTTPClient struct {
	BaseURL    string
	Model      string
	WorkDir    string
	SkipPerms  bool
	HTTPClient *http.Client
}

func NewTinyTownHTTPClient(baseURL, model, workDir string, skipPerms bool) *TinyTownHTTPClient {
	if baseURL == "" {
		baseURL = "http://localhost:1234"
	}
	return &TinyTownHTTPClient{
		BaseURL:    baseURL,
		Model:      model,
		WorkDir:    workDir,
		SkipPerms:  skipPerms,
		HTTPClient: &http.Client{Timeout: 120 * time.Second},
	}
}

type tinyTownRequest struct {
	Prompt  string `json:"prompt"`
	Model   string `json:"model,omitempty"`
	WorkDir string `json:"workdir,omitempty"`
}

type tinyTownResponse struct {
	Output string `json:"output"`
	Error  string `json:"error,omitempty"`
}

func (c *TinyTownHTTPClient) Complete(ctx context.Context, prompt string) (string, error) {
	reqBody := tinyTownRequest{
		Prompt:  prompt,
		Model:   c.Model,
		WorkDir: c.WorkDir,
	}
	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL, bytes.NewReader(jsonBody))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	var ttr tinyTownResponse
	if err := json.Unmarshal(body, &ttr); err != nil {
		return "", fmt.Errorf("unmarshal response: %w", err)
	}

	if ttr.Error != "" {
		return "", fmt.Errorf("tinytown error: %s", ttr.Error)
	}
	return ttr.Output, nil
}

// DirectClaudeClient spawns `claude -p` subprocess directly.
// Uses ANTHROPIC_BASE_URL and ANTHROPIC_AUTH_TOKEN env vars for lmstudio.
type DirectClaudeClient struct {
	Model     string
	WorkDir   string
	SkipPerms bool
	Timeout   time.Duration
}

func NewDirectClaudeClient(model, workDir string, skipPerms bool) *DirectClaudeClient {
	return &DirectClaudeClient{
		Model:     model,
		WorkDir:   workDir,
		SkipPerms: skipPerms,
		Timeout:   120 * time.Second,
	}
}

func (c *DirectClaudeClient) Complete(ctx context.Context, prompt string) (string, error) {
	args := c.buildArgs()
	cmd := exec.CommandContext(ctx, "claude", args...)
	if c.WorkDir != "" {
		cmd.Dir = c.WorkDir
	}
	cmd.Env = c.buildEnv()
	cmd.Stdin = strings.NewReader(prompt)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return "", fmt.Errorf("claude failed: %w: %s", err, stderr.String())
	}
	return stdout.String(), nil
}

func (c *DirectClaudeClient) buildArgs() []string {
	args := []string{"-p", "--model", c.Model}
	if c.SkipPerms {
		args = append(args, "--dangerously-skip-permissions")
	}
	return args
}

func (c *DirectClaudeClient) buildEnv() []string {
	env := os.Environ()
	var filtered []string
	for _, e := range env {
		if !strings.HasPrefix(e, "CLAUDECODE") {
			filtered = append(filtered, e)
		}
	}
	return append(filtered,
		"ANTHROPIC_BASE_URL="+getEnvOr("ANTHROPIC_BASE_URL", "http://localhost:1234"),
		"ANTHROPIC_AUTH_TOKEN="+getEnvOr("ANTHROPIC_AUTH_TOKEN", "lmstudio"),
	)
}

func getEnvOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}