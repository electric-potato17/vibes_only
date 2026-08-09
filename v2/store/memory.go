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
	decks     map[string]*DeckMeta
	games     map[string]*GameMeta
	events    map[string][]game.Event
	gameLocks sync.Map                  // gameID -> *sync.Mutex
	packRNG   *packRNG                  // deterministic RNG for pack opening
}

// NewMemoryStore returns a ready-to-use MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		players: make(map[string]*Player),
		decks:   make(map[string]*DeckMeta),
		games:   make(map[string]*GameMeta),
		events:  make(map[string][]game.Event),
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

func (s *MemoryStore) CreateDeck(ctx context.Context, playerID, name string) (*DeckMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	deck := &DeckMeta{
		ID:              "d-" + newID(8),
		PlayerID:        playerID,
		Name:            name,
		Cards:           make(Deck),
		Coins:           0,
		Collection:      make(map[string]int),
		MatchmakingElo:  1000,
		CreatedAt:       "now",
		UpdatedAt:       "now",
	}
	s.decks[deck.ID] = deck
	return deck, nil
}

func (s *MemoryStore) GetDeck(ctx context.Context, deckID string) (*DeckMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return nil, fmt.Errorf("deck %s not found", deckID)
	}
	// Return a copy
	out := *d
	out.Cards = make(Deck, len(d.Cards))
	for k, v := range d.Cards {
		out.Cards[k] = v
	}
	out.Collection = make(map[string]int, len(d.Collection))
	for k, v := range d.Collection {
		out.Collection[k] = v
	}
	return &out, nil
}

func (s *MemoryStore) GetDecksForPlayer(ctx context.Context, playerID string) ([]*DeckMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var out []*DeckMeta
	for _, d := range s.decks {
		if d.PlayerID == playerID {
			cp := *d
			cp.Cards = make(Deck, len(d.Cards))
			for k, v := range d.Cards {
				cp.Cards[k] = v
			}
			cp.Collection = make(map[string]int, len(d.Collection))
			for k, v := range d.Collection {
				cp.Collection[k] = v
			}
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (s *MemoryStore) SaveDeckCards(ctx context.Context, deckID string, cards Deck) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return fmt.Errorf("deck %s not found", deckID)
	}
	cp := make(Deck, len(cards))
	for k, v := range cards {
		cp[k] = v
	}
	d.Cards = cp
	return nil
}

// ─── Games ────────────────────────────────────────────────────────────────────

func (s *MemoryStore) CreateGameWithDeck(ctx context.Context, deckIDs [2]string, deckKeys []string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	gid := newGameID()
	s.games[gid] = &GameMeta{
		ID:        gid,
		DeckIDs:   deckIDs,
		PlayerIDs: deckIDs, // derive player IDs from deck IDs for convenience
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

// ─── Event Log ──────────────────────────────────────────────────────────────────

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
		// since they need access to deck IDs from GameMeta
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

// ─── Deck Currency ────────────────────────────────────────────────────────────

func (s *MemoryStore) GetDeckCoins(ctx context.Context, deckID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return 0, fmt.Errorf("deck %s not found", deckID)
	}
	return d.Coins, nil
}

func (s *MemoryStore) AwardDeckCoins(ctx context.Context, deckID string, amount int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return fmt.Errorf("deck %s not found", deckID)
	}
	d.Coins += amount
	if d.Coins < 0 {
		d.Coins = 0
	}
	return nil
}

// ─── Deck Collection (owned cards for this deck) ──────────────────────────────

func (s *MemoryStore) GetDeckCollection(ctx context.Context, deckID string) (map[string]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return map[string]int{}, fmt.Errorf("deck %s not found", deckID)
	}
	out := make(map[string]int, len(d.Collection))
	for k, v := range d.Collection {
		out[k] = v
	}
	return out, nil
}

func (s *MemoryStore) SaveDeckCollection(ctx context.Context, deckID string, cards map[string]int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return fmt.Errorf("deck %s not found", deckID)
	}
	cp := make(map[string]int, len(cards))
	for k, v := range cards {
		cp[k] = v
	}
	d.Collection = cp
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

// OpenPack opens a booster pack for the deck.
// Deducts cost from coins, adds random cards from pack's pool to collection.
func (s *MemoryStore) OpenPack(ctx context.Context, deckID, packType string) ([]string, error) {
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

	// Check deck has enough coins
	d, ok := s.decks[deckID]
	if !ok {
		return nil, fmt.Errorf("deck %s not found", deckID)
	}
	if d.Coins < pack.Cost {
		return nil, fmt.Errorf("not enough coins: have %d, need %d", d.Coins, pack.Cost)
	}

	// Deduct coins
	d.Coins -= pack.Cost

	// Draw cards from the pack's pool
	obtained := make([]string, pack.CardCount)
	for i := 0; i < pack.CardCount; i++ {
		idx := s.packRNG.intn(len(pack.Pool))
		obtained[i] = pack.Pool[idx]
	}

	// Add to deck's collection
	if d.Collection == nil {
		d.Collection = make(map[string]int)
	}
	for _, key := range obtained {
		d.Collection[key]++
	}

	return obtained, nil
}

// SellCard sells one copy of a card from the deck's collection.
// Returns the coins earned.
func (s *MemoryStore) SellCard(ctx context.Context, deckID, cardKey string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return 0, fmt.Errorf("deck %s not found", deckID)
	}

	// Check deck has the card
	if d.Collection == nil {
		return 0, fmt.Errorf("deck has no cards")
	}
	count := d.Collection[cardKey]
	if count <= 0 {
		return 0, fmt.Errorf("deck does not have card: %s", cardKey)
	}

	// Remove one copy
	d.Collection[cardKey]--
	if d.Collection[cardKey] == 0 {
		delete(d.Collection, cardKey)
	}

	// Calculate sell value (25% of buy price, minimum 1)
	sellValue := cardSellValue(cardKey)
	if sellValue < 1 {
		sellValue = 1
	}

	// Add coins
	d.Coins += sellValue

	return sellValue, nil
}

// ─── Deck Matchmaking ────────────────────────────────────────────────────────────

func (s *MemoryStore) GetDeckElo(ctx context.Context, deckID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return 0, fmt.Errorf("deck %s not found", deckID)
	}
	return d.MatchmakingElo, nil
}

func (s *MemoryStore) UpdateDeckElo(ctx context.Context, deckID string, delta int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return fmt.Errorf("deck %s not found", deckID)
	}

	d.MatchmakingElo += delta
	if d.MatchmakingElo < 100 {
		d.MatchmakingElo = 100 // floor
	}
	d.MatchesPlayed++

	return nil
}