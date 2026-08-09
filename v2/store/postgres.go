package store

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math/big"
	"strconv"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/phil/cardgame/v2/game"
)

// PostgresStore implements Store using PostgreSQL.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore connects to Postgres and returns a Store.
func NewPostgresStore(ctx context.Context, connStr string) (*PostgresStore, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		return nil, fmt.Errorf("pgxpool.New: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("postgres ping: %w", err)
	}
	return &PostgresStore{pool: pool}, nil
}

// Close shuts down the connection pool.
func (s *PostgresStore) Close() error {
	s.pool.Close()
	return nil
}

// ─── Players ──────────────────────────────────────────────────────────────────

func (s *PostgresStore) GetOrCreatePlayer(ctx context.Context, username, password string) (*Player, error) {

	var p Player
	err := s.pool.QueryRow(ctx,
		`SELECT id, username, password_hash FROM players WHERE username = $1`,
		username,
	).Scan(&p.ID, &p.Username, &p.PasswordHash)

	if err == nil {
		if !checkPassword(p.PasswordHash, password) {
			return nil, ErrWrongPassword
		}
		return &p, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	// Create new player
	hash := hashPassword(password)
	p = Player{
		ID:           newID(8),
		Username:     username,
		PasswordHash: hash,
	}
	_, err = s.pool.Exec(ctx,
		`INSERT INTO players (id, username, password_hash) VALUES ($1, $2, $3)`,
		p.ID, p.Username, p.PasswordHash,
	)
	if err != nil {
		return nil, fmt.Errorf("insert player: %w", err)
	}
	return &p, nil
}

// ─── Decks ────────────────────────────────────────────────────────────────────

func (s *PostgresStore) CreateDeck(ctx context.Context, playerID, name string) (*DeckMeta, error) {
	deckID := "d-" + newID(8)
	_, err := s.pool.Exec(ctx,
		`INSERT INTO decks (id, player_id, name, cards, coins, collection, matchmaking_elo) VALUES ($1, $2, $3, '{}', 0, '{}', 1000)`,
		deckID, playerID, name,
	)
	if err != nil {
		return nil, fmt.Errorf("create deck: %w", err)
	}
	return s.GetDeck(ctx, deckID)
}

func (s *PostgresStore) GetDeck(ctx context.Context, deckID string) (*DeckMeta, error) {
	var d DeckMeta
	var cardsRaw, collectionRaw []byte
	err := s.pool.QueryRow(ctx,
		`SELECT id, player_id, name, cards, coins, collection, matchmaking_elo, created_at, updated_at FROM decks WHERE id = $1`,
		deckID,
	).Scan(&d.ID, &d.PlayerID, &d.Name, &cardsRaw, &d.Coins, &collectionRaw, &d.MatchmakingElo, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("deck %s not found", deckID)
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(cardsRaw, &d.Cards)
	_ = json.Unmarshal(collectionRaw, &d.Collection)
	return &d, nil
}

func (s *PostgresStore) GetDecksForPlayer(ctx context.Context, playerID string) ([]*DeckMeta, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, player_id, name, cards, coins, collection, matchmaking_elo, created_at, updated_at FROM decks WHERE player_id = $1`,
		playerID,
	)
	if err != nil {
		return nil, fmt.Errorf("query decks: %w", err)
	}
	defer rows.Close()

	var out []*DeckMeta
	for rows.Next() {
		var d DeckMeta
		var cardsRaw, collectionRaw []byte
		if err := rows.Scan(&d.ID, &d.PlayerID, &d.Name, &cardsRaw, &d.Coins, &collectionRaw, &d.MatchmakingElo, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(cardsRaw, &d.Cards)
		_ = json.Unmarshal(collectionRaw, &d.Collection)
		out = append(out, &d)
	}
	return out, rows.Err()
}

func (s *PostgresStore) SaveDeckCards(ctx context.Context, deckID string, cards Deck) error {
	raw, err := json.Marshal(cards)
	if err != nil {
		return fmt.Errorf("marshal deck: %w", err)
	}
	_, err = s.pool.Exec(ctx,
		`UPDATE decks SET cards = $1, updated_at = now() WHERE id = $2`,
		raw, deckID,
	)
	return err
}

// ─── Games ────────────────────────────────────────────────────────────────────

func (s *PostgresStore) CreateGameWithDeck(ctx context.Context, playerIDs [2]string, deckKeys []string) (string, error) {
	gid := newGameID()

	var deckJSON []byte
	var err error
	if len(deckKeys) > 0 {
		deckJSON, err = json.Marshal(deckKeys)
		if err != nil {
			return "", fmt.Errorf("marshal deck: %w", err)
		}
	}

	_, err = s.pool.Exec(ctx,
		`INSERT INTO games (id, player_ids, deck_keys, status) VALUES ($1, $2, $3, 'active')`,
		gid, []string{playerIDs[0], playerIDs[1]}, deckJSON,
	)
	if err != nil {
		return "", fmt.Errorf("create game: %w", err)
	}
	return gid, nil
}

func (s *PostgresStore) GetGame(ctx context.Context, gameID string) (*GameMeta, error) {
	var g GameMeta
	var ids []string
	var deckJSON []byte
	err := s.pool.QueryRow(ctx,
		`SELECT id, player_ids, deck_keys, status FROM games WHERE id = $1`, gameID,
	).Scan(&g.ID, &ids, &deckJSON, &g.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("game %s not found", gameID)
	}
	if err != nil {
		return nil, err
	}
	if len(ids) >= 2 {
		g.PlayerIDs = [2]string{ids[0], ids[1]}
	}
	if len(deckJSON) > 0 {
		_ = json.Unmarshal(deckJSON, &g.DeckKeys)
	}
	return &g, nil
}

func (s *PostgresStore) SetStatus(ctx context.Context, gameID, status string) error {
	var err error
	if status == "finished" {
		_, err = s.pool.Exec(ctx,
			`UPDATE games SET status = $1, finished_at = now() WHERE id = $2`, status, gameID,
		)
	} else {
		_, err = s.pool.Exec(ctx,
			`UPDATE games SET status = $1 WHERE id = $2`, status, gameID,
		)
	}
	return err
}

// ─── Event Log ────────────────────────────────────────────────────────────────

func (s *PostgresStore) AppendEvent(ctx context.Context, gameID string, e game.Event) error {
	// Get next seq
	var seq int
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(MAX(seq), -1) + 1 FROM game_log WHERE game_id = $1`, gameID,
	).Scan(&seq)
	if err != nil {
		return fmt.Errorf("get seq: %w", err)
	}

	payload, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	_, err = s.pool.Exec(ctx,
		`INSERT INTO game_log (game_id, seq, player, event_type, event_data) VALUES ($1, $2, $3, $4, $5)`,
		gameID, seq, e.Player, e.Type, payload,
	)
	return err
}

func (s *PostgresStore) GetEvents(ctx context.Context, gameID string) ([]game.Event, error) {
	return s.getEventsFrom(ctx, gameID, 0)
}

func (s *PostgresStore) GetEventsFrom(ctx context.Context, gameID string, since int) ([]game.Event, error) {
	return s.getEventsFrom(ctx, gameID, since)
}

func (s *PostgresStore) getEventsFrom(ctx context.Context, gameID string, since int) ([]game.Event, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT seq, player, event_type, event_data FROM game_log
		 WHERE game_id = $1 AND seq >= $2
		 ORDER BY seq`, gameID, since,
	)
	if err != nil {
		return nil, fmt.Errorf("query events: %w", err)
	}
	defer rows.Close()

	var events []game.Event
	for rows.Next() {
		var seq, player int
		var eventType string
		var raw []byte
		if err := rows.Scan(&seq, &player, &eventType, &raw); err != nil {
			return nil, err
		}
		var e game.Event
		if err := json.Unmarshal(raw, &e); err != nil {
			return nil, fmt.Errorf("unmarshal event: %w", err)
		}
		e.Seq = seq
		events = append(events, e)
	}
	if events == nil {
		events = []game.Event{}
	}
	return events, rows.Err()
}

// ─── Player Cards ────────────────────────────────────────────────────────────

func (s *PostgresStore) GetPlayerCards(ctx context.Context, playerID string) (map[string]int, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT card_key, count FROM player_cards WHERE player_id = $1`,
		playerID,
	)
	if err != nil {
		return nil, fmt.Errorf("query player_cards: %w", err)
	}
	defer rows.Close()

	cards := make(map[string]int)
	for rows.Next() {
		var key string
		var count int
		if err := rows.Scan(&key, &count); err != nil {
			return nil, err
		}
		cards[key] = count
	}
	return cards, rows.Err()
}

