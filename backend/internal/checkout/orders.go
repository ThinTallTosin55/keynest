package checkout

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/keynest/backend/internal/auth"
	"github.com/keynest/backend/internal/catalog"
	"github.com/keynest/backend/internal/httpx"
	"github.com/lib/pq"
)

// reservationTTL is how long keys stay reserved for a pending order.
const reservationTTL = 10 * time.Minute

// ---- Responses --------------------------------------------------------------

type OrderItem struct {
	OfferID        int64    `json:"offer_id"`
	Slug           string   `json:"slug"`
	Title          string   `json:"title"`
	Platform       string   `json:"platform"`
	PlatformLabel  string   `json:"platform_label"`
	Region         string   `json:"region"`
	RegionLabel    string   `json:"region_label"`
	SellerName     string   `json:"seller_name"`
	Quantity       int      `json:"quantity"`
	UnitPriceCents int      `json:"unit_price_cents"`
	Keys           []string `json:"keys"` // only filled once the order is paid
}

type Order struct {
	ID         int64       `json:"id"`
	Status     string      `json:"status"` // pending, paid, failed, expired
	TotalCents int         `json:"total_cents"`
	CreatedAt  time.Time   `json:"created_at"`
	ExpiresAt  time.Time   `json:"expires_at"`
	PaidAt     *time.Time  `json:"paid_at"`
	Items      []OrderItem `json:"items"`
}

// ---- Create (reserve keys) --------------------------------------------------

type createRequest struct {
	Items []CartItem `json:"items"`
	// The total the buyer saw. If prices changed since, we refuse rather than
	// charge a different amount. Optional for API clients.
	ExpectedTotalCents *int `json:"expected_total_cents"`
}

// checkoutError is a 4xx we want to send back after rolling back.
type checkoutError struct {
	status        int
	code, message string
}

func (e *checkoutError) Error() string { return e.message }

// CreateOrder handles POST /api/orders: creates a pending order and reserves
// keys for it, all in one transaction. Requires an Idempotency-Key header.
func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	idem := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(idem) < 8 || len(idem) > 100 {
		httpx.Fail(w, http.StatusBadRequest, "idempotency_key_required", "Send an Idempotency-Key header (8 to 100 characters).")
		return
	}
	var req createRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	items, msg := normalizeItems(req.Items)
	if msg != "" {
		httpx.Fail(w, http.StatusBadRequest, "bad_cart", msg)
		return
	}

	orderID, replay, err := h.reserve(r.Context(), user.ID, idem, items, req.ExpectedTotalCents)
	var ce *checkoutError
	if errors.As(err, &ce) {
		httpx.Fail(w, ce.status, ce.code, ce.message)
		return
	}
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	order, err := h.loadOrder(r.Context(), user.ID, orderID)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	status := http.StatusCreated
	if replay {
		status = http.StatusOK // same Idempotency-Key: return the order we already made
	}
	httpx.JSON(w, status, order)
}

