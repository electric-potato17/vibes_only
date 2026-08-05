// Package store defines the persistence layer for the card game.
// The Store interface is the contract — swap implementations
// (Postgres for production, memory for tests) without touching engine or API.
package store

import (
	"context"

	"github.com/phil/cardgame/v2/game"
)

// Store is the persistence interface for the card game.
// The action log is the source of truth. Game state is derived by replaying it.
type Store interface {
	// ── Lifecycle ────────────────────────────────────────────────────────

	Close() error

	// ── Players ──────────────────────────────────────────────────────────

	GetOrCreatePlayer(username, password string) (*Player, error)
	GetPlayer(playerID string) (*Player, error)

	// ── Decks ────────────────────────────────────────────────────────────

	GetDeck(playerID string) (Deck, error)
	SaveDeck(playerID string, deck Deck) error

	// ── Games ────────────────────────────────────────────────────────────

	// CreateGame creates a new game with the given player IDs.
	// Returns the game ID.
	CreateGame(ctx context.Context, playerIDs [2]string) (string, error)

	// GetGame returns the game metadata.
	GetGame(ctx context.Context, gameID string) (*GameMeta, error)

	// SetStatus updates the game status. If status is "finished",
	// sets finished_at to now().
	SetStatus(ctx context.Context, gameID, status string) error

	// ── Action Log ───────────────────────────────────────────────────────

	// AppendAction appends an action to the game log.
	// The seq is auto-assigned.
	AppendAction(ctx context.Context, gameID string, a game.Action) error

	// GetActions returns all actions for a game, ordered by seq.
	GetActions(ctx context.Context, gameID string) ([]game.Action, error)

	// GetActionsFrom returns actions with seq >= since, ordered by seq.
	GetActionsFrom(ctx context.Context, gameID string, since int) ([]game.Action, error)
}

// ── Data Types ────────────────────────────────────────────────────────────────

type Player struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash,omitempty"`
}

// Deck is a map of card_key → count.
type Deck map[string]int

type GameMeta struct {
	ID        string `json:"id"`
	PlayerIDs [2]string `json:"player_ids"`
	Status    string `json:"status"`
}