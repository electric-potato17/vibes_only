package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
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
// merchantPools holds card pools for merchant services, loaded from merchant_pools.json
type merchantPools struct {
	BuyCardUnits   []string `json:"buy_card_units"`
	BuyRareUnits   []string `json:"buy_rare_units"`
	BuyModifier    []string `json:"buy_modifier"`
	BuyMysteryAll  []string `json:"buy_mystery_all"`
}

type MemoryStore struct {
	mu           sync.Mutex
	players      map[string]*Player
	decks        map[string]*DeckMeta
	games        map[string]*GameMeta
	events       map[string][]game.Event
	gameLocks    sync.Map                   // gameID -> *sync.Mutex
	packRNG      *game.XorShift64           // deterministic RNG for pack opening
	merchantPools *merchantPools
}

// NewMemoryStore returns a ready-to-use MemoryStore.
func NewMemoryStore() *MemoryStore {
	pools := loadMerchantPools()
	return &MemoryStore{
		players:       make(map[string]*Player),
		decks:         make(map[string]*DeckMeta),
		games:         make(map[string]*GameMeta),
		events:        make(map[string][]game.Event),
		packRNG:       game.NewXorShift64(12345), // deterministic seed for pack opening
		merchantPools: pools,
	}
}

// loadMerchantPools loads card pools from merchant_pools.json
func loadMerchantPools() *merchantPools {
	data, err := os.ReadFile("merchant_pools.json")
	if err != nil {
		// Fallback to defaults if file not found
		return &merchantPools{
			BuyCardUnits:  []string{"farmer", "knight", "red_ally", "salvager", "gardener", "veteran", "coach", "farmer_lord", "modifier_magnet"},
			BuyRareUnits:  []string{"gardener", "veteran", "farmer_lord", "salvager", "red_ally", "coach", "modifier_magnet"},
			BuyModifier:   []string{"mod_plus1", "mod_delete", "mod_copy", "mod_reroll"},
			BuyMysteryAll: []string{"farmer", "knight", "red_ally", "salvager", "gardener", "veteran", "coach", "farmer_lord", "modifier_magnet", "mod_plus1", "mod_delete", "mod_copy", "mod_reroll"},
		}
	}
	var pools merchantPools
	if err := json.Unmarshal(data, &pools); err != nil {
		// Fallback on parse error
		return &merchantPools{
			BuyCardUnits:  []string{"farmer", "knight", "red_ally", "salvager", "gardener", "veteran", "coach", "farmer_lord", "modifier_magnet"},
			BuyRareUnits:  []string{"gardener", "veteran", "farmer_lord", "salvager", "red_ally", "coach", "modifier_magnet"},
			BuyModifier:   []string{"mod_plus1", "mod_delete", "mod_copy", "mod_reroll"},
			BuyMysteryAll: []string{"farmer", "knight", "red_ally", "salvager", "gardener", "veteran", "coach", "farmer_lord", "modifier_magnet", "mod_plus1", "mod_delete", "mod_copy", "mod_reroll"},
		}
	}
	return &pools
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
			if !fastCheck(p.PasswordHash, password) {
				return nil, ErrWrongPassword
			}
			return p, nil
		}
	}

	hash := fastHash(password)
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

