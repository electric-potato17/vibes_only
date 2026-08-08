package store

import (
	"context"
	"fmt"
	"strconv"
	"sync"

	"github.com/phil/cardgame/v2/game"
)

// MemoryStore is an in-memory Store implementation for tests and development.
// It requires no database — just instantiate and use.
//
// Concurrency: the package-level mutex mu protects all maps. For the
// read-validate-append pattern on game events (used by the API server), we
// also hold a per-game lock between GetEvents and AppendEvent when callers
// invoke them as a unit. The per-game lock is stored in a sync.Map so the
// lookup never touches the package mutex — avoiding the lock-in-lock
// deadlock that a plain map would cause.
type MemoryStore struct {
	mu        sync.Mutex
	players   map[string]*Player
	decks     map[string]Deck
	games     map[string]*GameMeta
	events    map[string][]game.Event
	cards     map[string]map[string]int // player_id → card_key → count
	coins     map[string]int            // player_id → coin balance
	gameLocks sync.Map                  // gameID → *sync.Mutex
	packRNG   *packRNG                  // deterministic RNG for pack opening
}

// NewMemoryStore returns a ready-to-use MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		players: make(map[string]*Player),
		decks:   make(map[string]Deck),
		games:   make(map[string]*GameMeta),
		events:  make(map[string][]game.Event),
		cards:   make(map[string]map[string]int),
		coins:   make(map[string]int),
		packRNG: newPackRNG(12345), // deterministic seed for pack opening
	}
}

// Close is a no-op for MemoryStore. Exists to satisfy the Store interface.
func (s *MemoryStore) Close() error { return nil }

// lockForGame returns the per-game mutex, creating it lazily. Safe to call
// without holding s.mu. The returned pointer is stable across calls.
func (s *MemoryStore) lockForGame(gameID string) *sync.Mutex {
	if v, ok := s.gameLocks.Load(gameID); ok {
		return v.(*sync.Mutex)
	}
	// LoadOrStore ensures the same lock is returned for the same gameID,
	// even under concurrent first-time access.
	v, _ := s.gameLocks.LoadOrStore(gameID, &sync.Mutex{})
	return v.(*sync.Mutex)
}

// ─── Players ──────────────────────────────────────────────────────────────────

func (s *MemoryStore) GetOrCreatePlayer(ctx context.Context, username, password string) (*Player, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, p := range s.players {
		if p.Username == username {
			if !checkPassword(p.PasswordHash, password) {
				return nil, ErrWrongPassword
			}
			return p, nil
		}
	}

	hash := hashPassword(password)
	p := &Player{
		ID:           "p-" + newID(8),
		Username:     username,
		PasswordHash: hash,
	}
	s.players[p.ID] = p
	return p, nil
}

// ─── Decks ────────────────────────────────────────────────────────────────────

func (s *MemoryStore) GetDeck(ctx context.Context, playerID string) (Deck, error) {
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

// SetDeck sets a player's deck for testing purposes.
func (s *MemoryStore) SetDeck(ctx context.Context, playerID string, deck Deck) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.decks[playerID] = deck
	return nil
}

// ─── Games ────────────────────────────────────────────────────────────────────

