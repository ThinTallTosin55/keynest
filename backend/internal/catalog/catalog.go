// Package catalog serves the store list, product pages, filter options and
// search suggestions. All filtering, sorting and paging happens in SQL.
package catalog

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/keynest/backend/internal/httpx"
	"github.com/lib/pq"
)

type Handler struct{ db *sql.DB }

func New(db *sql.DB) *Handler { return &Handler{db: db} }

// stockCTEs works out, per product, the cheapest offer that can actually be
// bought right now, how many sellers have stock, and how many units have sold.
//
// A key counts as free when it is 'available', or 'reserved' with an expired
// reservation (an abandoned checkout). This is the same rule checkout uses to
// pick keys, so the store never shows a price nobody can buy.
const stockCTEs = `
WITH free_keys AS (
    SELECT offer_id, count(*) AS n
    FROM keys
    WHERE status = 'available' OR (status = 'reserved' AND reserved_until < now())
    GROUP BY offer_id
),
best AS (
    -- DISTINCT ON keeps the first row per product: the cheapest in-stock offer.
    SELECT DISTINCT ON (o.product_id) o.product_id, o.price_cents, o.original_price_cents
    FROM offers o JOIN free_keys f ON f.offer_id = o.id
    ORDER BY o.product_id, o.price_cents, o.id
),
seller_counts AS (
    SELECT o.product_id, count(*) AS n
    FROM offers o JOIN free_keys f ON f.offer_id = o.id
    GROUP BY o.product_id
),
sales AS (
    SELECT oi.product_id, sum(oi.quantity) AS n
    FROM order_items oi JOIN orders o ON o.id = oi.order_id
    WHERE o.status = 'paid'
    GROUP BY oi.product_id
)`

const productJoins = `
FROM products p
JOIN games g ON g.id = p.game_id
LEFT JOIN best b ON b.product_id = p.id
LEFT JOIN seller_counts sc ON sc.product_id = p.id
LEFT JOIN sales s ON s.product_id = p.id`

// ProductCard is one item in the store grid or in a homepage block.
type ProductCard struct {
	Slug               string `json:"slug"`
	Title              string `json:"title"`
	CoverHue           int    `json:"cover_hue"`
	Platform           string `json:"platform"`
	PlatformLabel      string `json:"platform_label"`
	Region             string `json:"region"`
	RegionLabel        string `json:"region_label"`
	Activation         string `json:"activation"`
	PriceCents         *int   `json:"price_cents"`          // null when sold out
	OriginalPriceCents *int   `json:"original_price_cents"` // set when the cheapest offer is discounted
	SellerCount        int    `json:"seller_count"`
}

type listResponse struct {
	Items      []ProductCard `json:"items"`
	Total      int           `json:"total"`
	Page       int           `json:"page"`
	PageSize   int           `json:"page_size"`
	TotalPages int           `json:"total_pages"`
	Sort       string        `json:"sort"`
}