// ApplyAction performs an atomic read-validate-append for a game event.
// It holds the per-game lock across the entire operation to ensure no
// concurrent modifications can cause conflicts.
func (s *MemoryStore) ApplyAction(
	ctx context.Context,
	gameID string,
	ev game.Event,
) (*game.GameState, []game.Event, error) {
	// Get the per-game lock
	gl := s.lockForGame(gameID)
	gl.Lock()
	defer gl.Unlock()

	// Get game metadata (protected by s.mu)
	s.mu.Lock()
	g, ok := s.games[gameID]
	if !ok {
		s.mu.Unlock()
		return nil, nil, fmt.Errorf("game %s not found", gameID)
	}

	// Get current events (protected by s.mu)
	events := s.events[gameID]
	s.mu.Unlock()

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

	// Validate the event
	if err := game.ValidateEvent(initial, ev); err != nil {
		return nil, nil, err
	}

	// Append the event
	s.mu.Lock()
	ev.Seq = len(s.events[gameID])
	s.events[gameID] = append(s.events[gameID], ev)
	s.mu.Unlock()

	// Process the new event to get animation events
	animEvents := game.ProcessAll(initial, []game.Event{ev})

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
		idx := s.packRNG.IntN(len(pack.Pool))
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

// ─── Street Merchant ────────────────────────────────────────────────────────────

func (s *MemoryStore) GetMerchantVisit(ctx context.Context, deckID string) (*MerchantVisit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return nil, fmt.Errorf("deck %s not found", deckID)
	}

	// Generate deterministic seed for this visit: deckID + visit counter
	visitSeed := game.SimpleHash(deckID, fmt.Sprintf("%d", d.MerchantVisits))
	d.MerchantVisits++
	rng := game.NewXorShift64(visitSeed)

	// Get contacts to modify weights
	contacts := d.Contacts
	if contacts == nil {
		contacts = []string{}
	}

	// Base weights
	weights := map[MerchantType]float64{
		MerchantPeddler:   0.30,
		MerchantScavenger: 0.15,
		MerchantBlesser:   0.15,
		MerchantFence:     0.15,
		MerchantCurio:     0.15,
		MerchantGambler:   0.10,
	}

	// Apply contact modifiers
	for _, c := range contacts {
		switch c {
		case "contact_fence":
			weights[MerchantFence] *= 2.0
		case "contact_blesser":
			weights[MerchantBlesser] *= 2.0
		case "contact_scavenger":
			weights[MerchantScavenger] *= 2.0
		case "discount_all":
			// Handled in service cost calculation
		case "extra_service":
			// Handled in service generation
		}
	}

	// Roll merchant type
	merchantType := rollMerchantType(weights, rng)

	// Pick name and dialogue
	name := merchantNames[merchantType][rng.IntN(len(merchantNames[merchantType]))]
	dialogue := merchantDialogues[merchantType][rng.IntN(len(merchantDialogues[merchantType]))]

	// Generate services
	services := generateServices(merchantType, contacts, rng)

	// Apply extra_service contact
	hasExtra := false
	for _, c := range contacts {
		if c == "extra_service" {
			hasExtra = true
			break
		}
	}
	if hasExtra && len(services) < 4 {
		// Add one more service of same type
		services = append(services, generateServices(merchantType, contacts, rng)...)
	}

	visit := &MerchantVisit{
		DeckID:   deckID,
		Type:     merchantType,
		Name:     name,
		Dialogue: dialogue,
		Services: services,
		Seed:     visitSeed,
	}

	// Store current visit on deck for ExecuteMerchantService
	d.CurrentMerchant = visit
	s.decks[deckID] = d

	return visit, nil
}

func (s *MemoryStore) GetMerchantVisitCopy(ctx context.Context, deckID string) (*MerchantVisit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return nil, fmt.Errorf("deck %s not found", deckID)
	}

	if d.CurrentMerchant == nil {
		return nil, fmt.Errorf("no active merchant visit")
	}

	// Return a copy so callers can compare before/after
	orig := d.CurrentMerchant
	visitCopy := *orig
	visitCopy.Services = make([]MerchantService, len(orig.Services))
	copy(visitCopy.Services, orig.Services)
	return &visitCopy, nil
}

func (s *MemoryStore) ExecuteMerchantService(ctx context.Context, deckID string, serviceIndex int) (*MerchantVisit, *ServiceResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return nil, nil, fmt.Errorf("deck %s not found", deckID)
	}

	visit := d.CurrentMerchant
	if visit == nil {
		return nil, nil, fmt.Errorf("no active merchant visit")
	}

	if serviceIndex < 0 || serviceIndex >= len(visit.Services) {
		return nil, nil, fmt.Errorf("invalid service index")
	}

	service := visit.Services[serviceIndex]

	// Apply discount_all contact
	cost := service.Cost
	for _, c := range d.Contacts {
		if c == "discount_all" {
			cost = int(float64(cost) * 0.8)
			break
		}
	}

	// Check coins
	coins := d.Coins
	if coins < cost {
		return visit, &ServiceResult{
			Success: false,
			Message: fmt.Sprintf("Not enough coins: need %d, have %d", cost, coins),
		}, nil
	}

	// Execute service
	var result *ServiceResult
	switch service.Type {
	case ServiceBuyCard:
		result = s.executeBuyCard(ctx, deckID, cost, game.NewXorShift64(visit.Seed + uint64(serviceIndex)))
	case ServiceSellFromDeck:
		result = s.executeSellFromDeck(ctx, deckID, cost, game.NewXorShift64(visit.Seed + uint64(serviceIndex)))
	case ServiceBlessCard:
		result = s.executeBlessCard(ctx, deckID, cost, service.BlessPool, game.NewXorShift64(visit.Seed + uint64(serviceIndex)))
	case ServiceBuyRare:
		result = s.executeBuyRare(ctx, deckID, cost, game.NewXorShift64(visit.Seed + uint64(serviceIndex)))
	case ServiceBuyModifier:
		result = s.executeBuyModifier(ctx, deckID, cost, game.NewXorShift64(visit.Seed + uint64(serviceIndex)))
	case ServiceBuyMystery:
		result = s.executeBuyMystery(ctx, deckID, cost, game.NewXorShift64(visit.Seed + uint64(serviceIndex)))
	case ServiceBuyPack:
		result = s.executeBuyPack(ctx, deckID, cost, service.PackType, game.NewXorShift64(visit.Seed + uint64(serviceIndex)))
	default:
		return visit, &ServiceResult{Success: false, Message: "Unknown service type"}, nil
	}

	// Deduct coins
	d.Coins -= cost

	// Service consumes the slot (can't buy same service twice) — modify slice in place
	copy(visit.Services[serviceIndex:], visit.Services[serviceIndex+1:])
	visit.Services = visit.Services[:len(visit.Services)-1]
	d.CurrentMerchant = visit
	s.decks[deckID] = d

	return visit, result, nil
}

