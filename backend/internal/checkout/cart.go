// Package checkout validates carts, reserves keys, takes (simulated) payment
// and serves order history.
package checkout

import (
	"context"
	"database/sql"
	"net/http"
	"sort"

	"github.com/keynest/backend/internal/catalog"
	"github.com/keynest/backend/internal/httpx"
	"github.com/lib/pq"
)

const (
	maxLines    = 20 // distinct offers per cart
	maxQuantity = 10 // keys per offer per order
)

type Handler struct{ db *sql.DB }

func New(db *sql.DB) *Handler { return &Handler{db: db} }

// CartItem is what the browser keeps in its cart: just an offer and a quantity.
// Prices are never trusted from the client.
type CartItem struct {
	OfferID  int64 `json:"offer_id"`
	Quantity int   `json:"quantity"`
}

type cartRequest struct {
	Items []CartItem `json:"items"`
}

// offerInfo is everything checkout needs to know about one offer.
type offerInfo struct {
	OfferID            int64  `json:"offer_id"`
	ProductID          int64  `json:"-"`
	Slug               string `json:"slug"`
	Title              string `json:"title"`
	CoverHue           int    `json:"cover_hue"`
	Platform           string `json:"platform"`
	Region             string `json:"region"`
	Activation         string `json:"activation"`
	SellerName         string `json:"seller_name"`
	PriceCents         int    `json:"unit_price_cents"`
	OriginalPriceCents *int   `json:"original_price_cents"`
	Stock              int    `json:"stock"`
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// loadOffers fetches offer details and free stock for the given offer ids in
// one query. "Free" uses the same rule as the store and the key picker:
// available, or reserved with an expired reservation.
func loadOffers(ctx context.Context, q queryer, ids []int64) (map[int64]offerInfo, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT o.id, p.id, p.slug, g.title, g.cover_hue, p.platform, p.region, p.activation,
		       s.name, o.price_cents, o.original_price_cents,
		       (SELECT count(*) FROM keys k
		         WHERE k.offer_id = o.id
		           AND (k.status = 'available' OR (k.status = 'reserved' AND k.reserved_until < now())))
		FROM offers o
		JOIN products p ON p.id = o.product_id
		JOIN games g ON g.id = p.game_id
		JOIN sellers s ON s.id = o.seller_id
		WHERE o.id = ANY($1::bigint[])`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]offerInfo{}
	for rows.Next() {
		var o offerInfo
		if err := rows.Scan(&o.OfferID, &o.ProductID, &o.Slug, &o.Title, &o.CoverHue, &o.Platform, &o.Region,
			&o.Activation, &o.SellerName, &o.PriceCents, &o.OriginalPriceCents, &o.Stock); err != nil {
			return nil, err
		}
		out[o.OfferID] = o
	}
	return out, rows.Err()
}

// normalizeItems merges duplicate offers, checks limits and sorts by offer id.
// Sorting matters for checkout: every transaction locks keys in the same
// order, which rules out deadlocks between two buyers with overlapping carts.
func normalizeItems(items []CartItem) ([]CartItem, string) {
	merged := map[int64]int{}
	for _, it := range items {
		if it.OfferID <= 0 || it.Quantity < 1 {
			return nil, "Each item needs an offer and a quantity of at least 1."
		}
		merged[it.OfferID] += it.Quantity
	}
	if len(merged) == 0 {
		return nil, "Your cart is empty."
	}
	if len(merged) > maxLines {
		return nil, "A cart can hold at most 20 different offers."
	}
	out := make([]CartItem, 0, len(merged))
	for id, q := range merged {
		if q > maxQuantity {
			return nil, "You can buy at most 10 keys of one offer per order."
		}
		out = append(out, CartItem{OfferID: id, Quantity: q})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OfferID < out[j].OfferID })
	return out, ""
}

func offerIDs(items []CartItem) []int64 {
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.OfferID
	}
	return ids
}

type cartLine struct {
	offerInfo
	PlatformLabel  string  `json:"platform_label"`
	RegionLabel    string  `json:"region_label"`
	Quantity       int     `json:"quantity"`
	LineTotalCents int     `json:"line_total_cents"`
	Problem        *string `json:"problem"` // null, "not_found", "sold_out" or "not_enough_stock"
}

type cartResponse struct {
	Lines      []cartLine `json:"lines"`
	TotalCents int        `json:"total_cents"`
	OK         bool       `json:"ok"` // true when every line can be bought as is
}

// Validate handles POST /api/cart/validate: current prices, stock and problems
// for the browser's cart. Public: guests can fill a cart before signing in.
func (h *Handler) Validate(w http.ResponseWriter, r *http.Request) {
	var req cartRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if len(req.Items) == 0 {
		httpx.JSON(w, http.StatusOK, cartResponse{Lines: []cartLine{}, OK: false})
		return
	}
	items, msg := normalizeItems(req.Items)
	if msg != "" {
		httpx.Fail(w, http.StatusBadRequest, "bad_cart", msg)
		return
	}
	offers, err := loadOffers(r.Context(), h.db, offerIDs(items))
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}

	resp := cartResponse{Lines: []cartLine{}, OK: true}
	for _, it := range items {
		o, found := offers[it.OfferID]
		line := cartLine{offerInfo: o, Quantity: it.Quantity}
		line.OfferID = it.OfferID
		switch {
		case !found:
			line.Problem = ptr("not_found")
		case o.Stock == 0:
			line.Problem = ptr("sold_out")
		case o.Stock < it.Quantity:
			line.Problem = ptr("not_enough_stock")
		}
		if found {
			line.PlatformLabel = catalog.PlatformLabel(o.Platform)
			line.RegionLabel = catalog.RegionLabel(o.Region)
			line.LineTotalCents = o.PriceCents * it.Quantity
		}
		if line.Problem != nil {
			resp.OK = false
		} else {
			resp.TotalCents += line.LineTotalCents
		}
		resp.Lines = append(resp.Lines, line)
	}
	httpx.JSON(w, http.StatusOK, resp)
}

func ptr(s string) *string { return &s }
