// Command server runs the KeyNest REST API.
//
// On start it connects to Postgres, applies migrations, seeds demo data if the
// catalog is empty, then serves HTTP on $PORT (Render sets PORT for us).
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/keynest/backend/internal/app"
	"github.com/keynest/backend/internal/db"
	"github.com/keynest/backend/internal/seed"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is not set")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Migrate on a short-lived pool, then open a fresh one for serving.
	// Database-level settings from migrations (like the search threshold in
	// 002) only apply to connections opened after they run.
	migConn, err := db.Open(ctx, databaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	if err := db.Migrate(ctx, migConn); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	migConn.Close()

	conn, err := db.Open(ctx, databaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer conn.Close()
	// Render's free tier has no shell, so we seed automatically when the
	// catalog is empty instead of asking someone to run a command.
	if seeded, err := seed.IfEmpty(ctx, conn); err != nil {
		log.Fatalf("seed: %v", err)
	} else if seeded {
		log.Println("seeded demo data")
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           app.Routes(conn),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("listening on :%s", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Println("stopped")
}