func (s *MemoryStore) GetContacts(ctx context.Context, deckID string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return nil, fmt.Errorf("deck %s not found", deckID)
	}

	if d.Contacts == nil {
		return []string{}, nil
	}
	contacts := make([]string, len(d.Contacts))
	copy(contacts, d.Contacts)
	return contacts, nil
}

func (s *MemoryStore) BuyContact(ctx context.Context, deckID string, contactID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return fmt.Errorf("deck %s not found", deckID)
	}

	// Find contact in catalog
	var contact *MerchantContact
	for i := range contactCatalog {
		if contactCatalog[i].ID == contactID {
			contact = &contactCatalog[i]
			break
		}
	}
	if contact == nil {
		return fmt.Errorf("unknown contact: %s", contactID)
	}

	// Check if already owned
	for _, c := range d.Contacts {
		if c == contactID {
			return fmt.Errorf("contact already owned")
		}
	}

	// Check prerequisites
	for _, req := range contact.Requires {
		hasReq := false
		for _, owned := range d.Contacts {
			if owned == req {
				hasReq = true
				break
			}
		}
		if !hasReq {
			return fmt.Errorf("prerequisite not met: %s", req)
		}
	}

	// Check coins (read directly to avoid deadlock)
	coins := d.Coins
	if coins < contact.Cost {
		return fmt.Errorf("not enough coins: need %d, have %d", contact.Cost, coins)
	}

	// Deduct coins directly
	d.Coins -= contact.Cost
	if d.Contacts == nil {
		d.Contacts = []string{}
	}
	d.Contacts = append(d.Contacts, contactID)
	s.decks[deckID] = d

	return nil
}

// ─── Service executions ────────────────────────────────────────────────────────

func (s *MemoryStore) executeBuyCard(ctx context.Context, deckID string, cost int, rng *game.XorShift64) *ServiceResult {
	d := s.decks[deckID]
	units := s.merchantPools.BuyCardUnits
	card := units[rng.IntN(len(units))]
	d.Collection[card]++
	d.Coins -= cost

	return &ServiceResult{
		Success:     true,
		Message:     fmt.Sprintf("Purchased %s for %d💰", card, cost),
		CoinsChange: -cost,
		CardsGained: []string{card},
	}
}

func (s *MemoryStore) executeSellFromDeck(ctx context.Context, deckID string, cost int, rng *game.XorShift64) *ServiceResult {
	d := s.decks[deckID]

	deckKeys := make([]string, 0)
	for k, v := range d.Cards {
		for i := 0; i < v; i++ {
			deckKeys = append(deckKeys, k)
		}
	}

	if len(deckKeys) == 0 {
		d.Coins += cost
		return &ServiceResult{Success: false, Message: "Deck is empty, cost refunded", CoinsChange: 0}
	}

	rng.Shuffle(len(deckKeys), func(i, j int) { deckKeys[i], deckKeys[j] = deckKeys[j], deckKeys[i] })
	drawCount := 3
	if len(deckKeys) < 3 {
		drawCount = len(deckKeys)
	}
	drawn := deckKeys[:drawCount]

	soldCard := drawn[0]
	sellValue := cardSellValue(soldCard)

	newDeck := make(map[string]int)
	for _, k := range deckKeys {
		newDeck[k]++
	}
	newDeck[soldCard]--
	if newDeck[soldCard] <= 0 {
		delete(newDeck, soldCard)
	}
	d.Cards = newDeck
	d.Coins += sellValue - cost

	return &ServiceResult{
		Success:     true,
		Message:     fmt.Sprintf("Drew %d, sold %s for %d💰 (paid %d💰)", drawCount, soldCard, sellValue, cost),
		CoinsChange: sellValue - cost,
		CardSold:    soldCard,
		CardsGained: drawn[1:],
	}
}

