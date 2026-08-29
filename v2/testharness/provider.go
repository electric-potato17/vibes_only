// Package testharness provides a framework for running automated game tests
// with pluggable decision providers and evaluators.
package testharness

import (
	"context"
	"encoding/json"
	"io"
)

// Decision is one move the provider chose. We log every Decision so the trace
// can be replayed. The chosen action has the same shape as the API action
// payload (player + type + payload).
type Decision struct {
	Turn    int            `json:"turn"`
	Player  int            `json:"player"`
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload,omitempty"`
}

// StateView is a minimal view of the game state the provider needs to decide.
type StateView struct {
	GameID      string   `json:"game_id"`
	Turn        int      `json:"turn"`
	Phase       string   `json:"phase"`
	CurrentTurn int      `json:"current_turn"`
	DeckLeft    int      `json:"deck_remaining"`
	Winner      int      `json:"winner"`
	You         SideView `json:"you"`
	Opponent    SideView `json:"opponent"`
}

type SideView struct {
	Hand      []CardView `json:"hand"`
	Board     []CardView `json:"board"`
	Score     int        `json:"score"`
	PlaysUsed int        `json:"plays_used"`
	MaxPlays  int        `json:"max_plays"`
}

type CardView struct {
	Key      string `json:"key"`
	Duration int    `json:"duration"`
	TmpScore int    `json:"tmp_score"`
}

// DecisionProvider picks the next action given the current state.
// Implementations should be deterministic from (seed, state) where possible.
type DecisionProvider interface {
	Decide(ctx context.Context, view StateView) (Decision, error)
}

// ─── Campaign (between-game) decisions ────────────────────────────────────

// CampaignState is the between-game view the provider needs to decide.
// Includes deck currency, collection, current deck list, shop catalog,
// active merchant visit, and purchased contacts.
type CampaignState struct {
	DeckID        string            `json:"deck_id"`
	DeckName      string            `json:"deck_name"`
	Coins         int               `json:"coins"`
	Collection    map[string]int    `json:"collection"`
	DeckCards     map[string]int    `json:"deck_cards"` // current game deck
	Contacts      []string          `json:"contacts"`
	Elo           int               `json:"elo"`
	MatchesPlayed int               `json:"matches_played"`
	MerchantVisit *MerchantView     `json:"merchant_visit,omitempty"`
	ShopCatalog   []PackView        `json:"shop_catalog"`
}

type PackView struct {
	Type        string   `json:"type"`
	Name        string   `json:"name"`
	Cost        int      `json:"cost"`
	CardCount   int      `json:"card_count"`
	Pool        []string `json:"pool"`
	Description string   `json:"description"`
}

type MerchantView struct {
	Type     string                `json:"type"`
	Name     string                `json:"name"`
	Dialogue string                `json:"dialogue"`
	Services []MerchantServiceView `json:"services"`
}

type MerchantServiceView struct {
	Type        string   `json:"type"`
	Cost        int      `json:"cost"`
	Description string   `json:"description"`
	BlessPool   []string `json:"bless_pool,omitempty"`
	PackType    string   `json:"pack_type,omitempty"`
}

// CampaignDecision is a between-game action.
// Type can be:
//   - "open_pack"       payload: {"pack_type": "basic"}
//   - "sell_card"       payload: {"card_key": "farmer"}
//   - "save_deck"       payload: {"cards": {"farmer": 10, "knight": 5}}
//   - "merchant_service" payload: {"service_index": 0}
//   - "buy_contact"     payload: {"contact_id": "contact_fence"}
//   - "award_coins"     payload: {"amount": 10}  (for testing)
//   - "end_campaign"    payload: {}  (stop the campaign)
type CampaignDecision struct {
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload,omitempty"`
}

// CampaignProvider picks between-game actions (shop, merchant, deck building).
type CampaignProvider interface {
	DecideCampaign(ctx context.Context, state CampaignState) (CampaignDecision, error)
}

// LoggedDecision is a decision with its associated state, for JSONL logging.
type LoggedDecision struct {
	Event    string    `json:"event"`
	State    StateView `json:"state"`
	Decision Decision  `json:"decision"`
}

// LoggedCampaignDecision is a campaign decision with its associated state.
type LoggedCampaignDecision struct {
	Event    string          `json:"event"`
	State    CampaignState   `json:"state"`
	Decision CampaignDecision `json:"decision"`
}

// LogDecision writes one JSONL line summarizing the state and the decision.
func LogDecision(w io.Writer, view StateView, d Decision) error {
	entry := LoggedDecision{
		Event:    "decision",
		State:    view,
		Decision: d,
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}

// LogCampaignDecision writes one JSONL line for a campaign decision.
func LogCampaignDecision(w io.Writer, state CampaignState, d CampaignDecision) error {
	entry := LoggedCampaignDecision{
		Event:    "campaign_decision",
		State:    state,
		Decision: d,
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}

// GameResult captures the outcome of a game for evaluation.
type GameResult struct {
	GameID      string
	Winner      int          // -1 = draw, 0 or 1 = player index
	Turns       int
	FinalScores [2]int
	FinalState  StateView
	Decisions   []LoggedDecision // full trace
	Error       error          // non-nil if game failed
}

// CampaignResult captures the outcome of a campaign run.
type CampaignResult struct {
	DeckID            string
	GamesPlayed       int
	Wins              int
	Losses            int
	TotalCoinsEarned  int
	FinalCollection   map[string]int
	FinalDeck         map[string]int
	CampaignDecisions []LoggedCampaignDecision
	GameResults       []*GameResult
	Error             error
}