func (s *MemoryStore) CreateGameWithDeck(ctx context.Context, playerIDs [2]string, deckKeys []string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	gid := newGameID()
	s.games[gid] = &GameMeta{
		ID:        gid,
		PlayerIDs: playerIDs,
		DeckKeys:  deckKeys,
		Status:    "active",
	}
	s.events[gid] = []game.Event{}
	// Seed the per-game lock so the first AppendEvent doesn't fabricate one.
	s.gameLocks.Store(gid, &sync.Mutex{})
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

// ─── Event Log ────────────────────────────────────────────────────────────────

// AppendEvent assigns the next seq without taking any lock. Concurrent
// callers must serialize themselves via a higher-level mechanism (e.g.
// the EventLocker interface). MemoryStore does not lock inside AppendEvent
// because the lock must cover the read-validate-append sequence as a
// unit, not just the append — see WithGameEvents below.
func (s *MemoryStore) AppendEvent(ctx context.Context, gameID string, e game.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	events := s.events[gameID]
	e.Seq = len(events)
	s.events[gameID] = append(events, e)
	return nil
}

// GetEvents returns a snapshot of the event log.
func (s *MemoryStore) GetEvents(ctx context.Context, gameID string) ([]game.Event, error) {
	return s.GetEventsFrom(ctx, gameID, 0)
}

func (s *MemoryStore) GetEventsFrom(ctx context.Context, gameID string, since int) ([]game.Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	events := s.events[gameID]
	if since >= len(events) {
		return []game.Event{}, nil
	}
	out := make([]game.Event, len(events)-since)
	copy(out, events[since:])
	return out, nil
}

// ApplyAction performs an atomic read-validate-append for a game action.
// It holds the per-game lock across the entire operation to ensure no
// concurrent modifications can cause conflicts.
func (s *MemoryStore) ApplyAction(
	ctx context.Context,
	gameID string,
	action game.UserAction,
) (*game.GameState, []game.Event, error) {
	// Get the per-game lock
	gl := s.lockForGame(gameID)
	gl.Lock()
	defer gl.Unlock()

	// Get game metadata
	g, ok := s.games[gameID]
	if !ok {
		return nil, nil, fmt.Errorf("game %s not found", gameID)
	}

	// Get current events
	events := s.events[gameID]

	// Replay to get current state
	var initial *game.GameState
	if len(g.DeckKeys) > 0 {
		// Derive seed from first event for deterministic replay. MUST
		// parse as string — see loadState in api/server.go for the same
		// requirement. If these two paths drift (one reads string, the
		// other reads float64), the replay builds a different deck order
		// and the runner's State view diverges from what ApplyAction
		// computes — the game can end in one replay while still appearing
		// mid-game in the other.
		var seed int64
		if len(events) > 0 && events[0].Type == game.EventGameStart {
			if payload, ok := events[0].Payload.(map[string]any); ok {
				if s, ok := payload["shuffle_seed"].(string); ok {
					seed, _ = strconv.ParseInt(s, 10, 64)
				}
			}
		}
		initial = game.NewGameWithDeck(g.DeckKeys, seed)
	} else {
		initial = game.NewGame()
	}
	game.ProcessAll(initial, events)

	// Validate the action
	if err := game.ValidateAction(initial, action); err != nil {
		return nil, nil, err
	}

	// Convert action to event
	newEvent := userActionToEvent(action)
	if newEvent == nil {
		return nil, nil, fmt.Errorf("failed to build event for action: %s", action.Type)
	}

	// Append the event
	s.mu.Lock()
	newEvent.Seq = len(s.events[gameID])
	s.events[gameID] = append(s.events[gameID], *newEvent)
	s.mu.Unlock()

	// Process the new event to get animation events
	animEvents := game.ProcessAll(initial, []game.Event{*newEvent})

	// Handle game over side effects
	if initial.Phase == game.PhaseGameOver {
		// Note: coin awards and status updates are handled by the API layer
		// since they need access to player IDs from GameMeta
	}

	return initial, animEvents, nil
}

// WithGameEvents runs fn under the per-game lock, holding it across both
// the read (GetEventsFrom) and any appends (AppendEvent) done inside fn.
// This is the only safe way to perform a read-validate-append sequence
// against the same game from concurrent callers. fn receives the current
// event log and may append to it via the provided append callback.
//
// Returns whatever fn returns. The lock is released after fn exits.
//
// Higher-level code should call WithGameEvents rather than reaching for
// AppendEvent directly when the read and write must be atomic.
func (s *MemoryStore) WithGameEvents(
	gameID string,
	since int,
	fn func(events []game.Event, append func(e game.Event) error) error,
) error {
	gl := s.lockForGame(gameID)
	gl.Lock()
	defer gl.Unlock()

	// We hold the per-game lock, so s.mu above is redundant for this
	// critical section — but we still need to RAISE the lock from the
	// per-game to the package level to avoid mid-callback interleaving
	// with a separate GetEvents call. Since the per-game lock is the
	// only thing that can race here (GetEvents takes s.mu, then reads),
	// we collect the snapshot before the callback runs.
	s.mu.Lock()
	events := s.events[gameID]
	if since >= len(events) {
		events = []game.Event{}
	} else {
		out := make([]game.Event, len(events)-since)
		copy(out, events[since:])
		events = out
	}
	s.mu.Unlock()

	// Appends bypass GetEvents (which takes s.mu) — they go straight to
	// the per-game lock. Since we already hold that lock, we can safely
	// append under s.mu without deadlocking.
	appendFn := func(e game.Event) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		events := s.events[gameID]
		e.Seq = len(events)
		s.events[gameID] = append(events, e)
		return nil
	}

	return fn(events, appendFn)
}

