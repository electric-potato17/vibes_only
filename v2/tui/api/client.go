// Package api is the TUI's HTTP transport to the v2 server: the wire types
// plus a thin client. Boring on purpose — no retries, no backoff, no UI
// concepts. JSON shapes mirror api/server.go; the server is untouched by
// this package.
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const defaultBase = "http://localhost:8080"

// Client talks to the v2 API.
type Client struct {
	base string
	hc   *http.Client
}

func NewClient(base string) *Client {
	if base == "" {
		base = defaultBase
	}
	return &Client{base: base, hc: &http.Client{Timeout: 5 * time.Second}}
}

// ── Wire types ───────────────────────────────────────────────────────────────

type GameState struct {
	Phase         string  `json:"phase"`
	Turn          int     `json:"turn"`
	CurrentTurn   int     `json:"current_turn"` // whose turn (0 or 1); authoritative
	Player        [2]Side `json:"player"`
	DeckRemaining int     `json:"deck_remaining"`
	DeckTotal     int     `json:"deck_total"`
	Winner        int     `json:"winner"`
}

type Side struct {
	Hand  []Card `json:"hand"`
	Board []Card `json:"board"`
	Score int    `json:"score"`
}

type Card struct {
	ID           string `json:"id"`
	Key          string `json:"key"`
	Duration     int    `json:"duration"`
	TmpScore     int    `json:"tmp_score"`
	Color        string `json:"color"`
	DisplayOrder int    `json:"-"` // local only; not sent to server
}

type Event struct {
	Type   string `json:"type"`
	CardID string `json:"card_id"`
	Player int    `json:"player"`
	Detail string `json:"detail"`
}

// Action is one intent sent to the server. Callers set Type + Payload;
// stamping Player is the root's job (CONTRACT Part 1).
type Action struct {
	Player  int            `json:"player"`
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload"`
}

type ReplayResp struct {
	State  *GameState `json:"state"`
	Events []Event    `json:"events"`
	Seq    int64      `json:"seq"`
}

// ── Requests ─────────────────────────────────────────────────────────────────

