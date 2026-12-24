// Package home serves the homepage blocks. Each block has its own endpoint
// and its own query, so the frontend loads them independently and any block
// could later move to its own service (DECISIONS.md #8).
package home

import (
	"database/sql"
	"net/http"

	"github.com/keynest/backend/internal/catalog"
	"github.com/keynest/backend/internal/httpx"
	"github.com/keynest/backend/internal/stock"
)

type Handler struct{ db *sql.DB }

func New(db *sql.DB) *Handler { return &Handler{db: db} }

// bestSellerWindow is how far back "best sellers" looks. 90 days keeps the
// seeded sales history (spread over 60 days) in range for the whole demo.
const bestSellerWindow = "90 days"

// cheapestCTE: per product, the cheapest offer that has a free key right now.
// Homepage cards show this price, exactly like the store, so a card never
// shows a price the product page does not have.
const cheapestCTE = `
WITH free_keys AS (
    SELECT k.offer_id, count(*) AS n FROM keys k WHERE ` + stock.FreeKey + ` GROUP BY k.offer_id
),
best AS (
    SELECT DISTINCT ON (o.product_id) o.product_id, o.price_cents, o.original_price_cents
    FROM offers o JOIN free_keys f ON f.offer_id = o.id
    ORDER BY o.product_id, o.price_cents, o.id
),
seller_counts AS (
    SELECT o.product_id, count(*) AS n FROM offers o JOIN free_keys f ON f.offer_id = o.id GROUP BY o.product_id
)`

// Banner is one slide of the homepage hero.
type Banner struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	CTALabel string `json:"cta_label"`
	Link     string `json:"link"`
	Hue      int    `json:"hue"`
}

// Banners handles GET /api/home/banners: active banners in display order.
func (h *Handler) Banners(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id, title, subtitle, cta_label, link, hue
		FROM banners WHERE active ORDER BY sort_order, id`)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	defer rows.Close()
	out := []Banner{}
	for rows.Next() {
		var b Banner
		if err := rows.Scan(&b.ID, &b.Title, &b.Subtitle, &b.CTALabel, &b.Link, &b.Hue); err != nil {
			httpx.Internal(w, r, err)
			return
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string][]Banner{"banners": out})
}

// Card is a product card plus the number that earned it a place in the block.
type Card struct {
	catalog.ProductCard
	UnitsSold       int `json:"units_sold,omitempty"`
	DiscountPercent int `json:"discount_percent,omitempty"`
}

// BestSellers handles GET /api/home/best-sellers?limit=: the editions that
// sold the most units in paid orders recently, one per game so a single
// popular game cannot fill the row, and only if they can be bought now.
func (h *Handler) BestSellers(w http.ResponseWriter, r *http.Request) {
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	h.cards(w, r, cheapestCTE+`,
		sales AS (
			SELECT oi.product_id, sum(oi.quantity)::int AS n
			FROM order_items oi JOIN orders o ON o.id = oi.order_id
			WHERE o.status = 'paid' AND o.paid_at > now() - interval '`+bestSellerWindow+`'
			GROUP BY oi.product_id
		),
		per_game AS (
			SELECT DISTINCT ON (p.game_id)
			       p.slug, g.title, g.cover_hue, p.platform, p.region, p.activation,
			       b.price_cents, b.original_price_cents, COALESCE(sc.n, 0) AS sellers,
			       s.n AS units, 0 AS pct
			FROM products p
			JOIN games g ON g.id = p.game_id
			JOIN sales s ON s.product_id = p.id
			JOIN best b ON b.product_id = p.id   -- in stock only
			LEFT JOIN seller_counts sc ON sc.product_id = p.id
			ORDER BY p.game_id, s.n DESC, p.id
		)
		SELECT * FROM per_game ORDER BY units DESC, slug LIMIT $1`, limit)
}

// Deals handles GET /api/home/deals?limit=: the biggest discounts, one per
// game. A deal only counts when the discounted offer is also the product's
// cheapest in-stock offer, so the card's price matches the store and the
// product page.
func (h *Handler) Deals(w http.ResponseWriter, r *http.Request) {
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	h.cards(w, r, cheapestCTE+`,
		per_game AS (
			SELECT DISTINCT ON (p.game_id)
			       p.slug, g.title, g.cover_hue, p.platform, p.region, p.activation,
			       b.price_cents, b.original_price_cents, COALESCE(sc.n, 0) AS sellers,
			       0 AS units,
			       round(100 - 100.0 * b.price_cents / b.original_price_cents)::int AS pct
			FROM products p
			JOIN games g ON g.id = p.game_id
			JOIN best b ON b.product_id = p.id
			LEFT JOIN seller_counts sc ON sc.product_id = p.id
			WHERE b.original_price_cents IS NOT NULL
			ORDER BY p.game_id, pct DESC, b.price_cents, p.id
		)
		SELECT * FROM per_game ORDER BY pct DESC, price_cents, slug LIMIT $1`, limit)
}

// cards runs a block query whose columns match Card and writes {"items": [...]}.
func (h *Handler) cards(w http.ResponseWriter, r *http.Request, query string, limit int) {
	rows, err := h.db.QueryContext(r.Context(), query, limit)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	defer rows.Close()
	out := []Card{}
	for rows.Next() {
		var c Card
		if err := rows.Scan(&c.Slug, &c.Title, &c.CoverHue, &c.Platform, &c.Region, &c.Activation,
			&c.PriceCents, &c.OriginalPriceCents, &c.SellerCount, &c.UnitsSold, &c.DiscountPercent); err != nil {
			httpx.Internal(w, r, err)
			return
		}
		c.PlatformLabel = catalog.PlatformLabel(c.Platform)
		c.RegionLabel = catalog.RegionLabel(c.Region)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string][]Card{"items": out})
}

func limitParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, ok := httpx.IntParam(r, "limit", 8)
	if !ok || n < 1 || n > 12 {
		httpx.Fail(w, http.StatusBadRequest, "bad_limit", "limit must be 1 to 12.")
		return 0, false
	}
	return n, true
}
