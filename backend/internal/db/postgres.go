package db

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool creates a pgx connection pool from the given DSN.
// Uses per-spec connection pooling (not single connection).
func NewPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse postgres DSN: %w", err)
	}

	// Pool sizing tuned for home server with ~8GB RAM
	config.MaxConns = 20
	config.MinConns = 2

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create postgres pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	slog.Info("PostgreSQL connected", "max_conns", config.MaxConns)
	return pool, nil
}

// RunMigrations executes the initial schema SQL.
func RunMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	slog.Info("Running database migrations...")

	_, err := pool.Exec(ctx, schema)
	if err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}

	slog.Info("Migrations complete")
	return nil
}

// schema is the complete initial database schema.
// Uses IF NOT EXISTS so it's safe to run on every startup.
const schema = `
-- Enable UUID generation
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- Users
CREATE TABLE IF NOT EXISTS users (
	id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	firebase_uid     VARCHAR(128) UNIQUE NOT NULL,
	phone            VARCHAR(20),
	preferred_language VARCHAR(10) DEFAULT 'en',
	created_at       TIMESTAMPTZ DEFAULT NOW()
);

-- Sessions (chat conversations)
CREATE TABLE IF NOT EXISTS sessions (
	id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	user_id     UUID REFERENCES users(id) ON DELETE CASCADE,
	created_at  TIMESTAMPTZ DEFAULT NOW(),
	last_active TIMESTAMPTZ DEFAULT NOW()
);

-- Messages
CREATE TABLE IF NOT EXISTS messages (
	id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	session_id  UUID REFERENCES sessions(id) ON DELETE CASCADE,
	role        VARCHAR(10) NOT NULL CHECK (role IN ('user', 'assistant')),
	content     TEXT NOT NULL,
	verse_id    VARCHAR(50),   -- e.g. "gita-2-47"
	audio_url   TEXT,          -- R2 URL for TTS audio
	created_at  TIMESTAMPTZ DEFAULT NOW()
);

-- Saved Verses
CREATE TABLE IF NOT EXISTS saved_verses (
	id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	user_id    UUID REFERENCES users(id) ON DELETE CASCADE,
	verse_id   VARCHAR(50) NOT NULL,
	notes      TEXT,
	created_at TIMESTAMPTZ DEFAULT NOW(),
	UNIQUE(user_id, verse_id)
);

-- Indexes for common queries
CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_messages_session_id ON messages(session_id);
CREATE INDEX IF NOT EXISTS idx_messages_created_at ON messages(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_saved_verses_user_id ON saved_verses(user_id);
`