// reserve runs the reservation transaction. It returns replay=true when an
// order with this idempotency key already exists.
func (h *Handler) reserve(ctx context.Context, userID int64, idem string, items []CartItem, expectedTotal *int) (int64, bool, error) {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback() // no-op after Commit

	// 1. Claim the idempotency key. If a double click sends the same key
	//    twice at once, the second INSERT waits on the unique index until the
	//    first transaction finishes, then does nothing, and we return the
	//    first order. expires_at uses the database clock, like every other
	//    reservation check, so app-server clock drift cannot matter.
	var orderID int64
	var expiresAt time.Time
	err = tx.QueryRowContext(ctx, `
		INSERT INTO orders (user_id, status, total_cents, idempotency_key, expires_at)
		VALUES ($1, 'pending', 0, $2, now() + make_interval(secs => $3))
		ON CONFLICT (user_id, idempotency_key) DO NOTHING
		RETURNING id, expires_at`, userID, idem, reservationTTL.Seconds()).Scan(&orderID, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		tx.Rollback()
		err = h.db.QueryRowContext(ctx,
			`SELECT id FROM orders WHERE user_id = $1 AND idempotency_key = $2`, userID, idem).Scan(&orderID)
		return orderID, true, err
	}
	if err != nil {
		return 0, false, err
	}

	offers, err := loadOffers(ctx, tx, offerIDs(items))
	if err != nil {
		return 0, false, err
	}

	total := 0
	// Items are sorted by offer id (normalizeItems), so every transaction
	// locks keys in the same order: two overlapping carts cannot deadlock.
	for _, it := range items {
		o, ok := offers[it.OfferID]
		if !ok {
			return 0, false, &checkoutError{http.StatusConflict, "offer_not_found", "One of the offers in your cart no longer exists."}
		}
		var itemID int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO order_items (order_id, offer_id, product_id, quantity, unit_price_cents, title, platform, region, seller_name)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
			orderID, o.OfferID, o.ProductID, it.Quantity, o.PriceCents, o.Title, o.Platform, o.Region, o.SellerName).Scan(&itemID); err != nil {
			return 0, false, err
		}

		// 2. Reserve the keys. This one statement is what makes double-selling
		//    impossible:
		//    - FOR UPDATE row-locks the keys we pick until we commit.
		//    - SKIP LOCKED makes a concurrent buyer skip keys we have locked
		//      instead of waiting for them, so buyers never block each other
		//      and never get the same key.
		//    - A free key is 'available' or 'reserved' with an expired
		//      reservation (an abandoned checkout), so no cleanup job is needed.
		//    - If another buyer committed a key between our snapshot and our
		//      lock, Postgres re-checks this WHERE clause on the new row version
		//      and drops the key, because it is no longer free.
		rows, err := tx.QueryContext(ctx, `
			UPDATE keys SET status = 'reserved', reserved_until = $1, order_item_id = $2
			WHERE id IN (
				SELECT id FROM keys
				WHERE offer_id = $3
				  AND (status = 'available' OR (status = 'reserved' AND reserved_until < now()))
				ORDER BY id
				LIMIT $4
				FOR UPDATE SKIP LOCKED
			)
			RETURNING id`, expiresAt, itemID, o.OfferID, it.Quantity)
		if err != nil {
			return 0, false, err
		}
		got := 0
		for rows.Next() {
			got++
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return 0, false, err
		}
		if got < it.Quantity {
			// Rolling back releases the keys we did lock for this order.
			msg := fmt.Sprintf("%s from %s just sold out.", o.Title, o.SellerName)
			if got > 0 {
				msg = fmt.Sprintf("Only %d %s of %s from %s %s left.", got, plural(got, "key", "keys"), o.Title, o.SellerName, plural(got, "is", "are"))
			}
			return 0, false, &checkoutError{http.StatusConflict, "out_of_stock", msg}
		}
		total += o.PriceCents * it.Quantity
	}

	if expectedTotal != nil && *expectedTotal != total {
		return 0, false, &checkoutError{http.StatusConflict, "price_changed",
			"Prices changed since you opened your cart. Please review the new total."}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE orders SET total_cents = $1 WHERE id = $2`, total, orderID); err != nil {
		return 0, false, err
	}
	return orderID, false, tx.Commit()
}

// ---- Pay --------------------------------------------------------------------

type payRequest struct {
	// The browser's simulated card result. No card data ever reaches us.
	Outcome string `json:"outcome"` // "success" or "decline"
}

// Pay handles POST /api/orders/{id}/pay. Safe to call twice: paying an
// already-paid order just returns it.
func (h *Handler) Pay(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFrom(r.Context())
	orderID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, "order_not_found", "Order not found.")
		return
	}
	var req payRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if req.Outcome != "success" && req.Outcome != "decline" {
		httpx.Fail(w, http.StatusBadRequest, "bad_outcome", `outcome must be "success" or "decline".`)
		return
	}

	err = h.pay(r.Context(), user.ID, orderID, req.Outcome == "success")
	var ce *checkoutError
	if errors.As(err, &ce) {
		httpx.Fail(w, ce.status, ce.code, ce.message)
		return
	}
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	order, err := h.loadOrder(r.Context(), user.ID, orderID)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, order)
}

func (h *Handler) pay(ctx context.Context, userID, orderID int64, success bool) error {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Lock the order row, so two /pay calls for one order run one at a time.
	// Filtering by user_id means another user's order looks like "not found".
	var status string
	var expired bool
	err = tx.QueryRowContext(ctx, `
		SELECT status, expires_at <= now() FROM orders WHERE id = $1 AND user_id = $2 FOR UPDATE`,
		orderID, userID).Scan(&status, &expired)
	if errors.Is(err, sql.ErrNoRows) {
		return &checkoutError{http.StatusNotFound, "order_not_found", "Order not found."}
	}
	if err != nil {
		return err
	}

	switch status {
	case "paid":
		return nil // already paid: idempotent success
	case "failed":
		return &checkoutError{http.StatusConflict, "order_failed", "This payment was declined. Start checkout again."}
	case "expired":
		return &checkoutError{http.StatusConflict, "reservation_expired", "Your reservation expired. Start checkout again."}
	}

	if expired {
		if err := closeOrder(ctx, tx, orderID, "expired"); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return &checkoutError{http.StatusConflict, "reservation_expired", "Your reservation expired. Start checkout again."}
	}

	if !success {
		// Simulated decline: free the keys at once for other buyers.
		if err := closeOrder(ctx, tx, orderID, "failed"); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return &checkoutError{http.StatusPaymentRequired, "payment_declined", "Your card was declined. No money was taken and your keys were released."}
	}

	// Mark sold only keys that are still reserved for THIS order's items and
	// not expired. If any key was reclaimed by another buyer after expiry,
	// fewer rows match than were ordered, and we refuse the payment.
	res, err := tx.ExecContext(ctx, `
		UPDATE keys SET status = 'sold', reserved_until = NULL
		WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id = $1)
		  AND status = 'reserved' AND reserved_until > now()`, orderID)
	if err != nil {
		return err
	}
	sold, _ := res.RowsAffected()
	var want int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(quantity), 0) FROM order_items WHERE order_id = $1`, orderID).Scan(&want); err != nil {
		return err
	}
	if sold != want {
		tx.Rollback() // undo the partial "sold"
		if err := h.expireAfterLoss(ctx, orderID); err != nil {
			return err
		}
		return &checkoutError{http.StatusConflict, "reservation_lost", "Some of your keys are no longer reserved. Start checkout again."}
	}

	if _, err := tx.ExecContext(ctx, `UPDATE orders SET status = 'paid', paid_at = now() WHERE id = $1`, orderID); err != nil {
		return err
	}
	return tx.Commit()
}

