// Package testharness provides shop/merchant test runners.
package testharness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"time"
)

// ShopClient talks to shop/merchant API endpoints.
type ShopClient struct {
	base string
	hc   *http.Client
}

func NewShopClient(base string) *ShopClient {
	if base == "" {
		base = defaultBase
	}
	return &ShopClient{base: base, hc: &http.Client{Timeout: 10 * time.Second}}
}

// ShopState is the view of shop/merchant state for a deck.
type ShopState struct {
	DeckID        string            `json:"deck_id"`
	Coins         int               `json:"coins"`
	Collection    map[string]int    `json:"collection"`
	DeckCards     map[string]int    `json:"deck_cards"`
	Contacts      []string          `json:"contacts"`
	Elo           int               `json:"elo"`
	MatchesPlayed int               `json:"matches_played"`
	MerchantVisit *MerchantView     `json:"merchant_visit,omitempty"`
	ShopCatalog   []PackView        `json:"shop_catalog"`
}

// ShopDecision is a shop/merchant action.
// Types: open_pack, sell_card, save_deck, merchant_service, buy_contact, award_coins (test)
type ShopDecision struct {
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload,omitempty"`
}

// LoggedShopDecision for JSONL logging.
type LoggedShopDecision struct {
	Event    string       `json:"event"`
	State    ShopState    `json:"state"`
	Decision ShopDecision `json:"decision"`
}

func LogShopDecision(w io.Writer, state ShopState, d ShopDecision) error {
	entry := LoggedShopDecision{Event: "shop_decision", State: state, Decision: d}
	b, _ := json.Marshal(entry)
	_, _ = w.Write(append(b, '\n'))
	return nil
}

// GetState fetches current shop/merchant state for a deck.
func (c *ShopClient) GetState(ctx context.Context, deckID string) (ShopState, error) {
	type result struct {
		name string
		data any
		err  error
	}
	ch := make(chan result, 4)

	// Deck meta
	go func() {
		req, _ := http.NewRequestWithContext(ctx, "GET", c.base+"/api/decks/"+deckID, nil)
		resp, err := c.hc.Do(req)
		if err != nil { ch <- result{"deck", nil, err}; return }
		defer resp.Body.Close()
		var d struct {
			ID              string
			Coins           int
			Collection      map[string]int
			Cards           map[string]int
			Contacts        []string
			MatchmakingElo  int
			MatchesPlayed   int
		}
		json.NewDecoder(resp.Body).Decode(&d)
		ch <- result{"deck", d, nil}
	}()

	// Catalog
	go func() {
		req, _ := http.NewRequestWithContext(ctx, "GET", c.base+"/api/decks/"+deckID+"/shop/catalog", nil)
		resp, err := c.hc.Do(req)
		if err != nil { ch <- result{"catalog", nil, err}; return }
		defer resp.Body.Close()
		var cat struct{ Packs []PackView }
		json.NewDecoder(resp.Body).Decode(&cat)
		ch <- result{"catalog", cat.Packs, nil}
	}()

	// Merchant
	go func() {
		req, _ := http.NewRequestWithContext(ctx, "GET", c.base+"/api/decks/"+deckID+"/merchant", nil)
		resp, err := c.hc.Do(req)
		if err != nil { ch <- result{"merchant", nil, err}; return }
		defer resp.Body.Close()
		if resp.StatusCode == 404 { ch <- result{"merchant", (*MerchantView)(nil), nil}; return }
		var m MerchantView
		json.NewDecoder(resp.Body).Decode(&m)
		ch <- result{"merchant", &m, nil}
	}()

	// Contacts
	go func() {
		req, _ := http.NewRequestWithContext(ctx, "GET", c.base+"/api/decks/"+deckID+"/contacts", nil)
		resp, err := c.hc.Do(req)
		if err != nil { ch <- result{"contacts", nil, err}; return }
		defer resp.Body.Close()
		var cs struct{ Contacts []string }
		json.NewDecoder(resp.Body).Decode(&cs)
		ch <- result{"contacts", cs.Contacts, nil}
	}()

	var deck struct {
		ID              string
		Coins           int
		Collection      map[string]int
		Cards           map[string]int
		Contacts        []string
		MatchmakingElo  int
		MatchesPlayed   int
	}
	var packs []PackView
	var merchant *MerchantView
	var contacts []string

	for i := 0; i < 4; i++ {
		r := <-ch
		if r.err != nil { return ShopState{}, r.err }
		switch r.name {
		case "deck": deck = r.data.(struct{ID string; Coins int; Collection map[string]int; Cards map[string]int; Contacts []string; MatchmakingElo int; MatchesPlayed int})
		case "catalog": packs = r.data.([]PackView)
		case "merchant": if r.data != nil { merchant = r.data.(*MerchantView) }
		case "contacts": contacts = r.data.([]string)
		}
	}

	return ShopState{
		DeckID: deck.ID, Coins: deck.Coins, Collection: deck.Collection,
		DeckCards: deck.Cards, Contacts: contacts, Elo: deck.MatchmakingElo,
		MatchesPlayed: deck.MatchesPlayed, MerchantVisit: merchant, ShopCatalog: packs,
	}, nil
}