func (s *MemoryStore) executeBlessCard(ctx context.Context, deckID string, cost int, blessPool []string, rng *game.XorShift64) *ServiceResult {
	d := s.decks[deckID]
	collection := d.Collection
	if len(collection) == 0 {
		d.Coins += cost
		return &ServiceResult{Success: false, Message: "No cards to bless, cost refunded", CoinsChange: 0}
	}

	var cards []string
	for k, v := range collection {
		for i := 0; i < v; i++ {
			cards = append(cards, k)
		}
	}
	if len(cards) == 0 {
		d.Coins += cost
		return &ServiceResult{Success: false, Message: "No cards to bless, cost refunded", CoinsChange: 0}
	}

	target := cards[rng.IntN(len(cards))]
	modifier := blessPool[rng.IntN(len(blessPool))]

	collection[target]--
	if collection[target] <= 0 {
		delete(collection, target)
	}
	collection[modifier]++
	d.Collection = collection
	d.Coins -= cost

	return &ServiceResult{
		Success:      true,
		Message:      fmt.Sprintf("Blessed %s with %s!", target, modifier),
		CoinsChange:  -cost,
		CardBlessed:  target,
		ModifierUsed: modifier,
	}
}

func (s *MemoryStore) executeBuyRare(ctx context.Context, deckID string, cost int, rng *game.XorShift64) *ServiceResult {
	d := s.decks[deckID]
	rares := s.merchantPools.BuyRareUnits
	card := rares[rng.IntN(len(rares))]
	d.Collection[card]++
	d.Coins -= cost

	return &ServiceResult{
		Success:     true,
		Message:     fmt.Sprintf("Purchased rare %s for %d💰", card, cost),
		CoinsChange: -cost,
		CardsGained: []string{card},
	}
}

func (s *MemoryStore) executeBuyModifier(ctx context.Context, deckID string, cost int, rng *game.XorShift64) *ServiceResult {
	d := s.decks[deckID]
	mods := s.merchantPools.BuyModifier
	card := mods[rng.IntN(len(mods))]
	d.Collection[card]++
	d.Coins -= cost

	return &ServiceResult{
		Success:     true,
		Message:     fmt.Sprintf("Purchased modifier %s for %d💰", card, cost),
		CoinsChange: -cost,
		CardsGained: []string{card},
	}
}

func (s *MemoryStore) executeBuyMystery(ctx context.Context, deckID string, cost int, rng *game.XorShift64) *ServiceResult {
	d := s.decks[deckID]
	allCards := s.merchantPools.BuyMysteryAll
	card := allCards[rng.IntN(len(allCards))]
	d.Collection[card]++
	d.Coins -= cost

	return &ServiceResult{
		Success:     true,
		Message:     fmt.Sprintf("Mystery card: %s for %d💰", card, cost),
		CoinsChange: -cost,
		CardsGained: []string{card},
	}
}

func (s *MemoryStore) executeBuyPack(ctx context.Context, deckID string, cost int, packType string, rng *game.XorShift64) *ServiceResult {
	// Use the packRNG for deterministic pack opening
	cards, err := s.openPackInternal(deckID, packType)
	if err != nil {
		return &ServiceResult{Success: false, Message: err.Error()}
	}
	d := s.decks[deckID]
	d.Coins -= cost
	return &ServiceResult{
		Success:     true,
		Message:     fmt.Sprintf("Opened %s pack: %d cards", packType, len(cards)),
		CoinsChange: -cost,
		CardsGained: cards,
	}
}

// openPackInternal opens a pack without locking (caller must hold lock)
func (s *MemoryStore) openPackInternal(deckID, packType string) ([]string, error) {
	// Find pack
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

	d := s.decks[deckID]
	if d.Coins < pack.Cost {
		return nil, fmt.Errorf("not enough coins: have %d, need %d", d.Coins, pack.Cost)
	}

	// Use the deterministic pack RNG
	var result []string
	for i := 0; i < pack.CardCount; i++ {
		idx := s.packRNG.Next() % uint64(len(pack.Pool))
		result = append(result, pack.Pool[idx])
	}
	for _, c := range result {
		d.Collection[c]++
	}
	return result, nil
}

