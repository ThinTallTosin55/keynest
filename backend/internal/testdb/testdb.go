// Package testdb gives integration tests a fresh, migrated and seeded database.
//
// Set TEST_DATABASE_URL to a Postgres URL whose user may CREATE DATABASE, e.g.
// postgres://postgres@localhost:5432/postgres?sslmode=disable
// Tests that need a database are skipped when it is not set.
package testdb

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/keynest/backend/internal/db"
	"github.com/keynest/backend/internal/seed"
)

// New creates database keynest_test_<random>, migrates and seeds it, and
// drops it when the test finishes.
func New(t *testing.T) *sql.DB {
	t.Helper()
	admin := os.Getenv("TEST_DATABASE_URL")
	if admin == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database test")
	}
	ctx := context.Background()

	buf := make([]byte, 4)
	_, _ = rand.Read(buf)
	name := "keynest_test_" + hex.EncodeToString(buf)

	adminDB, err := db.Open(ctx, admin)
	if err != nil {
		t.Fatalf("open admin db: %v", err)
	}
	// name is generated above from hex digits only, so it is safe in SQL text.
	if _, err := adminDB.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create test db: %v", err)
	}
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		adminDB.Close()
	})

	u, err := url.Parse(admin)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	u.Path = "/" + name
	testURL := u.String()

	// Same order as the server: migrate, then reconnect so database-level
	// settings (the search threshold) apply, then seed.
	mig, err := db.Open(ctx, testURL)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if err := db.Migrate(ctx, mig); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	mig.Close()

	conn, err := db.Open(ctx, testURL)
	if err != nil {
		t.Fatalf("reopen test db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := seed.Run(ctx, conn); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return conn
}
