package home_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/keynest/backend/internal/app"
	"github.com/keynest/backend/internal/testdb"
)

type card struct {
	Slug               string `json:"slug"`
	Title              string `json:"title"`
	PriceCents         *int   `json:"price_cents"`
	OriginalPriceCents *int   `json:"original_price_cents"`
	UnitsSold          int    `json:"units_sold"`
	DiscountPercent    int    `json:"discount_percent"`
}

func get(t *testing.T, h http.Handler, path string, out any) int {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if out != nil && rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	return rec.Code
}

func TestBanners(t *testing.T) {
	conn := testdb.New(t)
	h := app.Routes(conn)
	conn.Exec(`UPDATE banners SET active = false WHERE sort_order = 1`)

	var res struct {
		Banners []struct{ Title, Link string }
	}
	if code := get(t, h, "/api/home/banners", &res); code != 200 {
		t.Fatalf("status %d", code)
	}
	if len(res.Banners) != 2 {
		t.Fatalf("got %d banners, want 2 active", len(res.Banners))
	}
	for _, b := range res.Banners {
		if b.Title == "" || b.Link == "" || b.Link[0] != '/' {
			t.Errorf("bad banner %+v", b)
		}
	}
}

func TestBestSellers(t *testing.T) {
	conn := testdb.New(t)
	h := app.Routes(conn)
	var res struct{ Items []card }
	if code := get(t, h, "/api/home/best-sellers", &res); code != 200 {
		t.Fatalf("status %d", code)
	}
	if len(res.Items) != 8 {
		t.Fatalf("got %d best sellers, want 8", len(res.Items))
	}
	titles := map[string]bool{}
	for i, c := range res.Items {
		if titles[c.Title] {
			t.Errorf("%q appears twice", c.Title)
		}
		titles[c.Title] = true
		if c.PriceCents == nil {
			t.Errorf("%s is sold out but listed", c.Slug)
		}
		if i > 0 && c.UnitsSold > res.Items[i-1].UnitsSold {
			t.Errorf("not sorted by units sold at %d", i)
		}
	}

	// A sold-out product drops off the block.
	top := res.Items[0].Slug
	conn.Exec(`DELETE FROM keys WHERE status = 'available'
		AND offer_id IN (SELECT o.id FROM offers o JOIN products p ON p.id = o.product_id WHERE p.slug = $1)`, top)
	get(t, h, "/api/home/best-sellers", &res)
	for _, c := range res.Items {
		if c.Slug == top {
			t.Errorf("sold-out %s still listed", top)
		}
	}

	if code := get(t, h, "/api/home/best-sellers?limit=99", nil); code != 400 {
		t.Errorf("limit=99: %d, want 400", code)
	}
}

func TestDeals(t *testing.T) {
	h := app.Routes(testdb.New(t))
	var res struct{ Items []card }
	if code := get(t, h, "/api/home/deals?limit=12", &res); code != 200 {
		t.Fatalf("status %d", code)
	}
	if len(res.Items) == 0 {
		t.Fatal("no deals")
	}
	titles := map[string]bool{}
	for i, c := range res.Items {
		if c.PriceCents == nil || c.OriginalPriceCents == nil || *c.OriginalPriceCents <= *c.PriceCents {
			t.Errorf("%s is not a real discount: %+v", c.Slug, c)
		}
		if titles[c.Title] {
			t.Errorf("%q appears twice", c.Title)
		}
		titles[c.Title] = true
		if i > 0 && c.DiscountPercent > res.Items[i-1].DiscountPercent {
			t.Errorf("not sorted by discount at %d", i)
		}
		// The deal price must be the product's best price on the product page.
		var d struct {
			PriceCents *int `json:"price_cents"`
		}
		get(t, h, "/api/products/"+c.Slug, &d)
		if d.PriceCents == nil || *d.PriceCents != *c.PriceCents {
			t.Errorf("%s: deal price %d, product page %v", c.Slug, *c.PriceCents, d.PriceCents)
		}
	}
}