// ─── Player Cards ────────────────────────────────────────────────────────────

func (s *MemoryStore) GetPlayerCards(ctx context.Context, playerID string) (map[string]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c, ok := s.cards[playerID]
	if !ok {
		return map[string]int{}, nil
	}
	out := make(map[string]int, len(c))
	for k, v := range c {
		out[k] = v
	}
	return out, nil
}

func (s *MemoryStore) SavePlayerCards(ctx context.Context, playerID string, cards map[string]int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cp := make(map[string]int, len(cards))
	for k, v := range cards {
		cp[k] = v
	}
	s.cards[playerID] = cp
	return nil
}

// ─── Player Currency ──────────────────────────────────────────────────────────

func (s *MemoryStore) GetCoins(ctx context.Context, playerID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.coins[playerID], nil
}

func (s *MemoryStore) AwardCoins(ctx context.Context, playerID string, amount int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.coins[playerID] += amount
	return nil
}

// ─── Shop ────────────────────────────────────────────────────────────────

// packRNG is a simple xorshift64 RNG for deterministic pack opening.
type packRNG struct {
	state uint64
}

func newPackRNG(seed uint64) *packRNG {
	if seed == 0 {
		seed = 1
	}
	return &packRNG{state: seed}
}

func (r *packRNG) next() uint64 {
	r.state ^= r.state << 13
	r.state ^= r.state >> 7
	r.state ^= r.state << 17
	if r.state == 0 {
		r.state = 1
	}
	return r.state
}

func (r *packRNG) intn(n int) int {
	if n <= 0 {
		return 0
	}
	return int(r.next() % uint64(n))
}

// GetPackCatalog returns the available pack types.
func (s *MemoryStore) GetPackCatalog(ctx context.Context) ([]PackInfo, error) {
	// Return a copy to prevent external mutation
	catalog := make([]PackInfo, len(packCatalog))
	copy(catalog, packCatalog)
	return catalog, nil
}

// OpenPack opens a booster pack for the player.
// Deducts cost from coins, adds random cards from pack's pool to collection.
func (s *MemoryStore) OpenPack(ctx context.Context, playerID, packType string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Find the pack definition
	var pack *PackInfo
	for i := range packCatalog {
		if packCatalog[i].Type == packType {
			pack = &packCatalog[i]
			break
		}
	}
	if pack == nil {
		return nil, fmt.Errorf("unknown pack type: %s", packType)
	}

	// Check player has enough coins
	coins := s.coins[playerID]
	if coins < pack.Cost {
		return nil, fmt.Errorf("not enough coins: have %d, need %d", coins, pack.Cost)
	}

	// Deduct coins
	s.coins[playerID] = coins - pack.Cost

	// Draw cards from the pack's pool
	obtained := make([]string, pack.CardCount)
	for i := 0; i < pack.CardCount; i++ {
		idx := s.packRNG.intn(len(pack.Pool))
		obtained[i] = pack.Pool[idx]
	}

	// Add to player's collection
	if s.cards[playerID] == nil {
		s.cards[playerID] = make(map[string]int)
	}
	for _, key := range obtained {
		s.cards[playerID][key]++
	}

	return obtained, nil
}

// SellCard sells one copy of a card from the player's collection.
// Returns the coins earned.
func (s *MemoryStore) SellCard(ctx context.Context, playerID, cardKey string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Check player has the card
	playerCards := s.cards[playerID]
	if playerCards == nil {
		return 0, fmt.Errorf("player has no cards")
	}
	count := playerCards[cardKey]
	if count <= 0 {
		return 0, fmt.Errorf("player does not have card: %s", cardKey)
	}

	// Remove one copy
	playerCards[cardKey]--
	if playerCards[cardKey] == 0 {
		delete(playerCards, cardKey)
	}

	// Calculate sell value (25% of buy price, minimum 1)
	sellValue := cardSellValue(cardKey)
	if sellValue < 1 {
		sellValue = 1
	}

	// Add coins
	s.coins[playerID] += sellValue

	return sellValue, nil
}
