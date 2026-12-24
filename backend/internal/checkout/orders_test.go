package checkout_test

import (
	"fmt"
	"sync"
	"testing"
)

type order struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`
	TotalCents int    `json:"total_cents"`
	Items      []struct {
		OfferID  int64    `json:"offer_id"`
		Quantity int      `json:"quantity"`
		Keys     []string `json:"keys"`
	} `json:"items"`
}

func (o order) keys() []string {
	var all []string
	for _, it := range o.Items {
		all = append(all, it.Keys...)
	}
	return all
}

type result struct {
	status int
	order  order
	code   string
}

// reserve calls POST /api/orders. It decodes into a map first so both the
// order and an error body can be read from one response.
func (c *client) reserve(idem string, body any) result {
	var raw map[string]any
	status := c.post("/api/orders", body, map[string]string{"Idempotency-Key": idem}, &raw)
	return decodeResult(status, raw)
}

func (c *client) pay(orderID int64, outcome string) result {
	var raw map[string]any
	status := c.post(fmt.Sprintf("/api/orders/%d/pay", orderID), map[string]string{"outcome": outcome}, nil, &raw)
	return decodeResult(status, raw)
}

func decodeResult(status int, raw map[string]any) result {
	r := result{status: status}
	if e, ok := raw["error"].(map[string]any); ok {
		r.code, _ = e["code"].(string)
		return r
	}
	remarshal(raw, &r.order)
	return r
}

func cartOf(offerID int64, qty int) map[string]any {
	return map[string]any{"items": items(offerID, int64(qty))}
}

// race starts n buyers, holds them at a barrier, then releases them together
// so their POST /api/orders requests really overlap.
func race(e *env, n int, body func(i int) any) []result {
	buyers := make([]*client, n)
	for i := range buyers {
		buyers[i] = e.buyer(fmt.Sprintf("racer%d-%d", len(e.used), i))
	}
	results := make([]result, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, b := range buyers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i] = b.reserve(fmt.Sprintf("race-key-%d", i), body(i))
		}()
	}
	close(start)
	wg.Wait()
	return results
}

// THE core guarantee: 20 buyers, 1 key, exactly 1 winner. Repeated a few
// rounds, because a race bug may only show up some of the time.
func TestConcurrent20BuyersOneKey(t *testing.T) {
	e := newEnv(t)
	for round := range 5 {
		offer := e.offerWithStock(1)
		results := race(e, 20, func(int) any { return cartOf(offer, 1) })

		won, soldOut := 0, 0
		for _, r := range results {
			switch {
			case r.status == 201:
				won++
			case r.status == 409 && r.code == "out_of_stock":
				soldOut++
			default:
				t.Errorf("round %d: unexpected result %d %s", round, r.status, r.code)
			}
		}
		if won != 1 || soldOut != 19 {
			t.Fatalf("round %d: %d winners and %d sold-out, want 1 and 19", round, won, soldOut)
		}
		if n := e.count(`SELECT count(*) FROM keys WHERE offer_id = $1 AND status = 'reserved'`, offer); n != 1 {
			t.Fatalf("round %d: %d reserved keys, want 1", round, n)
		}
		// Every losing order was rolled back: only the winner's order exists.
		// (Seeded sales history may also reference this offer, so skip it.)
		if n := e.count(`SELECT count(*) FROM order_items oi JOIN orders o ON o.id = oi.order_id
			WHERE oi.offer_id = $1 AND o.idempotency_key NOT LIKE 'seed-%'`, offer); n != 1 {
			t.Errorf("round %d: %d order items for the offer, want 1", round, n)
		}
	}
}

// 20 buyers, 5 keys: exactly 5 winners, and after paying, 5 different keys.
func TestConcurrent20BuyersFiveKeys(t *testing.T) {
	e := newEnv(t)
	offer := e.offerWithStock(5)
	buyers := make([]*client, 20)
	for i := range buyers {
		buyers[i] = e.buyer(fmt.Sprintf("five%d", i))
	}
	results := make([]result, 20)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, b := range buyers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i] = b.reserve("five-keys-"+fmt.Sprint(i), cartOf(offer, 1))
		}()
	}
	close(start)
	wg.Wait()

	seen := map[string]bool{}
	winners := 0
	for i, r := range results {
		if r.status != 201 {
			if r.status != 409 || r.code != "out_of_stock" {
				t.Errorf("buyer %d: %d %s", i, r.status, r.code)
			}
			continue
		}
		winners++
		paid := buyers[i].pay(r.order.ID, "success")
		if paid.status != 200 || paid.order.Status != "paid" {
			t.Fatalf("pay: %d %s", paid.status, paid.code)
		}
		for _, k := range paid.order.keys() {
			if seen[k] {
				t.Fatalf("key %s was sold twice", k)
			}
			seen[k] = true
		}
	}
	if winners != 5 || len(seen) != 5 {
		t.Fatalf("%d winners with %d distinct keys, want 5 and 5", winners, len(seen))
	}
	if n := e.count(`SELECT count(*) FROM keys WHERE offer_id = $1 AND status = 'sold'`, offer); n != 5 {
		t.Errorf("%d keys sold, want 5", n)
	}
}

// Carts that share offers in opposite order must not deadlock (a deadlock
// shows up as a 500). normalizeItems sorts lines, so locks are always taken
// in the same order.
func TestOverlappingCartsDoNotDeadlock(t *testing.T) {
	e := newEnv(t)
	a, b := e.offerWithStock(10), e.offerWithStock(10)
	results := race(e, 10, func(i int) any {
		if i%2 == 0 {
			return map[string]any{"items": items(a, 1, b, 1)}
		}
		return map[string]any{"items": items(b, 1, a, 1)}
	})
	for i, r := range results {
		if r.status != 201 {
			t.Errorf("buyer %d: %d %s", i, r.status, r.code)
		}
	}
}

func TestCheckoutPayAndHistory(t *testing.T) {
	e := newEnv(t)
	offer := e.offerWithStock(3)
	buyer := e.buyer("happy")

	r := buyer.reserve("happy-path-1", cartOf(offer, 2))
	if r.status != 201 || r.order.Status != "pending" {
		t.Fatalf("reserve: %d %s", r.status, r.code)
	}
	if len(r.order.keys()) != 0 {
		t.Error("keys must not be revealed before payment")
	}
	if n := e.count(`SELECT count(*) FROM keys WHERE offer_id = $1 AND status = 'reserved'`, offer); n != 2 {
		t.Errorf("%d keys reserved, want 2", n)
	}

	paid := buyer.pay(r.order.ID, "success")
	if paid.status != 200 || paid.order.Status != "paid" || len(paid.order.keys()) != 2 {
		t.Fatalf("pay: %d %s, %d keys", paid.status, paid.order.Status, len(paid.order.keys()))
	}
	// Paying twice is harmless and returns the same keys.
	again := buyer.pay(r.order.ID, "success")
	if again.status != 200 || fmt.Sprint(again.order.keys()) != fmt.Sprint(paid.order.keys()) {
		t.Errorf("second pay: %d, keys %v vs %v", again.status, again.order.keys(), paid.order.keys())
	}

	var hist struct{ Orders []order }
	if code := buyer.get("/api/orders", &hist); code != 200 || len(hist.Orders) != 1 || len(hist.Orders[0].keys()) != 2 {
		t.Fatalf("history: %d %+v", code, hist)
	}
	var one order
	if code := buyer.get(fmt.Sprintf("/api/orders/%d", r.order.ID), &one); code != 200 || one.Status != "paid" {
		t.Errorf("get order: %d %s", code, one.Status)
	}
	if n := e.count(`SELECT count(*) FROM keys WHERE offer_id = $1 AND status = 'available'`, offer); n != 1 {
		t.Errorf("%d keys left, want 1", n)
	}
}

// Same Idempotency-Key twice, one after the other and at the same time:
// always one order, keys reserved once.
func TestIdempotencyKey(t *testing.T) {
	e := newEnv(t)
	offer := e.offerWithStock(5)
	buyer := e.buyer("clicker")

	first := buyer.reserve("double-click-1", cartOf(offer, 1))
	second := buyer.reserve("double-click-1", cartOf(offer, 1))
	if first.status != 201 || second.status != 200 || first.order.ID != second.order.ID {
		t.Fatalf("sequential replay: %d/%d, ids %d/%d", first.status, second.status, first.order.ID, second.order.ID)
	}

	var wg sync.WaitGroup
	results := make([]result, 2)
	for i := range results {
		wg.Add(1)
		go func() { defer wg.Done(); results[i] = buyer.reserve("double-click-2", cartOf(offer, 1)) }()
	}
	wg.Wait()
	if results[0].order.ID == 0 || results[0].order.ID != results[1].order.ID {
		t.Fatalf("concurrent replay made different orders: %+v", results)
	}
	if n := e.count(`SELECT count(*) FROM keys WHERE offer_id = $1 AND status = 'reserved'`, offer); n != 2 {
		t.Errorf("%d keys reserved across two idempotency keys, want 2", n)
	}
}

func TestDeclineReleasesKeys(t *testing.T) {
	e := newEnv(t)
	offer := e.offerWithStock(1)
	a, b := e.buyer("declined"), e.buyer("next")

	r := a.reserve("decline-1", cartOf(offer, 1))
	if got := b.reserve("next-buyer-1", cartOf(offer, 1)); got.status != 409 {
		t.Fatalf("key should be reserved by a: %d", got.status)
	}
	if d := a.pay(r.order.ID, "decline"); d.status != 402 || d.code != "payment_declined" {
		t.Fatalf("decline: %d %s", d.status, d.code)
	}
	if got := b.reserve("next-buyer-2", cartOf(offer, 1)); got.status != 201 {
		t.Fatalf("key not released after decline: %d %s", got.status, got.code)
	}
	if again := a.pay(r.order.ID, "success"); again.status != 409 || again.code != "order_failed" {
		t.Errorf("paying a declined order: %d %s, want 409 order_failed", again.status, again.code)
	}
}

// An abandoned checkout's keys are reclaimed lazily by the next buyer, and the
// first buyer can no longer pay for them.
func TestExpiredReservationIsReclaimed(t *testing.T) {
	e := newEnv(t)
	offer := e.offerWithStock(1)
	a, b := e.buyer("slow"), e.buyer("fast")

	ra := a.reserve("slow-buyer-1", cartOf(offer, 1))
	// Time travel: make a's reservation 1 minute overdue.
	e.db.Exec(`UPDATE orders SET expires_at = now() - interval '1 minute' WHERE id = $1`, ra.order.ID)
	e.db.Exec(`UPDATE keys SET reserved_until = now() - interval '1 minute' WHERE offer_id = $1`, offer)

	rb := b.reserve("fast-buyer-1", cartOf(offer, 1))
	if rb.status != 201 {
		t.Fatalf("expired key not reclaimed: %d %s", rb.status, rb.code)
	}
	if pa := a.pay(ra.order.ID, "success"); pa.status != 409 || pa.code != "reservation_expired" {
		t.Errorf("slow buyer paid an expired order: %d %s", pa.status, pa.code)
	}
	if pb := b.pay(rb.order.ID, "success"); pb.status != 200 || len(pb.order.keys()) != 1 {
		t.Errorf("fast buyer: %d %s", pb.status, pb.code)
	}
	var hist struct{ Orders []order }
	a.get("/api/orders", &hist)
	if len(hist.Orders) != 1 || hist.Orders[0].Status != "expired" {
		t.Errorf("slow buyer's order should show expired: %+v", hist.Orders)
	}
}

// Defensive path: if a key was reclaimed while the order itself still looks
// valid, payment must refuse rather than sell a key someone else holds.
func TestPayRefusesWhenKeysWereReclaimed(t *testing.T) {
	e := newEnv(t)
	offer := e.offerWithStock(1)
	a, b := e.buyer("victim"), e.buyer("reclaimer")

	ra := a.reserve("victim-1", cartOf(offer, 1))
	e.db.Exec(`UPDATE keys SET reserved_until = now() - interval '1 minute' WHERE offer_id = $1`, offer) // key only
	if rb := b.reserve("reclaim-1", cartOf(offer, 1)); rb.status != 201 {
		t.Fatalf("reclaim: %d", rb.status)
	}
	if pa := a.pay(ra.order.ID, "success"); pa.status != 409 || pa.code != "reservation_lost" {
		t.Fatalf("pay after reclaim: %d %s, want 409 reservation_lost", pa.status, pa.code)
	}
	if n := e.count(`SELECT count(*) FROM keys WHERE offer_id = $1 AND status = 'sold'`, offer); n != 0 {
		t.Errorf("%d keys sold, want 0", n)
	}
	// b still holds the key.
	if n := e.count(`SELECT count(*) FROM keys k JOIN order_items oi ON oi.id = k.order_item_id
		JOIN orders o ON o.id = oi.order_id JOIN users u ON u.id = o.user_id
		WHERE k.offer_id = $1 AND k.status = 'reserved' AND u.email = 'reclaimer@example.com'`, offer); n != 1 {
		t.Errorf("reclaimer lost the key")
	}
}

func TestOrdersArePrivate(t *testing.T) {
	e := newEnv(t)
	offer := e.offerWithStock(2)
	owner, other := e.buyer("owner"), e.buyer("snoop")
	r := owner.reserve("private-1", cartOf(offer, 1))
	owner.pay(r.order.ID, "success")

	if code := other.get(fmt.Sprintf("/api/orders/%d", r.order.ID), nil); code != 404 {
		t.Errorf("other user GET: %d, want 404", code)
	}
	if p := other.pay(r.order.ID, "success"); p.status != 404 {
		t.Errorf("other user pay: %d, want 404", p.status)
	}
	var hist struct{ Orders []order }
	other.get("/api/orders", &hist)
	if len(hist.Orders) != 0 {
		t.Errorf("other user sees %d orders", len(hist.Orders))
	}
}

func TestCheckoutValidation(t *testing.T) {
	e := newEnv(t)
	offer := e.offerWithStock(2)
	guest := e.guest()
	if r := guest.reserve("guest-1", cartOf(offer, 1)); r.status != 401 {
		t.Errorf("guest checkout: %d, want 401", r.status)
	}
	if code := guest.get("/api/orders", nil); code != 401 {
		t.Errorf("guest history: %d, want 401", code)
	}

	buyer := e.buyer("validator")
	if r := buyer.reserve("", cartOf(offer, 1)); r.status != 400 || r.code != "idempotency_key_required" {
		t.Errorf("missing idempotency key: %d %s", r.status, r.code)
	}
	r := buyer.reserve("price-check-1", map[string]any{"items": items(offer, 1), "expected_total_cents": 1})
	if r.status != 409 || r.code != "price_changed" {
		t.Errorf("wrong expected total: %d %s", r.status, r.code)
	}
	if n := e.count(`SELECT count(*) FROM keys WHERE offer_id = $1 AND status = 'reserved'`, offer); n != 0 {
		t.Errorf("rejected checkout still reserved %d keys", n)
	}
	if p := buyer.pay(1, "maybe"); p.status != 400 {
		t.Errorf("bad outcome: %d, want 400", p.status)
	}
}
