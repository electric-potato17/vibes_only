-- cardgame v2 schema
-- The action log IS the game. State is derived by replaying it.
-- Run: psql $DATABASE_URL -f schema.sql

-- ── Players ──────────────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS players (
    id            TEXT PRIMARY KEY,
    username      TEXT UNIQUE NOT NULL,
    password_hash TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ── Decks ────────────────────────────────────────────────────────────────────
-- A player's deck is a JSONB map of card_key → count.
-- Example: {"farmer": 5, "knight": 5, "wizard": 3}

CREATE TABLE IF NOT EXISTS decks (
    player_id  TEXT PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
    cards      JSONB NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ── Games ────────────────────────────────────────────────────────────────────
-- Minimal metadata. The actual game state lives in game_log.

CREATE TABLE IF NOT EXISTS games (
    id           TEXT PRIMARY KEY,
    player_ids   TEXT[] NOT NULL DEFAULT '{}',
    status       TEXT NOT NULL DEFAULT 'waiting',  -- waiting | active | finished
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at  TIMESTAMPTZ
);

-- ── Action Log ───────────────────────────────────────────────────────────────
-- The single source of truth. Every game action is an immutable row.
-- Replay from seq=0 to derive current state.

CREATE TABLE IF NOT EXISTS game_log (
    game_id   TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    seq       INT  NOT NULL,
    player    INT  NOT NULL,           -- 0 or 1 (which player acted)
    action    JSONB NOT NULL,          -- { "type": "play_card", "card_index": 2, ... }
    PRIMARY KEY (game_id, seq)
);

-- Index for replay queries
CREATE INDEX IF NOT EXISTS game_log_replay ON game_log(game_id, seq);