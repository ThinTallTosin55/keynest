package seed_test

import (
	"context"
	"database/sql"
	"sync"
	"testing"

	"github.com/keynest/backend/internal/seed"
	"github.com/keynest/backend/internal/testdb"
)

type counts struct{ games, products, keys, orders, users int }

func snapshot(t *testing.T, conn *sql.DB) counts {
	t.Helper()
	var c counts
	err := conn.QueryRow(`SELECT (SELECT count(*) FROM games), (SELECT count(*) FROM products),
		(SELECT count(*) FROM keys), (SELECT count(*) FROM orders), (SELECT count(*) FROM users)`).
		Scan(&c.games, &c.products, &c.keys, &c.orders, &c.users)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// A restart calls IfEmpty again. It must change nothing, including data that
// users created after the first seed.
func TestIfEmptyNeverReseeds(t *testing.T) {
	conn := testdb.New(t) // already seeded once
	ctx := context.Background()
	if _, err := conn.Exec(`INSERT INTO users (email, password_hash) VALUES ('buyer@example.com', 'x')`); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, conn)

	// Simulate several instances starting at the same time.
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			seeded, err := seed.IfEmpty(ctx, conn)
			if err != nil || seeded {
				t.Errorf("IfEmpty on a seeded db: seeded=%v err=%v", seeded, err)
			}
		}()
	}
	wg.Wait()

	if after := snapshot(t, conn); after != before {
		t.Errorf("restart changed data: before %+v, after %+v", before, after)
	}
}

// Reset wipes user data and returns the database to the exact fresh state.
func TestResetRestoresFreshState(t *testing.T) {
	conn := testdb.New(t)
	ctx := context.Background()
	fresh := snapshot(t, conn)

	if _, err := conn.Exec(`INSERT INTO users (email, password_hash) VALUES ('buyer@example.com', 'x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`DELETE FROM keys WHERE status = 'available' AND id % 2 = 0`); err != nil {
		t.Fatal(err)
	}
	if err := seed.Reset(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, conn); got != fresh {
		t.Errorf("after reset %+v, want fresh %+v", got, fresh)
	}
}
