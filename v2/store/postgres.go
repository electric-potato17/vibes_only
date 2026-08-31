package store

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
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
		`INSERT INTO decks (id, player_id, name, cards, coins, collection, matchmaking_elo, contacts, merchant_visits, current_merchant) VALUES ($1, $2, $3, '{}', 0, '{}', 1000, '[]', 0, NULL)`,
		deckID, playerID, name,
	)
	if err != nil {
		return nil, fmt.Errorf("create deck: %w", err)
	}
	return s.GetDeck(ctx, deckID)
}

func (s *PostgresStore) GetDeck(ctx context.Context, deckID string) (*DeckMeta, error) {
	var d DeckMeta
	var cardsRaw, collectionRaw, contactsRaw, merchantRaw []byte
	err := s.pool.QueryRow(ctx,
		`SELECT id, player_id, name, enemy, cards, coins, collection, matchmaking_elo, contacts, merchant_visits, current_merchant, created_at, updated_at FROM decks WHERE id = $1`,
		deckID,
	).Scan(&d.ID, &d.PlayerID, &d.Name, &d.Enemy, &cardsRaw, &d.Coins, &collectionRaw, &d.MatchmakingElo, &contactsRaw, &d.MerchantVisits, &merchantRaw, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("deck %s not found", deckID)
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(cardsRaw, &d.Cards)
	_ = json.Unmarshal(collectionRaw, &d.Collection)
	_ = json.Unmarshal(contactsRaw, &d.Contacts)
	if len(merchantRaw) > 0 {
		_ = json.Unmarshal(merchantRaw, &d.CurrentMerchant)
	}
	return &d, nil
}

func (s *PostgresStore) SetDeckEnemy(ctx context.Context, deckID, enemy string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE decks SET enemy = $1, updated_at = now() WHERE id = $2`,
		enemy, deckID,
	)
	if err != nil {
		return fmt.Errorf("set deck enemy: %w", err)
	}
	return nil
}

func (s *PostgresStore) GetDecksForPlayer(ctx context.Context, playerID string) ([]*DeckMeta, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, player_id, name, enemy, cards, coins, collection, matchmaking_elo, contacts, merchant_visits, current_merchant, created_at, updated_at FROM decks WHERE player_id = $1`,
		playerID,
	)
	if err != nil {
		return nil, fmt.Errorf("query decks: %w", err)
	}
	defer rows.Close()

	var out []*DeckMeta
	for rows.Next() {
		var d DeckMeta
		var cardsRaw, collectionRaw, contactsRaw, merchantRaw []byte
		if err := rows.Scan(&d.ID, &d.PlayerID, &d.Name, &d.Enemy, &cardsRaw, &d.Coins, &collectionRaw, &d.MatchmakingElo, &contactsRaw, &d.MerchantVisits, &merchantRaw, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(cardsRaw, &d.Cards)
		_ = json.Unmarshal(collectionRaw, &d.Collection)
		_ = json.Unmarshal(contactsRaw, &d.Contacts)
		if len(merchantRaw) > 0 {
			_ = json.Unmarshal(merchantRaw, &d.CurrentMerchant)
		}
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
				'{`+key+`}',
				COALESCE((collection->>`+key+`)::int, 0) + 1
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
// Uses game.SimpleHash for consistency across implementations.
func simpleHash(deckID, packType string, index int) int {
	return int(game.SimpleHash(deckID, packType, fmt.Sprintf("%d", index)))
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
				'{`+cardKey+`}',
				(collection->>`+cardKey+`)::int - 1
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

// ApplyAction performs an atomic read-validate-append for a game event.
// Uses a database transaction to ensure atomicity.
func (s *PostgresStore) ApplyAction(
	ctx context.Context,
	gameID string,
	ev game.Event,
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
	deckKeys := game.DeckFromStart(events, g.DeckKeys)
	if len(deckKeys) > 0 {
		initial = game.NewGameWithDeck(deckKeys, seed)
	} else {
		initial = game.NewGame()
	}
	game.ProcessAll(initial, events)

	// Validate the event
	if err := game.ValidateEvent(initial, ev); err != nil {
		return nil, nil, err
	}

	// Set seq on event
	// Get next seq
	var seq int
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(seq), -1) + 1 FROM game_log WHERE game_id = $1`, gameID,
	).Scan(&seq)
	if err != nil {
		return nil, nil, fmt.Errorf("get seq: %w", err)
	}

	// Append the event
	ev.Seq = seq
	payload, err := json.Marshal(ev)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal event: %w", err)
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO game_log (game_id, seq, player, event_type, event_data) VALUES ($1, $2, $3, $4, $5)`,
		gameID, seq, ev.Player, ev.Type, payload,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("insert event: %w", err)
	}

	// Process the new event to get animation events
	animEvents := game.ProcessAll(initial, []game.Event{ev})

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("commit transaction: %w", err)
	}

	return initial, animEvents, nil
}

// ApplyTurn performs an atomic read-validate-append for a complete turn action.
func (s *PostgresStore) ApplyTurn(
	ctx context.Context,
	gameID string,
	player int,
	exec game.TurnExecution,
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
		var seq, playerIdx int
		var eventType string
		var raw []byte
		if err := rows.Scan(&seq, &playerIdx, &eventType, &raw); err != nil {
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
	deckKeys := game.DeckFromStart(events, g.DeckKeys)
	if len(deckKeys) > 0 {
		initial = game.NewGameWithDeck(deckKeys, seed)
	} else {
		initial = game.NewGame()
	}
	game.ProcessAll(initial, events)

	// Validate the turn execution
	if err := game.ValidateTurn(initial, exec); err != nil {
		return nil, nil, err
	}

	// Build the turn action event
	turnEv := game.Event{
		Type:    game.EventTurnAction,
		Player:  player,
		Detail:  "turn_action",
		Payload: game.TurnActionPayload{
			Partition: exec.Partition,
			ExecOrder: exec.ExecOrder,
		},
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
	turnEv.Seq = seq
	payload, err := json.Marshal(turnEv)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal event: %w", err)
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO game_log (game_id, seq, player, event_type, event_data) VALUES ($1, $2, $3, $4, $5)`,
		gameID, seq, player, turnEv.Type, payload,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("insert event: %w", err)
	}

	// Process the turn
	animEvents := game.ProcessTurn(initial, exec)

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

// ─── Service Executions (Postgres) ──────────────────────────────────────────────

func (s *PostgresStore) executeBuyCardPostgres(ctx context.Context, tx pgx.Tx, deckID string, cost int, rng *game.XorShift64) *ServiceResult {
	units := []string{"farmer", "knight", "red_ally", "salvager", "gardener", "veteran", "coach", "farmer_lord", "modifier_magnet"}
	card := units[rng.IntN(len(units))]

	_, err := tx.Exec(ctx,
		`UPDATE decks SET collection = jsonb_set(
			COALESCE(collection, '{}'),
			'{`+card+`}',
			COALESCE((collection->>`+card+`)::int, 0) + 1
		) WHERE id = $1`,
		deckID,
	)
	if err != nil {
		return &ServiceResult{Success: false, Message: err.Error()}
	}

	return &ServiceResult{
		Success:     true,
		Message:     fmt.Sprintf("Purchased %s for %d💰", card, cost),
		CoinsChange: -cost,
		CardsGained: []string{card},
	}
}

func (s *PostgresStore) executeSellFromDeckPostgres(ctx context.Context, tx pgx.Tx, deckID string, cost int, rng *game.XorShift64) *ServiceResult {
	var cardsRaw []byte
	err := tx.QueryRow(ctx, `SELECT cards FROM decks WHERE id = $1`, deckID).Scan(&cardsRaw)
	if err != nil {
		return &ServiceResult{Success: false, Message: err.Error()}
	}
	var deck map[string]int
	_ = json.Unmarshal(cardsRaw, &deck)

	deckKeys := make([]string, 0)
	for k, v := range deck {
		for i := 0; i < v; i++ {
			deckKeys = append(deckKeys, k)
		}
	}

	if len(deckKeys) == 0 {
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
	newDeckJSON, _ := json.Marshal(newDeck)

	_, err = tx.Exec(ctx,
		`UPDATE decks SET cards = $1, coins = coins + $2 WHERE id = $3`,
		newDeckJSON, sellValue-cost, deckID,
	)
	if err != nil {
		return &ServiceResult{Success: false, Message: err.Error()}
	}

	return &ServiceResult{
		Success:     true,
		Message:     fmt.Sprintf("Drew %d, sold %s for %d💰 (paid %d💰)", drawCount, soldCard, sellValue, cost),
		CoinsChange: sellValue - cost,
		CardSold:    soldCard,
		CardsGained: drawn[1:],
	}
}

func (s *PostgresStore) executeBlessCardPostgres(ctx context.Context, tx pgx.Tx, deckID string, cost int, blessPool []string, rng *game.XorShift64) *ServiceResult {
	var collectionRaw []byte
	err := tx.QueryRow(ctx, `SELECT collection FROM decks WHERE id = $1`, deckID).Scan(&collectionRaw)
	if err != nil {
		return &ServiceResult{Success: false, Message: err.Error()}
	}
	var collection map[string]int
	_ = json.Unmarshal(collectionRaw, &collection)

	if len(collection) == 0 {
		return &ServiceResult{Success: false, Message: "No cards to bless, cost refunded", CoinsChange: 0}
	}

	var cards []string
	for k, v := range collection {
		for i := 0; i < v; i++ {
			cards = append(cards, k)
		}
	}
	if len(cards) == 0 {
		return &ServiceResult{Success: false, Message: "No cards to bless, cost refunded", CoinsChange: 0}
	}

	target := cards[rng.IntN(len(cards))]
	modifier := blessPool[rng.IntN(len(blessPool))]

	collection[target]--
	if collection[target] <= 0 {
		delete(collection, target)
	}
	collection[modifier]++

	collectionJSON, _ := json.Marshal(collection)
	_, err = tx.Exec(ctx,
		`UPDATE decks SET collection = $1 WHERE id = $2`,
		collectionJSON, deckID,
	)
	if err != nil {
		return &ServiceResult{Success: false, Message: err.Error()}
	}

	return &ServiceResult{
		Success:      true,
		Message:      fmt.Sprintf("Blessed %s with %s!", target, modifier),
		CoinsChange:  -cost,
		CardBlessed:  target,
		ModifierUsed: modifier,
	}
}

func (s *PostgresStore) executeBuyRarePostgres(ctx context.Context, tx pgx.Tx, deckID string, cost int, rng *game.XorShift64) *ServiceResult {
	rares := []string{"gardener", "veteran", "farmer_lord", "salvager", "red_ally", "coach", "modifier_magnet"}
	card := rares[rng.IntN(len(rares))]

	_, err := tx.Exec(ctx,
		`UPDATE decks SET collection = jsonb_set(
			COALESCE(collection, '{}'),
			'{`+card+`}',
			COALESCE((collection->>`+card+`)::int, 0) + 1
		) WHERE id = $1`,
		deckID,
	)
	if err != nil {
		return &ServiceResult{Success: false, Message: err.Error()}
	}

	return &ServiceResult{
		Success:     true,
		Message:     fmt.Sprintf("Purchased rare %s for %d💰", card, cost),
		CoinsChange: -cost,
		CardsGained: []string{card},
	}
}

func (s *PostgresStore) executeBuyModifierPostgres(ctx context.Context, tx pgx.Tx, deckID string, cost int, rng *game.XorShift64) *ServiceResult {
	mods := []string{"mod_plus1", "mod_delete", "mod_copy", "mod_reroll"}
	card := mods[rng.IntN(len(mods))]

	_, err := tx.Exec(ctx,
		`UPDATE decks SET collection = jsonb_set(
			COALESCE(collection, '{}'),
			'{`+card+`}',
			COALESCE((collection->>`+card+`)::int, 0) + 1
		) WHERE id = $1`,
		deckID,
	)
	if err != nil {
		return &ServiceResult{Success: false, Message: err.Error()}
	}

	return &ServiceResult{
		Success:     true,
		Message:     fmt.Sprintf("Purchased modifier %s for %d💰", card, cost),
		CoinsChange: -cost,
		CardsGained: []string{card},
	}
}

func (s *PostgresStore) executeBuyMysteryPostgres(ctx context.Context, tx pgx.Tx, deckID string, cost int, rng *game.XorShift64) *ServiceResult {
	allCards := []string{"farmer", "knight", "red_ally", "salvager", "gardener", "veteran", "coach", "farmer_lord", "modifier_magnet", "mod_plus1", "mod_delete", "mod_copy", "mod_reroll"}
	card := allCards[rng.IntN(len(allCards))]

	_, err := tx.Exec(ctx,
		`UPDATE decks SET collection = jsonb_set(
			COALESCE(collection, '{}'),
			'{`+card+`}',
			COALESCE((collection->>`+card+`)::int, 0) + 1
		) WHERE id = $1`,
		deckID,
	)
	if err != nil {
		return &ServiceResult{Success: false, Message: err.Error()}
	}

	return &ServiceResult{
		Success:     true,
		Message:     fmt.Sprintf("Mystery card: %s for %d💰", card, cost),
		CoinsChange: -cost,
		CardsGained: []string{card},
	}
}

func (s *PostgresStore) executeBuyPackPostgres(ctx context.Context, tx pgx.Tx, deckID string, cost int, packType string, rng *game.XorShift64) *ServiceResult {
	var pack *PackInfo
	for i := range packCatalog {
		if packCatalog[i].Type == packType {
			pack = &packCatalog[i]
			break
		}
	}
	if pack == nil {
		return &ServiceResult{Success: false, Message: "Unknown pack type: " + packType}
	}

	obtained := make([]string, pack.CardCount)
	for i := 0; i < pack.CardCount; i++ {
		idx := rng.IntN(len(pack.Pool))
		obtained[i] = pack.Pool[idx]
	}

	for _, key := range obtained {
		_, err := tx.Exec(ctx,
			`UPDATE decks SET collection = jsonb_set(
				COALESCE(collection, '{}'),
				'{`+key+`}',
				COALESCE((collection->>`+key+`)::int, 0) + 1
			) WHERE id = $1`,
			deckID,
		)
		if err != nil {
			return &ServiceResult{Success: false, Message: err.Error()}
		}
	}

	return &ServiceResult{
		Success:     true,
		Message:     fmt.Sprintf("Opened %s pack: %d cards", packType, len(obtained)),
		CoinsChange: -cost,
		CardsGained: obtained,
	}
}

// ─── Street Merchant ────────────────────────────────────────────────────────────

func (s *PostgresStore) GetMerchantVisit(ctx context.Context, deckID string) (*MerchantVisit, error) {
	// Get deck to access contacts and merchant_visits
	d, err := s.GetDeck(ctx, deckID)
	if err != nil {
		return nil, err
	}

	// Generate deterministic seed: hash of deckID + visit counter
	visitSeed := game.SimpleHash(deckID, fmt.Sprintf("%d", d.MerchantVisits))

	// Increment visit counter in DB
	_, err = s.pool.Exec(ctx,
		`UPDATE decks SET merchant_visits = merchant_visits + 1 WHERE id = $1`,
		deckID,
	)
	if err != nil {
		return nil, fmt.Errorf("increment merchant_visits: %w", err)
	}

	// Build weights with contact modifiers
	weights := map[MerchantType]float64{
		MerchantPeddler:   0.30,
		MerchantScavenger: 0.15,
		MerchantBlesser:   0.15,
		MerchantFence:     0.15,
		MerchantCurio:     0.15,
		MerchantGambler:   0.10,
	}

	for _, c := range d.Contacts {
		switch c {
		case "contact_fence":
			weights[MerchantFence] *= 2.0
		case "contact_blesser":
			weights[MerchantBlesser] *= 2.0
		case "contact_scavenger":
			weights[MerchantScavenger] *= 2.0
		}
	}

	// Roll merchant type using deterministic RNG
	rng := game.NewXorShift64(visitSeed)
	merchantType := rollMerchantType(weights, rng)

	// Pick name and dialogue
	name := merchantNames[merchantType][rng.IntN(len(merchantNames[merchantType]))]
	dialogue := merchantDialogues[merchantType][rng.IntN(len(merchantDialogues[merchantType]))]

	// Generate services
	services := generateServices(merchantType, d.Contacts, rng)

	// Apply extra_service contact
	hasExtra := false
	for _, c := range d.Contacts {
		if c == "extra_service" {
			hasExtra = true
			break
		}
	}
	if hasExtra && len(services) < 4 {
		services = append(services, generateServices(merchantType, d.Contacts, rng)...)
	}

	visit := &MerchantVisit{
		DeckID:   deckID,
		Type:     merchantType,
		Name:     name,
		Dialogue: dialogue,
		Services: services,
		Seed:     visitSeed,
	}

	// Store current visit on deck
	visitJSON, _ := json.Marshal(visit)
	_, err = s.pool.Exec(ctx,
		`UPDATE decks SET current_merchant = $1 WHERE id = $2`,
		visitJSON, deckID,
	)
	if err != nil {
		return nil, fmt.Errorf("store current_merchant: %w", err)
	}

	return visit, nil
}

func (s *PostgresStore) ExecuteMerchantService(ctx context.Context, deckID string, serviceIndex int) (*MerchantVisit, *ServiceResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	// Get deck with current merchant
	var d DeckMeta
	var contactsRaw, merchantRaw []byte
	err = tx.QueryRow(ctx,
		`SELECT id, coins, contacts, current_merchant FROM decks WHERE id = $1`,
		deckID,
	).Scan(&d.ID, &d.Coins, &contactsRaw, &merchantRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, fmt.Errorf("deck %s not found", deckID)
	}
	if err != nil {
		return nil, nil, err
	}
	_ = json.Unmarshal(contactsRaw, &d.Contacts)
	if len(merchantRaw) > 0 {
		_ = json.Unmarshal(merchantRaw, &d.CurrentMerchant)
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
	if d.Coins < cost {
		return visit, &ServiceResult{
			Success: false,
			Message: fmt.Sprintf("Not enough coins: need %d, have %d", cost, d.Coins),
		}, nil
	}

	// Execute service
	var result *ServiceResult
	switch service.Type {
	case ServiceBuyCard:
		result = s.executeBuyCardPostgres(ctx, tx, deckID, cost, game.NewXorShift64(visit.Seed+uint64(serviceIndex)))
	case ServiceSellFromDeck:
		result = s.executeSellFromDeckPostgres(ctx, tx, deckID, cost, game.NewXorShift64(visit.Seed+uint64(serviceIndex)))
	case ServiceBlessCard:
		result = s.executeBlessCardPostgres(ctx, tx, deckID, cost, service.BlessPool, game.NewXorShift64(visit.Seed+uint64(serviceIndex)))
	case ServiceBuyRare:
		result = s.executeBuyRarePostgres(ctx, tx, deckID, cost, game.NewXorShift64(visit.Seed+uint64(serviceIndex)))
	case ServiceBuyModifier:
		result = s.executeBuyModifierPostgres(ctx, tx, deckID, cost, game.NewXorShift64(visit.Seed+uint64(serviceIndex)))
	case ServiceBuyMystery:
		result = s.executeBuyMysteryPostgres(ctx, tx, deckID, cost, game.NewXorShift64(visit.Seed+uint64(serviceIndex)))
	case ServiceBuyPack:
		result = s.executeBuyPackPostgres(ctx, tx, deckID, cost, service.PackType, game.NewXorShift64(visit.Seed+uint64(serviceIndex)))
	default:
		return visit, &ServiceResult{Success: false, Message: "Unknown service type"}, nil
	}

	// Deduct coins
	_, err = tx.Exec(ctx,
		`UPDATE decks SET coins = coins - $1 WHERE id = $2`,
		cost, deckID,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("deduct coins: %w", err)
	}

	// Consume service slot
	visit.Services = append(visit.Services[:serviceIndex], visit.Services[serviceIndex+1:]...)
	visitJSON, _ := json.Marshal(visit)
	_, err = tx.Exec(ctx,
		`UPDATE decks SET current_merchant = $1 WHERE id = $2`,
		visitJSON, deckID,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("update current_merchant: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("commit transaction: %w", err)
	}

	return visit, result, nil
}

func (s *PostgresStore) GetContacts(ctx context.Context, deckID string) ([]string, error) {
	d, err := s.GetDeck(ctx, deckID)
	if err != nil {
		return nil, err
	}
	if d.Contacts == nil {
		return []string{}, nil
	}
	contacts := make([]string, len(d.Contacts))
	copy(contacts, d.Contacts)
	return contacts, nil
}

func (s *PostgresStore) BuyContact(ctx context.Context, deckID string, contactID string) error {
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

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	// Get deck coins and contacts
	var d DeckMeta
	var contactsRaw []byte
	err = tx.QueryRow(ctx,
		`SELECT coins, contacts FROM decks WHERE id = $1`,
		deckID,
	).Scan(&d.Coins, &contactsRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("deck %s not found", deckID)
	}
	if err != nil {
		return err
	}
	_ = json.Unmarshal(contactsRaw, &d.Contacts)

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

	// Check coins
	if d.Coins < contact.Cost {
		return fmt.Errorf("not enough coins: need %d, have %d", contact.Cost, d.Coins)
	}

	// Deduct coins
	_, err = tx.Exec(ctx,
		`UPDATE decks SET coins = coins - $1 WHERE id = $2`,
		contact.Cost, deckID,
	)
	if err != nil {
		return fmt.Errorf("deduct coins: %w", err)
	}

	// Add contact
	if d.Contacts == nil {
		d.Contacts = []string{}
	}
	d.Contacts = append(d.Contacts, contactID)
	contactsJSON, _ := json.Marshal(d.Contacts)
	_, err = tx.Exec(ctx,
		`UPDATE decks SET contacts = $1 WHERE id = $2`,
		contactsJSON, deckID,
	)
	if err != nil {
		return fmt.Errorf("update contacts: %w", err)
	}

	return tx.Commit(ctx)
}
