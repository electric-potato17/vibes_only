// Package store defines the persistence layer for the card game.
// The Store interface is the contract — swap implementations
// (Postgres for production, memory for tests) without touching engine or API.
package store

import (
	"context"
	"errors"

	"github.com/phil/cardgame/v2/game"
)

// Store is the persistence interface for the card game.
// The EVENT LOG is the source of truth. Game state is derived by replaying it.
type Store interface {
	// ─── Lifecycle ────────────────────────────────────────────────────────
	Close() error

	// ─── Players ──────────────────────────────────────────────────────────
	GetOrCreatePlayer(ctx context.Context, username, password string) (*Player, error)

	// ─── Decks ────────────────────────────────────────────────────────────
	// Each deck is a roguelite run with its own currency, collection, and game history.

	// CreateDeck creates a new deck for a player.
	CreateDeck(ctx context.Context, playerID, name string) (*DeckMeta, error)

	// GetDeck returns a deck by ID.
	GetDeck(ctx context.Context, deckID string) (*DeckMeta, error)

	// GetDecksForPlayer returns all decks owned by a player.
	GetDecksForPlayer(ctx context.Context, playerID string) ([]*DeckMeta, error)

	// SaveDeckCards replaces the deck's card list (the cards that go into games).
	SaveDeckCards(ctx context.Context, deckID string, cards Deck) error

	// ─── Games ────────────────────────────────────────────────────────────
	// CreateGameWithDeck creates a new game with the given deck IDs and initial deck.
	// The deckKeys is the combined deck from both decks' card lists.
	// Returns the game ID.
	CreateGameWithDeck(ctx context.Context, deckIDs [2]string, deckKeys []string) (string, error)

	// GetGame returns the game metadata.
	GetGame(ctx context.Context, gameID string) (*GameMeta, error)

	// SetStatus updates the game status. If status is "finished", sets finished_at to now().
	SetStatus(ctx context.Context, gameID, status string) error

	// ─── Event Log ────────────────────────────────────────────────────────
	// AppendEvent appends an event to the game log. The seq is auto-assigned.
	AppendEvent(ctx context.Context, gameID string, e game.Event) error

	// GetEvents returns all events for a game, ordered by seq.
	GetEvents(ctx context.Context, gameID string) ([]game.Event, error)

	// GetEventsFrom returns events with seq >= since, ordered by seq.
	GetEventsFrom(ctx context.Context, gameID string, since int) ([]game.Event, error)

	// ApplyAction performs an atomic read-validate-append for a game action.
	// It replays the event log to get current state, validates the action,
	// and if valid, appends the resulting event(s).
	// Returns the new state and animation events produced by the new event(s).
	// This replaces the lock-validate-append pattern in API handlers.
	ApplyAction(
		ctx context.Context,
		gameID string,
		action game.UserAction,
	) (*game.GameState, []game.Event, error)

	// ─── Deck Currency ────────────────────────────────────────────────────
	// GetDeckCoins returns the deck's coin balance.
	GetDeckCoins(ctx context.Context, deckID string) (int, error)

	// AwardDeckCoins adds the given amount to the deck's coin balance.
	// Use negative amounts to deduct coins.
	AwardDeckCoins(ctx context.Context, deckID string, amount int) error

	// ─── Deck Collection (owned cards for this deck) ──────────────────────
	// GetDeckCollection returns the deck's card collection as card_key -> count.
	GetDeckCollection(ctx context.Context, deckID string) (map[string]int, error)

	// SaveDeckCollection replaces the deck's card collection.
	SaveDeckCollection(ctx context.Context, deckID string, cards map[string]int) error

	// ─── Deck Matchmaking ────────────────────────────────────────────────────────
	// GetDeckElo returns the deck's matchmaking ELO.
	GetDeckElo(ctx context.Context, deckID string) (int, error)

	// UpdateDeckElo updates the deck's matchmaking ELO.
	UpdateDeckElo(ctx context.Context, deckID string, delta int) error

	// ─── Shop ──────────────────────────────────────────────────────────────
	// GetPackCatalog returns available pack types and their costs.
	GetPackCatalog(ctx context.Context) ([]PackInfo, error)

	// OpenPack opens a booster pack for the deck.
	// Deducts the pack cost from deck's coins and adds the cards to its collection.
	// Returns the list of card keys obtained.
	OpenPack(ctx context.Context, deckID, packType string) ([]string, error)

	// SellCard sells one copy of a card from the deck's collection.
	// Returns the coins earned.
	SellCard(ctx context.Context, deckID, cardKey string) (int, error)
}

// ─── Data Types ────────────────────────────────────────────────────────────
type Player struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash,omitempty"`
}