// PostAction executes a shop decision.
func (c *ShopClient) PostAction(ctx context.Context, deckID string, d ShopDecision) (ShopState, error) {
	var path string
	body := d.Payload

	switch d.Type {
	case "open_pack": path = "/api/decks/" + deckID + "/shop/open-pack"
	case "sell_card": path = "/api/decks/" + deckID + "/shop/sell"
	case "save_deck": path = "/api/decks/" + deckID + "/deck"
	case "merchant_service": path = "/api/decks/" + deckID + "/merchant/service"
	case "buy_contact": path = "/api/decks/" + deckID + "/contacts"
	case "award_coins": path = "/api/decks/" + deckID + "/currency"
	default: return ShopState{}, fmt.Errorf("unknown action: %s", d.Type)
	}

	buf, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, "POST", c.base+path, bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil { return ShopState{}, err }
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e struct{ Error string `json:"error"` }
		json.NewDecoder(resp.Body).Decode(&e)
		return ShopState{}, fmt.Errorf("status %d: %s", resp.StatusCode, e.Error)
	}
	return c.GetState(ctx, deckID)
}

// ShopProvider picks shop actions.
type ShopProvider interface {
	DecideShop(ctx context.Context, state ShopState) (ShopDecision, error)
}

// ─── Random Shop Provider (like StubProvider) ────────────────────────────────

// RandomShopConfig configures the random shop provider.
type RandomShopConfig struct {
	Seed           int64
	PackChance     float64 // chance to open pack (0-1)
	SellChance     float64 // chance to sell card
	SaveDeckChance float64
	MerchantChance float64
	ContactChance  float64
}

func (c *RandomShopConfig) defaults() *RandomShopConfig {
	if c.PackChance == 0 { c.PackChance = 0.4 }
	if c.SellChance == 0 { c.SellChance = 0.2 }
	if c.SaveDeckChance == 0 { c.SaveDeckChance = 0.15 }
	if c.MerchantChance == 0 { c.MerchantChance = 0.15 }
	if c.ContactChance == 0 { c.ContactChance = 0.1 }
	return c
}

// RandomShopProvider picks random valid shop actions.
type RandomShopProvider struct {
	rng   *rand.Rand
	cfg   RandomShopConfig
}

func NewRandomShopProvider(cfg RandomShopConfig) *RandomShopProvider {
	cfg.defaults()
	src := rand.NewSource(cfg.Seed)
	if src == nil { src = rand.NewSource(time.Now().UnixNano()) }
	return &RandomShopProvider{rng: rand.New(src), cfg: cfg}
}

