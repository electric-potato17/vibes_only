package store

import (
	"context"
	"fmt"
	"sync"

	"github.com/phil/cardgame/v2/game"
)

// MemoryStore is an in-memory Store implementation for tests and development.
// It requires no database — just instantiate and use.
type MemoryStore struct {
	mu      sync.Mutex
	players map[string]*Player
	decks   map[string]Deck
	games   map[string]*GameMeta
	actions map[string][]game.Action
}

// NewMemoryStore returns a ready-to-use MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		players: make(map[string]*Player),
		decks:   make(map[string]Deck),
		games:   make(map[string]*GameMeta),
		actions: make(map[string][]game.Action),
	}
}

// Close is a no-op for MemoryStore. Exists to satisfy the Store interface.
func (s *MemoryStore) Close() error { return nil }

// ── Players ──────────────────────────────────────────────────────────────────

func (s *MemoryStore) GetOrCreatePlayer(username, password string) (*Player, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	hash := hashPassword(password)

	for _, p := range s.players {
		if p.Username == username {
			if p.PasswordHash != hash {
				return nil, ErrWrongPassword
			}
			return p, nil
		}
	}

	p := &Player{
		ID:           "p-" + newID(8),
		Username:     username,
		PasswordHash: hash,
	}
	s.players[p.ID] = p
	return p, nil
}

func (s *MemoryStore) GetPlayer(playerID string) (*Player, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	p, ok := s.players[playerID]
	if !ok {
		return nil, fmt.Errorf("player %s not found", playerID)
	}
	return p, nil
}

// ── Decks ────────────────────────────────────────────────────────────────────

func (s *MemoryStore) GetDeck(playerID string) (Deck, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[playerID]
	if !ok {
		return Deck{}, nil
	}
	// Return a copy
	out := make(Deck, len(d))
	for k, v := range d {
		out[k] = v
	}
	return out, nil
}

func (s *MemoryStore) SaveDeck(playerID string, deck Deck) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cp := make(Deck, len(deck))
	for k, v := range deck {
		cp[k] = v
	}
	s.decks[playerID] = cp
	return nil
}

// ── Games ────────────────────────────────────────────────────────────────────

func (s *MemoryStore) CreateGame(ctx context.Context, playerIDs [2]string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	gid := newGameID()
	s.games[gid] = &GameMeta{
		ID:        gid,
		PlayerIDs: playerIDs,
		Status:    "active",
	}
	s.actions[gid] = []game.Action{}
	return gid, nil
}

func (s *MemoryStore) GetGame(ctx context.Context, gameID string) (*GameMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	g, ok := s.games[gameID]
	if !ok {
		return nil, fmt.Errorf("game %s not found", gameID)
	}
	return g, nil
}

func (s *MemoryStore) SetStatus(ctx context.Context, gameID, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	g, ok := s.games[gameID]
	if !ok {
		return fmt.Errorf("game %s not found", gameID)
	}
	g.Status = status
	return nil
}

// ── Action Log ───────────────────────────────────────────────────────────────

func (s *MemoryStore) AppendAction(ctx context.Context, gameID string, a game.Action) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	actions := s.actions[gameID]
	a.Seq = len(actions)
	s.actions[gameID] = append(actions, a)
	return nil
}

func (s *MemoryStore) GetActions(ctx context.Context, gameID string) ([]game.Action, error) {
	return s.GetActionsFrom(ctx, gameID, 0)
}

func (s *MemoryStore) GetActionsFrom(ctx context.Context, gameID string, since int) ([]game.Action, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	actions := s.actions[gameID]
	if since >= len(actions) {
		return []game.Action{}, nil
	}
	out := make([]game.Action, len(actions)-since)
	copy(out, actions[since:])
	return out, nil
}