func (s *PostgresStore) SavePlayerCards(ctx context.Context, playerID string, cards map[string]int) error {
	// Delete existing rows then upsert
	_, err := s.pool.Exec(ctx,
		`DELETE FROM player_cards WHERE player_id = $1`, playerID,
	)
	if err != nil {
		return fmt.Errorf("delete player_cards: %w", err)
	}

	for key, count := range cards {
		if count <= 0 {
			continue
		}
		_, err = s.pool.Exec(ctx,
			`INSERT INTO player_cards (player_id, card_key, count) VALUES ($1, $2, $3)`,
			playerID, key, count,
		)
		if err != nil {
			return fmt.Errorf("insert player_cards: %w", err)
		}
	}
	return nil
}

// ─── Deck Currency ─────────────────────────────────────────────────────────────

func (s *PostgresStore) GetDeckCoins(ctx context.Context, deckID string) (int, error) {
	var coins int
	err := s.pool.QueryRow(ctx,
		`SELECT coins FROM decks WHERE id = $1`,
		deckID,
	).Scan(&coins)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("deck %s not found", deckID)
	}
	if err != nil {
		return 0, err
	}
	return coins, nil
}

func (s *PostgresStore) AwardDeckCoins(ctx context.Context, deckID string, amount int) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE decks SET coins = coins + $1 WHERE id = $2`,
		amount, deckID,
	)
	return err
}

// ─── Deck Collection ────────────────────────────────────────────────────────────

func (s *PostgresStore) GetDeckCollection(ctx context.Context, deckID string) (map[string]int, error) {
	var collectionRaw []byte
	err := s.pool.QueryRow(ctx,
		`SELECT collection FROM decks WHERE id = $1`,
		deckID,
	).Scan(&collectionRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return map[string]int{}, fmt.Errorf("deck %s not found", deckID)
	}
	if err != nil {
		return nil, err
	}
	var cards map[string]int
	_ = json.Unmarshal(collectionRaw, &cards)
	if cards == nil {
		cards = make(map[string]int)
	}
	return cards, nil
}

func (s *PostgresStore) SaveDeckCollection(ctx context.Context, deckID string, cards map[string]int) error {
	raw, err := json.Marshal(cards)
	if err != nil {
		return fmt.Errorf("marshal collection: %w", err)
	}
	_, err = s.pool.Exec(ctx,
		`UPDATE decks SET collection = $1 WHERE id = $2`,
		raw, deckID,
	)
	return err
}

// ─── Shop ────────────────────────────────────────────────────────────────

// GetPackCatalog returns the available pack types.
func (s *PostgresStore) GetPackCatalog(ctx context.Context) ([]PackInfo, error) {
	catalog := make([]PackInfo, len(packCatalog))
	copy(catalog, packCatalog)
	return catalog, nil
}

// OpenPack opens a booster pack for the deck.
// Uses a transaction to ensure atomicity: deduct coins + add cards.
func (s *PostgresStore) OpenPack(ctx context.Context, deckID, packType string) ([]string, error) {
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

	// Use a transaction for atomicity
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	// Check and deduct coins in one query
	var coins int
	err = tx.QueryRow(ctx,
		`UPDATE decks SET coins = coins - $1 WHERE id = $2 AND coins >= $1 RETURNING coins`,
		pack.Cost, deckID,
	).Scan(&coins)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("not enough coins")
		}
		return nil, fmt.Errorf("deduct coins: %w", err)
	}

	// Draw cards from the pack's pool
	// Use a simple deterministic approach: hash deckID + packType + index
	obtained := make([]string, pack.CardCount)
	for i := 0; i < pack.CardCount; i++ {
		idx := simpleHash(deckID, packType, i) % len(pack.Pool)
		obtained[i] = pack.Pool[idx]
	}

	// Add cards to collection
	for _, key := range obtained {
		_, err = tx.Exec(ctx,
			`UPDATE decks SET collection = jsonb_set(
				COALESCE(collection, '{}'),
				'{` + key + `}',
				COALESCE((collection->>` + key + `)::int, 0) + 1
			) WHERE id = $1`,
			deckID,
		)
		if err != nil {
			return nil, fmt.Errorf("add card to collection: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}

	return obtained, nil
}

// simpleHash provides a deterministic hash for pack opening.
// Not cryptographically secure, but deterministic for testing.
func simpleHash(deckID, packType string, index int) int {
	h := fnv.New64a()
	_, _ = h.Write([]byte(deckID))
	_, _ = h.Write([]byte(packType))
	_, _ = h.Write([]byte(fmt.Sprintf("%d", index)))
	return int(h.Sum64())
}

// SellCard sells one copy of a card from the deck's collection.
func (s *PostgresStore) SellCard(ctx context.Context, deckID, cardKey string) (int, error) {
	// Check deck has the card
	var count int
	err := s.pool.QueryRow(ctx,
		`SELECT (collection->>$1)::int FROM decks WHERE id = $2`,
		cardKey, deckID,
	).Scan(&count)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, fmt.Errorf("deck does not have card: %s", cardKey)
		}
		return 0, fmt.Errorf("query card count: %w", err)
	}
	if count <= 0 {
		return 0, fmt.Errorf("deck does not have card: %s", cardKey)
	}

	// Calculate sell value
	sellValue := cardSellValue(cardKey)
	if sellValue < 1 {
		sellValue = 1
	}

	// Decrement card count and add coins in a transaction
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if count == 1 {
		_, err = tx.Exec(ctx,
			`UPDATE decks SET collection = collection - $1 WHERE id = $2`,
			fmt.Sprintf("{\"%s\"}", cardKey), deckID,
		)
	} else {
		_, err = tx.Exec(ctx,
			`UPDATE decks SET collection = jsonb_set(
				collection,
				'{` + cardKey + `}',
				(collection->>` + cardKey + `)::int - 1
			) WHERE id = $1`,
			deckID,
		)
	}
	if err != nil {
		return 0, fmt.Errorf("update card count: %w", err)
	}

	_, err = tx.Exec(ctx,
		`UPDATE decks SET coins = coins + $1 WHERE id = $2`,
		sellValue, deckID,
	)
	if err != nil {
		return 0, fmt.Errorf("add coins: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit transaction: %w", err)
	}

	return sellValue, nil
}

// ─── Deck Matchmaking ────────────────────────────────────────────────────────────

func (s *PostgresStore) GetDeckElo(ctx context.Context, deckID string) (int, error) {
	var elo int
	err := s.pool.QueryRow(ctx,
		`SELECT matchmaking_elo FROM decks WHERE id = $1`,
		deckID,
	).Scan(&elo)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("deck %s not found", deckID)
	}
	if err != nil {
		return 0, err
	}
	return elo, nil
}

func (s *PostgresStore) UpdateDeckElo(ctx context.Context, deckID string, delta int) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE decks SET matchmaking_elo = GREATEST(matchmaking_elo + $1, 100), matches_played = matches_played + 1 WHERE id = $2`,
		delta, deckID,
	)
	return err
}

