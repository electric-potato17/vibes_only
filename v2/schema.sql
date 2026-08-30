-- cardgame v2 schema
-- The EVENT LOG IS the game. State is derived by replaying it.
-- Run: psql $DATABASE_URL -f schema.sql

-- ── Players ──────────────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS players (
    id            TEXT PRIMARY KEY,
    username      TEXT UNIQUE NOT NULL,
    password_hash TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ── Decks ────────────────────────────────────────────────────────────────────
-- A deck is a roguelite run: it owns its own currency, card collection, and game history.
-- A player can have X decks. Each deck is independent (no sharing currency/cards yet).

CREATE TABLE IF NOT EXISTS decks (
    id              TEXT PRIMARY KEY,
    player_id       TEXT NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    name            TEXT NOT NULL DEFAULT 'Default',
    enemy           TEXT NOT NULL DEFAULT 'ai',    -- opponent kind this run plays (ai | static | …)
    cards           JSONB NOT NULL DEFAULT '{}',  -- card_key -> count (the deck list for games)
    coins           INT   NOT NULL DEFAULT 0,     -- this deck's currency
    collection      JSONB NOT NULL DEFAULT '{}',  -- card_key -> count (owned cards for this deck)
    matchmaking_elo INT   NOT NULL DEFAULT 1000,  -- for future matchmaking
    matches_played  INT   NOT NULL DEFAULT 0,     -- number of games played with this deck
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Existing databases created before the enemy column existed.
ALTER TABLE decks ADD COLUMN IF NOT EXISTS enemy TEXT NOT NULL DEFAULT 'ai';

-- ── Games ────────────────────────────────────────────────────────────────────
-- Minimal metadata. The actual game state lives in game_log.

CREATE TABLE IF NOT EXISTS games (
    id           TEXT PRIMARY KEY,
    deck_ids     TEXT[] NOT NULL DEFAULT '{}',  -- which two decks are playing
    player_ids   TEXT[] NOT NULL DEFAULT '{}',  -- derived from deck_ids for convenience
    deck_keys    JSONB NOT NULL DEFAULT '[]',   -- initial combined deck for replay
    status       TEXT NOT NULL DEFAULT 'active',  -- waiting | active | finished
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at  TIMESTAMPTZ
);

-- ── Event Log ───────────────────────────────────────────────────────
-- The single source of truth. Every game event is an immutable row.
-- Replay from seq=0 to derive current state.
-- The PK on (game_id, seq) also serves as the replay index.

CREATE TABLE IF NOT EXISTS game_log (
    game_id    TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    seq        INT  NOT NULL,
    player     INT  NOT NULL,           -- 0 or 1 (which player's perspective), -1 for global
    event_type TEXT NOT NULL,           -- "turn_end", "card_played", "score_gained", etc.
    event_data JSONB NOT NULL,          -- full event payload
    PRIMARY KEY (game_id, seq)
);

-- ── Index for faster game lookups ───────────────────────────────────────────
CREATE INDEX IF NOT EXISTS idx_game_log_game_id ON game_log(game_id);
CREATE INDEX IF NOT EXISTS idx_games_deck_ids ON games USING GIN(deck_ids);
CREATE INDEX IF NOT EXISTS idx_decks_player_id ON decks(player_id);