// DeckMeta represents a roguelite run — owns currency, collection, and game history.
type DeckMeta struct {
	ID              string         `json:"id"`
	PlayerID        string         `json:"player_id"`
	Name            string         `json:"name"`
	Cards           Deck           `json:"cards"`              // the deck list for games
	Coins           int            `json:"coins"`              // this deck's currency
	Collection      map[string]int `json:"collection"`         // owned cards for this deck
	MatchmakingElo  int            `json:"matchmaking_elo"`    // for matchmaking
	MatchesPlayed   int            `json:"matches_played"`     // number of games played with this deck
	CreatedAt       string         `json:"created_at"`
	UpdatedAt       string         `json:"updated_at"`
}

// Deck is a map of card_key -> count (the cards that go into a game).
type Deck map[string]int

type GameMeta struct {
	ID        string   `json:"id"`
	DeckIDs   [2]string `json:"deck_ids"`
	PlayerIDs [2]string `json:"player_ids"`  // derived for convenience
	DeckKeys  []string `json:"deck_keys,omitempty"` // initial deck for replay
	Status    string   `json:"status"`
}

// PackInfo describes a booster pack available in the shop.
type PackInfo struct {
	Type        string   `json:"type"`         // e.g., "basic", "premium"
	Name        string   `json:"name"`         // display name
	Cost        int      `json:"cost"`         // coin cost
	CardCount   int      `json:"card_count"`   // number of cards in pack
	Pool        []string `json:"pool"`         // possible card keys
	Description string   `json:"description"`  // flavor text
}

// ErrWrongPassword is returned when password verification fails.
var ErrWrongPassword = errors.New("wrong password")

// packCatalog defines the available booster packs (shared across implementations).
var packCatalog = []PackInfo{
	{
		Type:        "basic",
		Name:        "Basic Pack",
		Cost:        50,
		CardCount:   5,
		Pool:        []string{"farmer", "knight"},
		Description: "5 common cards",
	},
	{
		Type:        "premium",
		Name:        "Premium Pack",
		Cost:        150,
		CardCount:   5,
		Pool:        []string{"farmer", "knight", "red_ally", "salvager"},
		Description: "5 cards with chance of uncommon",
	},
	{
		Type:        "modifier",
		Name:        "Modifier Booster",
		Cost:        100,
		CardCount:   3,
		Pool:        []string{"mod_plus1", "mod_delete", "mod_copy", "mod_reroll"},
		Description: "3 modifier cards to enhance your deck",
	},
}

// cardSellValue returns the base sell value for a card key.
func cardSellValue(key string) int {
	switch key {
	case "farmer":
		return 1 // 25% of 5
	case "knight":
		return 2 // 25% of 8
	case "red_ally":
		return 3
	case "salvager":
		return 3
	case "mod_plus1":
		return 5
	case "mod_delete":
		return 5
	case "mod_copy":
		return 8
	case "mod_reroll":
		return 8
	default:
		return 1
	}
}

// userActionToEvent converts a validated user action into the engine event.
func userActionToEvent(action game.UserAction) *game.Event {
	switch action.Type {
	case game.UserActionPlayCard:
		p := map[string]any{"hand_index": action.Payload["hand_index"]}
		// Include hand_order if provided for sequencing triggers
		if order, ok := action.Payload["hand_order"]; ok {
			p["hand_order"] = order
		}
		return &game.Event{
			Type:    game.EventBeforeCardPlayed,
			Player:  action.Player,
			Detail:  "play_card",
			Payload: p,
		}
	case game.UserActionEndTurn:
		return &game.Event{
			Type:   game.EventTurnEnd,
			Player: action.Player,
			Detail: "end_turn",
		}
	case game.UserActionDiscardHandCard:
		return &game.Event{
			Type:    game.EventBeforeDiscard,
			Player:  action.Player,
			Detail:  "discard",
			Payload: map[string]any{"hand_index": action.Payload["hand_index"]},
		}
	case game.UserActionApplyModifier:
		return &game.Event{
			Type:    game.EventModifierApplied,
			Player:  action.Player,
			Detail:  "apply_modifier",
			Payload: map[string]any{"modifier_key": action.Payload["modifier_key"], "target_card_key": action.Payload["target_card_key"]},
		}
	case game.UserActionModifyDeck:
		return &game.Event{
			Type:    "deck_modified",
			Player:  action.Player,
			Detail:  "modify_deck",
			Payload: map[string]any{"operation": action.Payload["operation"], "card_key": action.Payload["card_key"], "new_card_key": action.Payload["new_card_key"]},
		}
	}
	return nil
}