// ─── Shop ──────────────────────────────────────────────────────────────

func (s *MemoryStore) GetShop(ctx context.Context, deckID string) ([]ShopItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return nil, fmt.Errorf("deck %s not found", deckID)
	}

	// Build shop inventory based on collection and some rules
	// Cards not in collection or with low count have higher stock
	inventory := buildShopInventory(d.Collection)
	return inventory, nil
}

// BuyShopCard purchases one unit of cardKey from the shop inventory.
// Stock is derived from the collection (buildShopInventory), so validation
// and the mutation must happen under one lock hold.
func (s *MemoryStore) BuyShopCard(ctx context.Context, deckID, cardKey string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, ok := s.decks[deckID]
	if !ok {
		return 0, fmt.Errorf("deck %s not found", deckID)
	}

	var item *ShopItem
	inventory := buildShopInventory(d.Collection)
	for i := range inventory {
		if inventory[i].Key == cardKey {
			item = &inventory[i]
			break
		}
	}
	if item == nil {
		return 0, fmt.Errorf("%s is not sold here", cardKey)
	}
	if item.Stock <= 0 {
		return 0, fmt.Errorf("%s is sold out", cardKey)
	}
	if d.Coins < item.Cost {
		return 0, fmt.Errorf("not enough coins: need %d, have %d", item.Cost, d.Coins)
	}

	d.Coins -= item.Cost
	d.Collection[cardKey]++
	return d.Coins, nil
}

// buildShopInventory creates the shop inventory based on what the player has
func buildShopInventory(collection map[string]int) []ShopItem {
	// Base shop items - all available cards with prices
	baseItems := map[string]struct {
		cost        int
		maxStock    int
		description string
	}{
		"farmer":        {12, 5, "Score 2, Duration 1"},
		"knight":        {20, 4, "Score 3, Duration 1"},
		"red_ally":      {15, 3, "When any card played, +1 score"},
		"salvager":      {18, 3, "When card discarded, draw 1"},
		"gardener":      {25, 2, "Turn end: +1 per farmer in discard"},
		"veteran":       {30, 2, "When played: +1 per 2 knights in discard"},
		"coach":         {22, 3, "When played: draw 1 card"},
		"farmer_lord":   {40, 1, "Turn end: if 3+ farmers in discard, +3 score"},
		"modifier_magnet": {28, 2, "When modifier applied, +2 score"},
	}

	// Modifier cards
	modItems := map[string]struct {
		cost        int
		maxStock    int
		description string
	}{
		"mod_plus1":  {15, 3, "+1 Score to a card"},
		"mod_delete": {20, 2, "Remove a card from deck"},
		"mod_copy":   {25, 2, "Duplicate a card in deck"},
		"mod_reroll": {18, 3, "Randomly transform a card"},
	}

	var items []ShopItem
	// Add unit cards
	for key, info := range baseItems {
		owned := collection[key]
		// Less stock if player already owns many
		stock := info.maxStock - owned/3
		if stock < 0 {
			stock = 0
		}
		if stock > info.maxStock {
			stock = info.maxStock
		}
		items = append(items, ShopItem{
			Key:         key,
			Name:        key, // Will be replaced by carddb.Name in UI
			Cost:        info.cost,
			Stock:       stock,
			MaxStock:    info.maxStock,
			Description: info.description,
		})
	}

	// Add modifier cards
	for key, info := range modItems {
		owned := collection[key]
		stock := info.maxStock - owned/2
		if stock < 0 {
			stock = 0
		}
		if stock > info.maxStock {
			stock = info.maxStock
		}
		items = append(items, ShopItem{
			Key:         key,
			Name:        key,
			Cost:        info.cost,
			Stock:       stock,
			MaxStock:    info.maxStock,
			Description: info.description,
		})
	}

	// Stable display order: cheap first, then alphabetical. Map ranges above
	// are randomized, and the shop UI should not reshuffle between visits.
	sort.Slice(items, func(i, j int) bool {
		if items[i].Cost != items[j].Cost {
			return items[i].Cost < items[j].Cost
		}
		return items[i].Key < items[j].Key
	})

	return items
}