func (p *RandomShopProvider) DecideShop(ctx context.Context, state ShopState) (ShopDecision, error) {
	type option struct{ action ShopDecision; weight float64 }
	var options []option

	// Open pack if can afford any
	for _, pack := range state.ShopCatalog {
		if state.Coins >= pack.Cost {
			options = append(options, option{
				action: ShopDecision{Type: "open_pack", Payload: map[string]any{"pack_type": pack.Type}},
				weight: p.cfg.PackChance,
			})
		}
	}

	// Sell card if have duplicates
	for card, count := range state.Collection {
		if count > 1 {
			options = append(options, option{
				action: ShopDecision{Type: "sell_card", Payload: map[string]any{"card_key": card}},
				weight: p.cfg.SellChance,
			})
		}
	}

	// Save deck (always available)
	options = append(options, option{
		action: ShopDecision{Type: "save_deck", Payload: map[string]any{"cards": state.DeckCards}},
		weight: p.cfg.SaveDeckChance,
	})

	// Merchant service
	if state.MerchantVisit != nil && len(state.MerchantVisit.Services) > 0 {
		for i := range state.MerchantVisit.Services {
			svc := state.MerchantVisit.Services[i]
			if state.Coins >= svc.Cost {
				options = append(options, option{
					action: ShopDecision{Type: "merchant_service", Payload: map[string]any{"service_index": i}},
					weight: p.cfg.MerchantChance,
				})
			}
		}
	}

	// Buy contact
	for _, contactID := range []string{"contact_fence", "contact_blesser", "contact_scavenger", "discount_all", "extra_service", "blessing_control"} {
		has := false
		for _, c := range state.Contacts { if c == contactID { has = true; break } }
		if !has {
			options = append(options, option{
				action: ShopDecision{Type: "buy_contact", Payload: map[string]any{"contact_id": contactID}},
				weight: p.cfg.ContactChance,
			})
		}
	}

	if len(options) == 0 {
		return ShopDecision{Type: "none", Payload: map[string]any{}}, nil
	}

	// Weighted random
	var total float64
	for _, o := range options { total += o.weight }
	r := p.rng.Float64() * total
	var cum float64
	for _, o := range options {
		cum += o.weight
		if r <= cum { return o.action, nil }
	}
	return options[len(options)-1].action, nil
}

// ─── LLM Shop Provider ──────────────────────────────────────────────────────

const shopSystemPrompt = `You are managing a card game deck between matches. You have coins, a card collection, a current deck, and can visit a shop or merchant.

Available actions:
- open_pack: {"pack_type": "basic"|"premium"|"modifier"} — buy a booster pack
- sell_card: {"card_key": "farmer"} — sell one copy from collection for 25% value
- save_deck: {"cards": {"farmer": 10, "knight": 5}} — update your game deck from collection
- merchant_service: {"service_index": 0} — use a service from the current merchant
- buy_contact: {"contact_id": "contact_fence"} — buy a permanent contact
- award_coins: {"amount": 10} — TEST ONLY: add coins

State includes:
- coins: your currency
- collection: {card_key: count} — all cards you own
- deck_cards: {card_key: count} — cards that go into games (must be subset of collection)
- merchant_visit: {type, name, services[{type, cost, description, bless_pool, pack_type}]}
- contacts: list of purchased contact IDs
- shop_catalog: list of {type, name, cost, card_count, pool, description}

Goal: build a strong deck that wins games. Spend coins wisely.
Respond with ONLY a single JSON object:
{"type": "open_pack", "payload": {"pack_type": "basic"}}`

// LLMShopProvider uses an LLM to make shop decisions.
type LLMShopProvider struct {
	client          *http.Client
	baseURL         string
	model           string
	apiKey          string
	maxTokens       int
	systemPrompt    string
	disableThinking bool
}

// LLMShopProviderConfig configures the LLM shop provider.
type LLMShopProviderConfig struct {
	BaseURL         string
	Model           string
	APIKey          string
	MaxTokens       int
	Timeout         time.Duration
	SystemPrompt    string
	DisableThinking bool
}

