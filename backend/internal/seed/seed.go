// Package seed fills an empty database with a demo catalog: games, products
// (game x platform x region), sellers, offers, pools of fake keys, homepage
// banners and some past orders so the "best sellers" block has real data.
package seed

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"time"

	"github.com/lib/pq"
)

// seedLockID is a fixed key for pg_advisory_xact_lock, so only one seeder
// (startup or reseed) can run at a time, even across server instances.
const seedLockID = 727275

// IfEmpty seeds only when there are no games yet. It runs on every server
// start, so a Render restart or redeploy never duplicates or resets data.
//
// The emptiness check and the inserts happen in one transaction under an
// advisory lock. Without the lock, two instances starting together (Render
// starts the new instance before stopping the old one during a deploy) could
// both see an empty table and both try to seed.
func IfEmpty(ctx context.Context, conn *sql.DB) (bool, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, seedLockID); err != nil {
		return false, err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM games`).Scan(&n); err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil // already seeded: do nothing
	}
	if err := insertAll(ctx, tx); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// Reset deletes ALL data (catalog, keys, orders, users, sessions) and seeds a
// fresh catalog, in one transaction. Only the reseed command calls it; the
// server never does.
func Reset(ctx context.Context, conn *sql.DB) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, seedLockID); err != nil {
		return err
	}
	// RESTART IDENTITY resets ids, so a reseeded database matches a fresh one.
	if _, err := tx.ExecContext(ctx, `TRUNCATE keys, order_items, orders, offers, products, games,
		sellers, banners, sessions, users RESTART IDENTITY CASCADE`); err != nil {
		return err
	}
	if err := insertAll(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// insertAll inserts every piece of demo data inside the caller's transaction,
// so either everything is seeded or nothing is.
func insertAll(ctx context.Context, tx *sql.Tx) error {
	// Fixed seed: every fresh database gets identical data, so bugs are reproducible.
	rng := rand.New(rand.NewPCG(42, 2026))

	sellerIDs, err := insertSellers(ctx, tx)
	if err != nil {
		return fmt.Errorf("sellers: %w", err)
	}

	var productIDs []int64
	popularity := map[int64]int{} // product id -> weight for the fake sales history
	for _, g := range games {
		gameID, err := insertGame(ctx, tx, rng, g)
		if err != nil {
			return fmt.Errorf("game %q: %w", g.Title, err)
		}
		weight := 1 + rng.IntN(10)
		for _, platform := range g.Platforms {
			for _, region := range pickRegions(rng) {
				pid, err := insertProduct(ctx, tx, gameID, g, platform, region)
				if err != nil {
					return fmt.Errorf("product %q %s %s: %w", g.Title, platform, region, err)
				}
				productIDs = append(productIDs, pid)
				popularity[pid] = weight
				if err := insertOffers(ctx, tx, rng, pid, g.MSRP, sellerIDs); err != nil {
					return fmt.Errorf("offers for %q: %w", g.Title, err)
				}
			}
		}
	}

	if err := insertBanners(ctx, tx); err != nil {
		return fmt.Errorf("banners: %w", err)
	}
	if err := insertSalesHistory(ctx, tx, rng, productIDs, popularity); err != nil {
		return fmt.Errorf("sales history: %w", err)
	}
	return nil
}

func insertSellers(ctx context.Context, tx *sql.Tx) ([]int64, error) {
	ids := make([]int64, 0, len(sellers))
	for _, s := range sellers {
		var id int64
		if err := tx.QueryRowContext(ctx,
			`INSERT INTO sellers (name, rating) VALUES ($1, $2) RETURNING id`, s.Name, s.Rating).Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func insertGame(ctx context.Context, tx *sql.Tx, rng *rand.Rand, g gameSeed) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO games (slug, title, description, genre, publisher, release_date, cover_hue)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		slugify(g.Title), g.Title, g.Desc, g.Genre, g.Publisher, g.Release, rng.IntN(360)).Scan(&id)
	return id, err
}

// pickRegions gives each platform edition one or two regions. Most editions
// include GLOBAL, like on real key marketplaces.
func pickRegions(rng *rand.Rand) []string {
	first := "global"
	if rng.Float64() < 0.3 {
		first = regions[1+rng.IntN(len(regions)-1)]
	}
	out := []string{first}
	if rng.Float64() < 0.35 {
		second := regions[rng.IntN(len(regions))]
		if second != first {
			out = append(out, second)
		}
	}
	return out
}

func insertProduct(ctx context.Context, tx *sql.Tx, gameID int64, g gameSeed, platform, region string) (int64, error) {
	slug := fmt.Sprintf("%s-%s-%s", slugify(g.Title), platform, strings.ReplaceAll(region, "_", "-"))
	var id int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO products (game_id, slug, platform, region, activation)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		gameID, slug, platform, region, activationFor(platform, g.Publisher)).Scan(&id)
	return id, err
}

// insertOffers gives a product 2 to 4 sellers at different prices, each with
// a pool of fake keys. A few offers start with no keys to show "sold out".
func insertOffers(ctx context.Context, tx *sql.Tx, rng *rand.Rand, productID int64, msrp int, sellerIDs []int64) error {
	order := rng.Perm(len(sellerIDs))
	count := 2 + rng.IntN(3)
	for _, idx := range order[:count] {
		// Sellers undercut the list price by 5% to 55%.
		price := msrp * (45 + rng.IntN(51)) / 100
		var original sql.NullInt64
		if rng.Float64() < 0.35 && price < msrp {
			original = sql.NullInt64{Int64: int64(msrp), Valid: true}
		}
		var offerID int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO offers (product_id, seller_id, price_cents, original_price_cents)
			VALUES ($1, $2, $3, $4) RETURNING id`,
			productID, sellerIDs[idx], price, original).Scan(&offerID); err != nil {
			return err
		}

		nKeys := 2 + rng.IntN(11)
		if rng.Float64() < 0.07 {
			nKeys = 0
		}
		if nKeys == 0 {
			continue
		}
		offerIDs := make([]int64, nKeys)
		codes := make([]string, nKeys)
		for i := range codes {
			offerIDs[i] = offerID
			codes[i] = fakeKey(rng)
		}
		// One round trip per offer: unnest turns two arrays into rows.
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO keys (offer_id, code) SELECT * FROM unnest($1::bigint[], $2::text[])`,
			pq.Array(offerIDs), pq.Array(codes)); err != nil {
			return err
		}
	}
	return nil
}

func insertBanners(ctx context.Context, tx *sql.Tx) error {
	for i, b := range banners {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO banners (title, subtitle, cta_label, link, hue, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			b.Title, b.Subtitle, b.CTA, b.Link, b.Hue, i); err != nil {
			return err
		}
	}
	return nil
}

// insertSalesHistory creates paid orders from a locked "sales history" account
// over the last 60 days. Best sellers is then computed from real orders, the
// same way it will be for orders placed through checkout.
func insertSalesHistory(ctx context.Context, tx *sql.Tx, rng *rand.Rand, productIDs []int64, weight map[int64]int) error {
	var userID int64
	// "!" can never match a PBKDF2 hash, so nobody can sign in as this user.
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO users (email, password_hash) VALUES ('sales-history@keynest.invalid', '!') RETURNING id`).Scan(&userID); err != nil {
		return err
	}

	// Weighted pool: popular games appear more often.
	var pool []int64
	for _, pid := range productIDs {
		for range weight[pid] {
			pool = append(pool, pid)
		}
	}

	now := time.Now()
	for i := range 120 {
		productID := pool[rng.IntN(len(pool))]
		qty := 1
		if rng.Float64() < 0.2 {
			qty = 2
		}
		paidAt := now.Add(-time.Duration(rng.IntN(60*24)) * time.Hour)

		// Cheapest offer that still has enough keys, with snapshot details.
		var offerID int64
		var price int
		var title, platform, region, sellerName string
		err := tx.QueryRowContext(ctx, `
			SELECT o.id, o.price_cents, g.title, p.platform, p.region, s.name
			FROM offers o
			JOIN products p ON p.id = o.product_id
			JOIN games g ON g.id = p.game_id
			JOIN sellers s ON s.id = o.seller_id
			WHERE o.product_id = $1
			  AND (SELECT count(*) FROM keys k WHERE k.offer_id = o.id AND k.status = 'available') >= $2
			ORDER BY o.price_cents
			LIMIT 1`, productID, qty).Scan(&offerID, &price, &title, &platform, &region, &sellerName)
		if err == sql.ErrNoRows {
			continue // sold out: skip this sale
		}
		if err != nil {
			return err
		}

		var orderID, itemID int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO orders (user_id, status, total_cents, idempotency_key, expires_at, paid_at, created_at)
			VALUES ($1, 'paid', $2, $3, $4, $4, $4) RETURNING id`,
			userID, price*qty, fmt.Sprintf("seed-%d", i), paidAt).Scan(&orderID); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO order_items (order_id, offer_id, product_id, quantity, unit_price_cents, title, platform, region, seller_name)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
			orderID, offerID, productID, qty, price, title, platform, region, sellerName).Scan(&itemID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE keys SET status = 'sold', order_item_id = $1
			WHERE id IN (SELECT id FROM keys WHERE offer_id = $2 AND status = 'available' ORDER BY id LIMIT $3)`,
			itemID, offerID, qty); err != nil {
			return err
		}
	}
	return nil
}

const keyAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O or 1/I to avoid confusion

// fakeKey returns a code like "KN7QX-4HT2M-PW9LA". Clearly fake, but shaped like a real one.
func fakeKey(rng *rand.Rand) string {
	var b strings.Builder
	for group := range 3 {
		if group > 0 {
			b.WriteByte('-')
		}
		for range 5 {
			b.WriteByte(keyAlphabet[rng.IntN(len(keyAlphabet))])
		}
	}
	return b.String()
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "'", ""))
	return strings.Trim(nonAlnum.ReplaceAllString(s, "-"), "-")
}