// List handles GET /api/products.
//
// Query params: q, platform (comma list), region (comma list), min_price and
// max_price (cents), sort, page, page_size.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	qp := r.URL.Query()
	b := &queryBuilder{}

	q := normalizeQuery(qp.Get("q"))
	relevance := "0"
	if q != "" {
		var cond string
		cond, relevance = searchClause(b, q)
		b.where = append(b.where, cond)
	}

	platforms, ok := parseList(qp.Get("platform"), platformLabels)
	if !ok {
		httpx.Fail(w, http.StatusBadRequest, "bad_platform", "Unknown platform.")
		return
	}
	if len(platforms) > 0 {
		b.where = append(b.where, "p.platform = ANY("+b.arg(pq.Array(platforms))+"::text[])")
	}

	regions, ok := parseList(qp.Get("region"), regionLabels)
	if !ok {
		httpx.Fail(w, http.StatusBadRequest, "bad_region", "Unknown region.")
		return
	}
	if len(regions) > 0 {
		b.where = append(b.where, "p.region = ANY("+b.arg(pq.Array(regions))+"::text[])")
	}

	minPrice, ok1 := httpx.IntParam(r, "min_price", -1)
	maxPrice, ok2 := httpx.IntParam(r, "max_price", -1)
	if !ok1 || !ok2 || (minPrice >= 0 && maxPrice >= 0 && minPrice > maxPrice) {
		httpx.Fail(w, http.StatusBadRequest, "bad_price", "Price range is not valid.")
		return
	}
	// A price filter only makes sense for products that can be bought, so
	// sold-out products (NULL price) drop out naturally here.
	if minPrice >= 0 {
		b.where = append(b.where, "b.price_cents >= "+b.arg(minPrice))
	}
	if maxPrice >= 0 {
		b.where = append(b.where, "b.price_cents <= "+b.arg(maxPrice))
	}

	sortBy := qp.Get("sort")
	if sortBy == "" {
		sortBy = "best_selling"
		if q != "" {
			sortBy = "relevance"
		}
	}
	if sortBy == "relevance" && q == "" {
		sortBy = "best_selling" // relevance means nothing without a query
	}
	order, ok := orderBy[sortBy]
	if !ok {
		httpx.Fail(w, http.StatusBadRequest, "bad_sort", "Unknown sort option.")
		return
	}

	page, ok1 := httpx.IntParam(r, "page", 1)
	pageSize, ok2 := httpx.IntParam(r, "page_size", 24)
	if !ok1 || !ok2 || page < 1 || page > 1000 || pageSize < 1 || pageSize > 60 {
		httpx.Fail(w, http.StatusBadRequest, "bad_page", "Page must be 1-1000 and page_size 1-60.")
		return
	}

	where := b.whereSQL()
	limit := b.arg(pageSize)
	offset := b.arg((page - 1) * pageSize)

	var total int
	items := []ProductCard{}
	// Both queries run in one read-only transaction: the search threshold is
	// set for exactly this transaction, and count + page read the same
	// snapshot, so the total always matches the items.
	err := searchTx(r.Context(), h.db, func(tx *sql.Tx) error {
		// Query 1: how many products match (for the pager). The last two args
		// (limit, offset) are not referenced here, so pass only the filter args.
		filterArgs := b.args[:len(b.args)-2]
		if err := tx.QueryRowContext(r.Context(),
			stockCTEs+" SELECT count(*) "+productJoins+" "+where, filterArgs...).Scan(&total); err != nil {
			return err
		}

		// Query 2: one page of them. OFFSET paging is fine at this size and
		// gives Eneba-style page numbers; keyset paging would be the next step at scale.
		rows, err := tx.QueryContext(r.Context(),
			stockCTEs+`
			SELECT p.slug, g.title, g.cover_hue, p.platform, p.region, p.activation,
			       b.price_cents, b.original_price_cents, COALESCE(sc.n, 0),
			       `+relevance+` AS relevance, COALESCE(s.n, 0) AS sales
			`+productJoins+" "+where+`
			ORDER BY `+order+`
			LIMIT `+limit+` OFFSET `+offset, b.args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c ProductCard
			var rel float64
			var sales int
			if err := rows.Scan(&c.Slug, &c.Title, &c.CoverHue, &c.Platform, &c.Region, &c.Activation,
				&c.PriceCents, &c.OriginalPriceCents, &c.SellerCount, &rel, &sales); err != nil {
				return err
			}
			c.PlatformLabel = platformLabels[c.Platform]
			c.RegionLabel = regionLabels[c.Region]
			items = append(items, c)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}

	httpx.JSON(w, http.StatusOK, listResponse{
		Items: items, Total: total, Page: page, PageSize: pageSize,
		TotalPages: (total + pageSize - 1) / pageSize, Sort: sortBy,
	})
}

// Offer is one seller's listing on the product page.
type Offer struct {
	ID                 int64   `json:"id"`
	SellerName         string  `json:"seller_name"`
	SellerRating       float64 `json:"seller_rating"`
	PriceCents         int     `json:"price_cents"`
	OriginalPriceCents *int    `json:"original_price_cents"`
	Stock              int     `json:"stock"`
}

// Edition links to the same game on another platform or region.
type Edition struct {
	Slug          string `json:"slug"`
	Platform      string `json:"platform"`
	PlatformLabel string `json:"platform_label"`
	Region        string `json:"region"`
	RegionLabel   string `json:"region_label"`
	PriceCents    *int   `json:"price_cents"`
}

type detailResponse struct {
	ProductCard
	Description string    `json:"description"`
	Genre       string    `json:"genre"`
	Publisher   string    `json:"publisher"`
	ReleaseDate string    `json:"release_date"`
	Offers      []Offer   `json:"offers"`
	Editions    []Edition `json:"editions"`
}

// Detail handles GET /api/products/{slug}: product info, every seller's offer
// (in-stock and cheapest first) and the game's other editions.
func (h *Handler) Detail(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	ctx := r.Context()

	var d detailResponse
	var productID, gameID int64
	err := h.db.QueryRowContext(ctx, stockCTEs+`
		SELECT p.id, g.id, p.slug, g.title, g.cover_hue, p.platform, p.region, p.activation,
		       b.price_cents, b.original_price_cents, COALESCE(sc.n, 0),
		       g.description, g.genre, g.publisher, to_char(g.release_date, 'YYYY-MM-DD')
		`+productJoins+` WHERE p.slug = $1`, slug).Scan(
		&productID, &gameID, &d.Slug, &d.Title, &d.CoverHue, &d.Platform, &d.Region, &d.Activation,
		&d.PriceCents, &d.OriginalPriceCents, &d.SellerCount,
		&d.Description, &d.Genre, &d.Publisher, &d.ReleaseDate)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.Fail(w, http.StatusNotFound, "product_not_found", "This product does not exist.")
		return
	}
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	d.PlatformLabel = platformLabels[d.Platform]
	d.RegionLabel = regionLabels[d.Region]

	rows, err := h.db.QueryContext(ctx, `
		SELECT o.id, s.name, s.rating, o.price_cents, o.original_price_cents,
		       (SELECT count(*) FROM keys k
		         WHERE k.offer_id = o.id
		           AND (k.status = 'available' OR (k.status = 'reserved' AND k.reserved_until < now()))) AS stock
		FROM offers o JOIN sellers s ON s.id = o.seller_id
		WHERE o.product_id = $1
		ORDER BY (SELECT count(*) = 0 FROM keys k
		           WHERE k.offer_id = o.id
		             AND (k.status = 'available' OR (k.status = 'reserved' AND k.reserved_until < now()))),
		         o.price_cents, o.id`, productID)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	defer rows.Close()
	d.Offers = []Offer{}
	for rows.Next() {
		var o Offer
		if err := rows.Scan(&o.ID, &o.SellerName, &o.SellerRating, &o.PriceCents, &o.OriginalPriceCents, &o.Stock); err != nil {
			httpx.Internal(w, r, err)
			return
		}
		d.Offers = append(d.Offers, o)
	}
	if err := rows.Err(); err != nil {
		httpx.Internal(w, r, err)
		return
	}

	erows, err := h.db.QueryContext(ctx, stockCTEs+`
		SELECT p.slug, p.platform, p.region, b.price_cents
		FROM products p LEFT JOIN best b ON b.product_id = p.id
		WHERE p.game_id = $1
		ORDER BY array_position($2::text[], p.platform), array_position($3::text[], p.region)`,
		gameID, pq.Array(platformOrder), pq.Array(regionOrder))
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	defer erows.Close()
	d.Editions = []Edition{}
	for erows.Next() {
		var e Edition
		if err := erows.Scan(&e.Slug, &e.Platform, &e.Region, &e.PriceCents); err != nil {
			httpx.Internal(w, r, err)
			return
		}
		e.PlatformLabel = platformLabels[e.Platform]
		e.RegionLabel = regionLabels[e.Region]
		d.Editions = append(d.Editions, e)
	}
	if err := erows.Err(); err != nil {
		httpx.Internal(w, r, err)
		return
	}

	httpx.JSON(w, http.StatusOK, d)
}

