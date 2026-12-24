// Command reseed wipes ALL data in the database (catalog, keys, orders, users,
// sessions) and loads a fresh demo catalog. Use it on purpose only, e.g. after
// a demo has sold most keys.
//
//	DATABASE_URL=... go run ./cmd/reseed -yes
//
// Without -yes it only prints what it would do. Render's free tier has no
// shell, so run it from your own machine with the Neon connection string.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"

	"github.com/keynest/backend/internal/db"
	"github.com/keynest/backend/internal/seed"
)

func main() {
	yes := flag.Bool("yes", false, "really delete all data and reseed")
	flag.Parse()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is not set")
	}
	// Show which database will be wiped, without printing the password.
	target := "(unparseable URL)"
	if u, err := url.Parse(databaseURL); err == nil {
		target = u.Host + u.Path
	}

	if !*yes {
		fmt.Printf("This would DELETE ALL DATA in %s (users and orders included) and reseed it.\n", target)
		fmt.Println("Run again with -yes to do it.")
		os.Exit(1)
	}

	ctx := context.Background()
	conn, err := db.Open(ctx, databaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer conn.Close()

	// Migrate first so reseed also works on a brand-new database.
	if err := db.Migrate(ctx, conn); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	if err := seed.Reset(ctx, conn); err != nil {
		log.Fatalf("reseed: %v", err)
	}
	fmt.Printf("Reseeded %s.\n", target)
}