// closeOrder sets a final status and frees keys still reserved for the order.
// The order_item_id filter means keys another buyer already reclaimed are
// never touched.
func closeOrder(ctx context.Context, tx *sql.Tx, orderID int64, status string) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE keys SET status = 'available', reserved_until = NULL, order_item_id = NULL
		WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id = $1) AND status = 'reserved'`, orderID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE orders SET status = $1 WHERE id = $2 AND status = 'pending'`, status, orderID)
	return err
}

// expireAfterLoss closes an order whose keys were partly reclaimed, in its own
// transaction (the payment transaction was rolled back).
func (h *Handler) expireAfterLoss(ctx context.Context, orderID int64) error {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := closeOrder(ctx, tx, orderID, "expired"); err != nil {
		return err
	}
	return tx.Commit()
}

// ---- History ----------------------------------------------------------------

// List handles GET /api/orders: the signed-in user's orders, newest first.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	orders, err := h.loadOrders(r.Context(), auth.UserFrom(r.Context()).ID, 0)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string][]Order{"orders": orders})
}

// Get handles GET /api/orders/{id}. Someone else's order is a 404, not a 403,
// so the API does not confirm that the order exists.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, "order_not_found", "Order not found.")
		return
	}
	order, err := h.loadOrder(r.Context(), auth.UserFrom(r.Context()).ID, id)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.Fail(w, http.StatusNotFound, "order_not_found", "Order not found.")
		return
	}
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, order)
}

func (h *Handler) loadOrder(ctx context.Context, userID, orderID int64) (Order, error) {
	orders, err := h.loadOrders(ctx, userID, orderID)
	if err != nil {
		return Order{}, err
	}
	if len(orders) == 0 {
		return Order{}, sql.ErrNoRows
	}
	return orders[0], nil
}

// loadOrders returns one order (orderID > 0) or the latest 50 (orderID = 0),
// always only the user's own. A pending order past its expiry is reported as
// "expired": with lazy reclaiming nothing updates the row until someone pays.
// Keys are included only for paid orders.
func (h *Handler) loadOrders(ctx context.Context, userID, orderID int64) ([]Order, error) {
	rows, err := h.db.QueryContext(ctx, `
		SELECT id,
		       CASE WHEN status = 'pending' AND expires_at <= now() THEN 'expired' ELSE status END,
		       total_cents, created_at, expires_at, paid_at
		FROM orders
		WHERE user_id = $1 AND ($2 = 0 OR id = $2)
		ORDER BY created_at DESC, id DESC
		LIMIT 50`, userID, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []Order
	index := map[int64]int{}
	var ids []int64
	for rows.Next() {
		var o Order
		if err := rows.Scan(&o.ID, &o.Status, &o.TotalCents, &o.CreatedAt, &o.ExpiresAt, &o.PaidAt); err != nil {
			return nil, err
		}
		o.Items = []OrderItem{}
		index[o.ID] = len(orders)
		orders = append(orders, o)
		ids = append(ids, o.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(orders) == 0 {
		return []Order{}, nil
	}

	// Items (with keys for paid orders) for all these orders in one query.
	irows, err := h.db.QueryContext(ctx, `
		SELECT oi.order_id, oi.offer_id, p.slug, oi.title, oi.platform, oi.region, oi.seller_name,
		       oi.quantity, oi.unit_price_cents,
		       COALESCE((SELECT array_agg(k.code ORDER BY k.id) FROM keys k
		                  WHERE k.order_item_id = oi.id AND k.status = 'sold' AND o.status = 'paid'), '{}')
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		JOIN products p ON p.id = oi.product_id
		WHERE oi.order_id = ANY($1::bigint[])
		ORDER BY oi.order_id, oi.offer_id`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var orderRef int64
		var it OrderItem
		var keys pq.StringArray
		if err := irows.Scan(&orderRef, &it.OfferID, &it.Slug, &it.Title, &it.Platform, &it.Region, &it.SellerName,
			&it.Quantity, &it.UnitPriceCents, &keys); err != nil {
			return nil, err
		}
		it.PlatformLabel = catalog.PlatformLabel(it.Platform)
		it.RegionLabel = catalog.RegionLabel(it.Region)
		it.Keys = []string(keys)
		if it.Keys == nil {
			it.Keys = []string{}
		}
		o := &orders[index[orderRef]]
		o.Items = append(o.Items, it)
	}
	return orders, irows.Err()
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
