// Package db opens the Postgres connection and applies SQL migrations.
package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	_ "github.com/lib/pq" // registers the "postgres" driver
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Open connects to Postgres and checks the connection.
func Open(ctx context.Context, databaseURL string) (*sql.DB, error) {
	dsn, err := cleanURL(databaseURL)
	if err != nil {
		return nil, err
	}
	conn, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	// Neon's free tier allows a limited number of connections; a small pool is plenty.
	conn.SetMaxOpenConns(10)
	conn.SetMaxIdleConns(5)
	conn.SetConnMaxIdleTime(5 * time.Minute)

	// Neon suspends idle databases, so the first connection can take a few seconds.
	pingCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := conn.PingContext(pingCtx); err != nil {
		conn.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return conn, nil
}

// errBadURL never includes the URL or the parser's message: url.Parse quotes
// the whole input in its error (password included), and even its inner detail
// can echo part of the password, e.g. `invalid URL escape "%zz"`. Logs on
// Render are visible to anyone with dashboard access, so we say only what to check.
var errBadURL = errors.New("DATABASE_URL is not a valid postgres:// URL (value not shown because it contains the password). " +
	"Copy it again from Neon; special characters in the password must be percent-encoded")

// cleanURL removes connection parameters lib/pq does not understand.
// Neon adds channel_binding=require; lib/pq would forward it to the server as an
// unknown setting and fail. The connection is still TLS (sslmode=require) with
// SCRAM password auth, so dropping it does not remove encryption or auth.
func cleanURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" {
		return "", errBadURL
	}
	q := u.Query()
	q.Del("channel_binding")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// Migrate applies every migrations/*.sql file that has not run yet, in name
// order, each inside its own transaction. An advisory lock stops two server
// instances from migrating at the same time.
func Migrate(ctx context.Context, conn *sql.DB) error {
	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil {
		return err
	}

	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		if err := applyOne(ctx, conn, name); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

func applyOne(ctx context.Context, conn *sql.DB, name string) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Transaction-level advisory lock, released automatically on commit/rollback.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(727274)`); err != nil {
		return err
	}
	var done bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, name).Scan(&done); err != nil {
		return err
	}
	if done {
		return nil
	}
	body, err := migrationFiles.ReadFile("migrations/" + name)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, string(body)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
		return err
	}
	return tx.Commit()
}