// ApplyAction performs an atomic read-validate-append for a game action.
// Uses a database transaction to ensure atomicity.
func (s *PostgresStore) ApplyAction(
	ctx context.Context,
	gameID string,
	action game.UserAction,
) (*game.GameState, []game.Event, error) {
	// Use a transaction for atomicity
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	// Get game metadata
	var g GameMeta
	var ids []string
	var deckJSON []byte
	err = tx.QueryRow(ctx,
		`SELECT id, player_ids, deck_keys, status FROM games WHERE id = $1`, gameID,
	).Scan(&g.ID, &ids, &deckJSON, &g.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, fmt.Errorf("game %s not found", gameID)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("get game: %w", err)
	}
	if len(ids) >= 2 {
		g.PlayerIDs = [2]string{ids[0], ids[1]}
	}
	if len(deckJSON) > 0 {
		_ = json.Unmarshal(deckJSON, &g.DeckKeys)
	}

	// Get current events
	rows, err := tx.Query(ctx,
		`SELECT seq, player, event_type, event_data FROM game_log
		 WHERE game_id = $1 ORDER BY seq`, gameID,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("query events: %w", err)
	}
	defer rows.Close()

	var events []game.Event
	for rows.Next() {
		var seq, player int
		var eventType string
		var raw []byte
		if err := rows.Scan(&seq, &player, &eventType, &raw); err != nil {
			return nil, nil, err
		}
		var e game.Event
		if err := json.Unmarshal(raw, &e); err != nil {
			return nil, nil, fmt.Errorf("unmarshal event: %w", err)
		}
		e.Seq = seq
		events = append(events, e)
	}

	// Replay to get current state. MUST match api/server.go loadState:
	// both parse shuffle_seed as a string. Float64 round-trips lose
	// precision for seeds > 2^53, and (more importantly) if these two
	// paths drift the deck shuffles diverge — the runner sees a
	// game-in-progress while ApplyAction sees game_over, and the runner
	// spins until MaxTurns.
	var initial *game.GameState
	var seed int64
	if len(events) > 0 && events[0].Type == game.EventGameStart {
		if payload, ok := events[0].Payload.(map[string]any); ok {
			if s, ok := payload["shuffle_seed"].(string); ok {
				seed, _ = strconv.ParseInt(s, 10, 64)
			}
		}
	}
	initial = game.NewGameWithDeck(g.DeckKeys, seed)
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

	// Get next seq
	var seq int
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(seq), -1) + 1 FROM game_log WHERE game_id = $1`, gameID,
	).Scan(&seq)
	if err != nil {
		return nil, nil, fmt.Errorf("get seq: %w", err)
	}

	// Append the event
	newEvent.Seq = seq
	payload, err := json.Marshal(newEvent)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal event: %w", err)
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO game_log (game_id, seq, player, event_type, event_data) VALUES ($1, $2, $3, $4, $5)`,
		gameID, seq, newEvent.Player, newEvent.Type, payload,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("insert event: %w", err)
	}

	// Process the new event to get animation events
	animEvents := game.ProcessAll(initial, []game.Event{*newEvent})

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("commit transaction: %w", err)
	}

	return initial, animEvents, nil
}

func hashPassword(pw string) string {
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		// Fallback (shouldn't happen)
		h := uint64(0)
		for _, c := range pw {
			h = h*31 + uint64(c)
		}
		return fmt.Sprintf("%x", h)
	}
	return string(hash)
}

func checkPassword(hash, pw string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw))
	return err == nil
}

func newID(n int) string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := range b {
		idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		b[i] = chars[idx.Int64()]
	}
	return string(b)
}

func newGameID() string {
	return "g-" + newID(6)
}