func NewLLMShopProvider(cfg LLMShopProviderConfig) (*LLMShopProvider, error) {
	if cfg.BaseURL == "" { cfg.BaseURL = "http://localhost:8321/v1" }
	if cfg.Model == "" { cfg.Model = "qwen3.8" }
	if cfg.MaxTokens == 0 { cfg.MaxTokens = 512 }
	if cfg.Timeout == 0 { cfg.Timeout = 45 * time.Second }
	if cfg.APIKey == "" { cfg.APIKey = "" }
	if cfg.SystemPrompt == "" { cfg.SystemPrompt = shopSystemPrompt }
	return &LLMShopProvider{
		client: &http.Client{Timeout: cfg.Timeout},
		baseURL: cfg.BaseURL, model: cfg.Model, apiKey: cfg.APIKey,
		maxTokens: cfg.MaxTokens, systemPrompt: cfg.SystemPrompt,
		disableThinking: cfg.DisableThinking,
	}, nil
}

func (p *LLMShopProvider) DecideShop(ctx context.Context, state ShopState) (ShopDecision, error) {
	stateJSON, _ := json.MarshalIndent(state, "", "  ")
	req := openAIRequest{
		Model:     p.model,
		MaxTokens: p.maxTokens,
		Messages: []openAIMessage{
			{Role: "system", Content: p.systemPrompt},
			{Role: "user", Content: fmt.Sprintf("Current shop state:\n%s\n\nOutput ONLY the JSON action.", string(stateJSON))},
		},
	}
	if p.disableThinking {
		req.ChatTemplateKwargs = map[string]bool{"enable_thinking": false}
	}

	body, _ := json.Marshal(req)
	httpReq, _ := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/chat/completions", bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" { httpReq.Header.Set("Authorization", "Bearer "+p.apiKey) }

	resp, err := p.client.Do(httpReq)
	if err != nil { return ShopDecision{}, err }
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e struct{ Error struct{ Message string } }
		json.NewDecoder(resp.Body).Decode(&e)
		return ShopDecision{}, fmt.Errorf("api %d: %s", resp.StatusCode, e.Error.Message)
	}

	var apiResp openAIResponse
	json.NewDecoder(resp.Body).Decode(&apiResp)
	if apiResp.Error != nil { return ShopDecision{}, fmt.Errorf("api: %s", apiResp.Error.Message) }
	if len(apiResp.Choices) == 0 { return ShopDecision{}, fmt.Errorf("no choices") }

	content := extractJSON(apiResp.Choices[0].Message.Content)
	var d ShopDecision
	if err := json.Unmarshal([]byte(content), &d); err != nil {
		return ShopDecision{}, fmt.Errorf("parse: %w (got: %s)", err, content)
	}
	return d, nil
}

// ─── Shop Runner ────────────────────────────────────────────────────────────

// ShopRunner runs a sequence of shop actions for a deck.
type ShopRunner struct {
	Client   *ShopClient
	MaxSteps int
}

func NewShopRunner(baseURL string) *ShopRunner {
	return &ShopRunner{Client: NewShopClient(baseURL), MaxSteps: 50}
}

// Run executes shop decisions for a deck.
func (r *ShopRunner) Run(ctx context.Context, deckID string, provider ShopProvider, log io.Writer) ([]LoggedShopDecision, error) {
	var decisions []LoggedShopDecision
	state, err := r.Client.GetState(ctx, deckID)
	if err != nil { return nil, err }

	for step := 0; step < r.MaxSteps; step++ {
		d, err := provider.DecideShop(ctx, state)
		if err != nil { return decisions, err }

		decisions = append(decisions, LoggedShopDecision{
			Event: "shop_decision", State: state, Decision: d,
		})
		if log != nil { LogShopDecision(log, state, d) }

		if d.Type == "none" || d.Type == "end" { break }

		state, err = r.Client.PostAction(ctx, deckID, d)
		if err != nil { return decisions, err }
	}
	return decisions, nil
}