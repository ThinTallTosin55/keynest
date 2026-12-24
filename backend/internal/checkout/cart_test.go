package checkout_test

import "testing"

type cartResp struct {
	Lines []struct {
		OfferID        int64   `json:"offer_id"`
		Title          string  `json:"title"`
		Quantity       int     `json:"quantity"`
		Stock          int     `json:"stock"`
		UnitPriceCents int     `json:"unit_price_cents"`
		LineTotalCents int     `json:"line_total_cents"`
		Problem        *string `json:"problem"`
	} `json:"lines"`
	TotalCents int  `json:"total_cents"`
	OK         bool `json:"ok"`
}

func TestCartValidate(t *testing.T) {
	e := newEnv(t)
	guest := e.guest() // guests can validate a cart
	offer := e.offerWithStock(3)
	soldOut := e.offerWithStock(1)
	e.db.Exec(`DELETE FROM keys WHERE offer_id = $1 AND status = 'available'`, soldOut)

	var r cartResp
	// Same offer twice is merged into one line of quantity 2.
	if code := guest.post("/api/cart/validate", map[string]any{"items": items(offer, 1, offer, 1)}, nil, &r); code != 200 {
		t.Fatalf("status %d", code)
	}
	if len(r.Lines) != 1 || r.Lines[0].Quantity != 2 || !r.OK {
		t.Fatalf("merge failed: %+v", r)
	}
	if r.TotalCents != 2*r.Lines[0].UnitPriceCents || r.Lines[0].LineTotalCents != r.TotalCents {
		t.Errorf("total %d does not match 2 x %d", r.TotalCents, r.Lines[0].UnitPriceCents)
	}

	// Problems are reported per line, and problem lines are not in the total.
	guest.post("/api/cart/validate", map[string]any{"items": items(offer, 4, soldOut, 1, 999999, 1)}, nil, &r)
	want := map[int64]string{offer: "not_enough_stock", soldOut: "sold_out", 999999: "not_found"}
	if r.OK || len(r.Lines) != 3 || r.TotalCents != 0 {
		t.Fatalf("expected 3 problem lines and total 0: %+v", r)
	}
	for _, l := range r.Lines {
		if l.Problem == nil || *l.Problem != want[l.OfferID] {
			t.Errorf("offer %d: problem %v, want %s", l.OfferID, l.Problem, want[l.OfferID])
		}
	}

	for name, body := range map[string]any{
		"zero quantity": map[string]any{"items": items(offer, 0)},
		"over 10":       map[string]any{"items": items(offer, 11)},
		"unknown field": map[string]any{"items": items(offer, 1), "price_cents": 1},
	} {
		if code := guest.post("/api/cart/validate", body, nil, nil); code != 400 {
			t.Errorf("%s: status %d, want 400", name, code)
		}
	}
}