func (c *Client) post(path string, body, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	resp, err := c.hc.Post(c.base+path, "application/json", &buf)
	if err != nil {
		return fmt.Errorf("post %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		json.NewDecoder(resp.Body).Decode(&e)
		return fmt.Errorf("api %s: %s", path, e.Error)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// Quickstart hits POST /api/quickstart, which creates a fresh roguelite run
// (new deck + bot mirror deck) and starts a game. enemy is the opponent kind
// ("ai"|"static"); deck is a deck selector (""|"random" for a random
// starter, or a specific preset id). Returns the new game ID and deck IDs.
func (c *Client) Quickstart(enemy, deck string) (string, [2]string, error) {
	var out struct {
		GameID  string   `json:"game_id"`
		DeckIDs []string `json:"deck_ids"`
	}
	if err := c.post("/api/quickstart", map[string]string{"enemy": enemy, "deck": deck}, &out); err != nil {
		return "", [2]string{}, err
	}
	var deckIDs [2]string
	if len(out.DeckIDs) >= 2 {
		deckIDs[0] = out.DeckIDs[0]
		deckIDs[1] = out.DeckIDs[1]
	}
	return out.GameID, deckIDs, nil
}

// ResumeDeck continues a started run: starts a new game with the run's deck
// against a fresh bot deck. Returns the new game ID and deck IDs.
func (c *Client) ResumeDeck(deckID string) (string, [2]string, error) {
	var out struct {
		GameID  string   `json:"game_id"`
		DeckIDs []string `json:"deck_ids"`
	}
	if err := c.post("/api/quickstart/resume", map[string]string{"deck_id": deckID}, &out); err != nil {
		return "", [2]string{}, err
	}
	var deckIDs [2]string
	if len(out.DeckIDs) >= 2 {
		deckIDs[0] = out.DeckIDs[0]
		deckIDs[1] = out.DeckIDs[1]
	}
	return out.GameID, deckIDs, nil
}

// RunDeck is a started roguelite run (deck) shown on the main menu.
type RunDeck struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Enemy         string `json:"enemy"` // ai | static
	Coins         int    `json:"coins"`
	MatchesPlayed int    `json:"matches_played"`
	Cards         int    `json:"cards"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

// get performs a GET request.
func (c *Client) get(path string, out any) error {
	resp, err := c.hc.Get(c.base + path)
	if err != nil {
		return fmt.Errorf("get %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		json.NewDecoder(resp.Body).Decode(&e)
		return fmt.Errorf("api %s: %s", path, e.Error)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// LocalDecks fetches the runs the local player has started, newest first.
func (c *Client) LocalDecks() ([]RunDeck, error) {
	var out struct {
		Decks []RunDeck `json:"decks"`
	}
	if err := c.get("/api/local/decks", &out); err != nil {
		return nil, err
	}
	return out.Decks, nil
}

// PresetDeck is a starter deck configuration from the server (deck picker
// metadata; the menu randomizes server-side for now).
type PresetDeck struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Cards       map[string]int `json:"cards"`
}

// Presets fetches the list of available starter deck presets.
func (c *Client) Presets() ([]PresetDeck, error) {
	var out struct {
		Presets []PresetDeck `json:"presets"`
	}
	if err := c.get("/api/presets", &out); err != nil {
		return nil, err
	}
	return out.Presets, nil
}

// State polls GET /api/games/{id}/state for the current world + event log.
func (c *Client) State(gameID string) (*ReplayResp, error) {
	var out ReplayResp
	if err := c.get("/api/games/"+gameID+"/state", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Do POSTs an action; the server validates it and returns the resulting
// world + events, or an error carrying the server's message.
func (c *Client) Do(gameID string, a Action) (*ReplayResp, error) {
	var out ReplayResp
	err := c.post("/api/games/"+gameID+"/action", a, &out)
	return &out, err
}

// ─── Merchant Types ────────────────────────────────────────────────────────────

type MerchantType string

const (
	MerchantPeddler   MerchantType = "peddler"
	MerchantScavenger MerchantType = "scavenger"
	MerchantBlesser   MerchantType = "blesser"
	MerchantFence     MerchantType = "fence"
	MerchantCurio     MerchantType = "curio"
	MerchantGambler   MerchantType = "gambler"
)

type MerchantServiceType string

const (
	ServiceBuyCard      MerchantServiceType = "buy_card"
	ServiceSellFromDeck MerchantServiceType = "sell_from_deck"
	ServiceBlessCard    MerchantServiceType = "bless_card"
	ServiceBuyRare      MerchantServiceType = "buy_rare"
	ServiceBuyModifier  MerchantServiceType = "buy_modifier"
	ServiceBuyMystery   MerchantServiceType = "buy_mystery"
	ServiceBuyPack      MerchantServiceType = "buy_pack"
)

type MerchantVisit struct {
	DeckID   string            `json:"deck_id"`
	Type     MerchantType      `json:"type"`
	Name     string            `json:"name"`
	Dialogue string            `json:"dialogue"`
	Services []MerchantService `json:"services"`
	Seed     uint64            `json:"seed"`
}

type MerchantService struct {
	Type        MerchantServiceType `json:"type"`
	Cost        int                 `json:"cost"`
	Description string              `json:"description"`
	BlessPool   []string            `json:"bless_pool,omitempty"`
	PackType    string              `json:"pack_type,omitempty"`
}

type ServiceResult struct {
	Success      bool     `json:"success"`
	Message      string   `json:"message"`
	CoinsChange  int      `json:"coins_change"`
	CardsGained  []string `json:"cards_gained,omitempty"`
	CardSold     string   `json:"card_sold,omitempty"`
	CardBlessed  string   `json:"card_blessed,omitempty"`
	ModifierUsed string   `json:"modifier_used,omitempty"`
}

type MerchantContact struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Cost        int      `json:"cost"`
	Description string   `json:"description"`
	Requires    []string `json:"requires,omitempty"`
	Effect      string   `json:"effect"`
}

// ─── Merchant Requests ────────────────────────────────────────────────────────

// GetMerchant fetches the current merchant visit for a deck.
func (c *Client) GetMerchant(deckID string) (*MerchantVisit, error) {
	var out MerchantVisit
	if err := c.get("/api/decks/"+deckID+"/merchant", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ExecuteService buys a service from the current merchant.
func (c *Client) ExecuteService(deckID string, serviceIndex int) (*MerchantVisit, *ServiceResult, error) {
	var out struct {
		Visit  *MerchantVisit `json:"visit"`
		Result *ServiceResult `json:"result"`
	}
	if err := c.post("/api/decks/"+deckID+"/merchant/service", map[string]int{"service_index": serviceIndex}, &out); err != nil {
		return nil, nil, err
	}
	return out.Visit, out.Result, nil
}

// GetContacts returns the deck's purchased contacts.
func (c *Client) GetContacts(deckID string) ([]string, error) {
	var out struct {
		Contacts []string `json:"contacts"`
	}
	if err := c.get("/api/decks/"+deckID+"/contacts", &out); err != nil {
		return nil, err
	}
	return out.Contacts, nil
}

// BuyContact purchases a contact for the deck.
func (c *Client) BuyContact(deckID, contactID string) ([]string, error) {
	var out struct {
		Contacts []string `json:"contacts"`
	}
	if err := c.post("/api/decks/"+deckID+"/contacts", map[string]string{"contact_id": contactID}, &out); err != nil {
		return nil, err
	}
	return out.Contacts, nil
}

// GetCoins returns the deck's coin balance.
func (c *Client) GetCoins(deckID string) (int, error) {
	var out struct {
		Coins int `json:"coins"`
	}
	if err := c.get("/api/decks/"+deckID+"/currency", &out); err != nil {
		return 0, err
	}
	return out.Coins, nil
}

// GetCollection returns the deck's card collection.
func (c *Client) GetCollection(deckID string) (map[string]int, error) {
	var out struct {
		Cards map[string]int `json:"cards"`
	}
	if err := c.get("/api/decks/"+deckID+"/collection", &out); err != nil {
		return nil, err
	}
	return out.Cards, nil
}