type facet struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type filtersResponse struct {
	Platforms     []facet      `json:"platforms"`
	Regions       []facet      `json:"regions"`
	MinPriceCents int          `json:"min_price_cents"`
	MaxPriceCents int          `json:"max_price_cents"`
	SortOptions   []sortOption `json:"sort_options"`
}

// Filters handles GET /api/filters: the options the store sidebar shows, so
// the frontend does not hardcode platforms, regions, price bounds or sort labels.
func (h *Handler) Filters(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	resp := filtersResponse{SortOptions: sortOptions}

	counts := func(col string, order []string, labels map[string]string) ([]facet, error) {
		// col is one of two fixed column names, never user input.
		rows, err := h.db.QueryContext(ctx, `SELECT `+col+`, count(*) FROM products GROUP BY 1`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		got := map[string]int{}
		for rows.Next() {
			var v string
			var n int
			if err := rows.Scan(&v, &n); err != nil {
				return nil, err
			}
			got[v] = n
		}
		out := []facet{}
		for _, v := range order {
			if got[v] > 0 {
				out = append(out, facet{Value: v, Label: labels[v], Count: got[v]})
			}
		}
		return out, rows.Err()
	}

	var err error
	if resp.Platforms, err = counts("platform", platformOrder, platformLabels); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if resp.Regions, err = counts("region", regionOrder, regionLabels); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if err := h.db.QueryRowContext(ctx, stockCTEs+`
		SELECT COALESCE(min(price_cents), 0), COALESCE(max(price_cents), 0) FROM best`).
		Scan(&resp.MinPriceCents, &resp.MaxPriceCents); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// Suggestion is one row in the header search dropdown: one per game.
type Suggestion struct {
	ProductCard
	EditionCount int `json:"edition_count"` // how many platform/region editions the game has
}

// Suggest handles GET /api/search/suggest?q=: up to 6 matching games for the
// header search box. It uses the same searchClause as the store list.
//
// One row per game, not per product: otherwise a popular game with 7 editions
// fills the whole dropdown and hides other matches. Each row points to the
// game's cheapest in-stock edition; the product page lets you switch editions.
func (h *Handler) Suggest(w http.ResponseWriter, r *http.Request) {
	q := normalizeQuery(r.URL.Query().Get("q"))
	if len([]rune(q)) < 2 {
		httpx.JSON(w, http.StatusOK, map[string]any{"query": q, "items": []Suggestion{}})
		return
	}
	b := &queryBuilder{}
	cond, relevance := searchClause(b, q)
	b.where = append(b.where, cond)

	items := []Suggestion{}
	err := searchTx(r.Context(), h.db, func(tx *sql.Tx) error {
		// Window functions run before DISTINCT ON, so edition_count and
		// game_sales are per game, while DISTINCT ON keeps each game's cheapest
		// in-stock edition.
		rows, err := tx.QueryContext(r.Context(), stockCTEs+`,
		per_game AS (
			SELECT DISTINCT ON (g.id)
			       p.slug, g.title, g.cover_hue, p.platform, p.region, p.activation,
			       b.price_cents, b.original_price_cents, COALESCE(sc.n, 0) AS sellers,
			       `+relevance+` AS relevance,
			       count(*) OVER (PARTITION BY g.id) AS editions,
			       sum(COALESCE(s.n, 0)) OVER (PARTITION BY g.id) AS game_sales
			`+productJoins+" "+b.whereSQL()+`
			ORDER BY g.id, (b.price_cents IS NULL), b.price_cents, p.id
		)
		SELECT slug, title, cover_hue, platform, region, activation,
		       price_cents, original_price_cents, sellers, editions
		FROM per_game
		ORDER BY (price_cents IS NULL), relevance DESC, game_sales DESC, slug
		LIMIT 6`, b.args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c Suggestion
			if err := rows.Scan(&c.Slug, &c.Title, &c.CoverHue, &c.Platform, &c.Region, &c.Activation,
				&c.PriceCents, &c.OriginalPriceCents, &c.SellerCount, &c.EditionCount); err != nil {
				return err
			}
			c.PlatformLabel = platformLabels[c.Platform]
			c.RegionLabel = regionLabels[c.Region]
			items = append(items, c)
		}
		return rows.Err()
	})
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"query": q, "items": items})
}

// parseList splits "pc,xbox" and checks each value is allowed.
func parseList(raw string, allowed map[string]string) ([]string, bool) {
	if raw == "" {
		return nil, true
	}
	var out []string
	for _, v := range strings.Split(raw, ",") {
		v = strings.TrimSpace(strings.ToLower(v))
		if v == "" {
			continue
		}
		if _, ok := allowed[v]; !ok {
			return nil, false
		}
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out, true
}
