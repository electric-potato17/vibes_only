package store

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"time"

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

// ── Players ──────────────────────────────────────────────────────────────────

func (s *PostgresStore) GetOrCreatePlayer(username, password string) (*Player, error) {
	ctx := context.Background()
	hash := hashPassword(password)

	var p Player
	err := s.pool.QueryRow(ctx,
		`SELECT id, username, password_hash FROM players WHERE username = $1`,
		username,
	).Scan(&p.ID, &p.Username, &p.PasswordHash)

	if err == nil {
		if p.PasswordHash != hash {
			return nil, ErrWrongPassword
		}
		return &p, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	// Create new player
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

func (s *PostgresStore) GetPlayer(playerID string) (*Player, error) {
	ctx := context.Background()
	var p Player
	err := s.pool.QueryRow(ctx,
		`SELECT id, username, password_hash FROM players WHERE id = $1`,
		playerID,
	).Scan(&p.ID, &p.Username, &p.PasswordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("player %s not found", playerID)
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ── Decks ────────────────────────────────────────────────────────────────────

func (s *PostgresStore) GetDeck(playerID string) (Deck, error) {
	ctx := context.Background()
	var raw []byte
	err := s.pool.QueryRow(ctx,
		`SELECT cards FROM decks WHERE player_id = $1`, playerID,
	).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return Deck{}, nil
	}
	if err != nil {
		return nil, err
	}
	var deck Deck
	return deck, json.Unmarshal(raw, &deck)
}

func (s *PostgresStore) SaveDeck(playerID string, deck Deck) error {
	ctx := context.Background()
	raw, err := json.Marshal(deck)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx,
		`INSERT INTO decks (player_id, cards, updated_at) VALUES ($1, $2, now())
		 ON CONFLICT (player_id) DO UPDATE SET cards = $2, updated_at = now()`,
		playerID, raw,
	)
	return err
}

// ── Games ────────────────────────────────────────────────────────────────────

func (s *PostgresStore) CreateGame(ctx context.Context, playerIDs [2]string) (string, error) {
	gid := newGameID()

	_, err := s.pool.Exec(ctx,
		`INSERT INTO games (id, player_ids, status) VALUES ($1, $2, 'active')`,
		gid, []string{playerIDs[0], playerIDs[1]},
	)
	if err != nil {
		return "", fmt.Errorf("create game: %w", err)
	}
	return gid, nil
}

func (s *PostgresStore) GetGame(ctx context.Context, gameID string) (*GameMeta, error) {
	var g GameMeta
	var ids []string
	err := s.pool.QueryRow(ctx,
		`SELECT id, player_ids, status FROM games WHERE id = $1`, gameID,
	).Scan(&g.ID, &ids, &g.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("game %s not found", gameID)
	}
	if err != nil {
		return nil, err
	}
	if len(ids) >= 2 {
		g.PlayerIDs = [2]string{ids[0], ids[1]}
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

// ── Action Log ───────────────────────────────────────────────────────────────

func (s *PostgresStore) AppendAction(ctx context.Context, gameID string, a game.Action) error {
	// Get next seq
	var seq int
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(MAX(seq), -1) + 1 FROM game_log WHERE game_id = $1`, gameID,
	).Scan(&seq)
	if err != nil {
		return fmt.Errorf("get seq: %w", err)
	}

	payload, err := json.Marshal(a)
	if err != nil {
		return fmt.Errorf("marshal action: %w", err)
	}

	_, err = s.pool.Exec(ctx,
		`INSERT INTO game_log (game_id, seq, player, action) VALUES ($1, $2, $3, $4)`,
		gameID, seq, a.Player, payload,
	)
	return err
}

func (s *PostgresStore) GetActions(ctx context.Context, gameID string) ([]game.Action, error) {
	return s.getActionsFrom(ctx, gameID, 0)
}

func (s *PostgresStore) GetActionsFrom(ctx context.Context, gameID string, since int) ([]game.Action, error) {
	return s.getActionsFrom(ctx, gameID, since)
}

func (s *PostgresStore) getActionsFrom(ctx context.Context, gameID string, since int) ([]game.Action, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT seq, player, action FROM game_log
		 WHERE game_id = $1 AND seq >= $2
		 ORDER BY seq`, gameID, since,
	)
	if err != nil {
		return nil, fmt.Errorf("query actions: %w", err)
	}
	defer rows.Close()

	var actions []game.Action
	for rows.Next() {
		var seq, player int
		var raw []byte
		if err := rows.Scan(&seq, &player, &raw); err != nil {
			return nil, err
		}
		a := game.Action{Seq: seq, Player: player}
		// The action JSON contains Type and Payload
		var envelope struct {
			Type    game.ActionType             `json:"type"`
			Payload map[string]interface{} `json:"payload"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return nil, fmt.Errorf("unmarshal action: %w", err)
		}
		a.Type = envelope.Type
		a.Payload = envelope.Payload
		actions = append(actions, a)
	}
	if actions == nil {
		actions = []game.Action{}
	}
	return actions, rows.Err()
}

// ── Helpers ──────────────────────────────────────────────────────────────────

var ErrWrongPassword = errors.New("wrong password")

func hashPassword(pw string) string {
	// Simple hash for now — TODO: bcrypt
	h := uint64(0)
	for _, c := range pw {
		h = h*31 + uint64(c)
	}
	return fmt.Sprintf("%x", h)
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