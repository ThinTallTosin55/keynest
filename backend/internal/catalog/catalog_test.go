package catalog_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/keynest/backend/internal/app"
	"github.com/keynest/backend/internal/testdb"
)

type card struct {
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	Platform   string `json:"platform"`
	Region     string `json:"region"`
	PriceCents *int   `json:"price_cents"`
}

type list struct {
	Items []card `json:"items"`
	Total int    `json:"total"`
	Sort  string `json:"sort"`
}

func get(t *testing.T, h http.Handler, path string, out any) int {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if out != nil && rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
	}
	return rec.Code
}

// TestSearchTyposAndPartials is the acceptance test for "search copes with
// typos and partial names". It also justifies the 0.4 similarity threshold.
func TestSearchTyposAndPartials(t *testing.T) {
	h := app.Routes(testdb.New(t))

	cases := []struct{ query, wantFirst string }{
		{"witchr", "The Witcher 3: Wild Hunt"},                       // missing letter
		{"eldn ring", "Elden Ring"},                                  // typo in a multi-word query
		{"hogwrts", "Hogwarts Legacy"},                               // missing letter
		{"minecaft", "Minecraft"},                                    // missing letter
		{"red ded", "Red Dead Redemption 2"},                         // typo + partial
		{"baldurs gate", "Baldur's Gate 3"},                          // missing apostrophe
		{"spiderman", "Marvel's Spider-Man 2"},                       // missing hyphen
		{"elden", "Elden Ring"},                                      // partial name
		{"zelda tears", "The Legend of Zelda: Tears of the Kingdom"}, // ranking
		{"ze", "The Legend of Zelda: Tears of the Kingdom"},          // short query, word prefix
	}
	for _, c := range cases {
		t.Run(c.query, func(t *testing.T) {
			var res list
			if code := get(t, h, "/api/products?q="+url.QueryEscape(c.query), &res); code != 200 {
				t.Fatalf("status %d", code)
			}
			if len(res.Items) == 0 {
				t.Fatalf("no results")
			}
			if res.Items[0].Title != c.wantFirst {
				t.Errorf("first result %q, want %q", res.Items[0].Title, c.wantFirst)
			}
		})
	}

	var res list
	get(t, h, "/api/products?q=xyzzyqq", &res)
	if res.Total != 0 {
		t.Errorf("nonsense query matched %d products", res.Total)
	}
}

func TestSuggestMatchesStoreSearch(t *testing.T) {
	h := app.Routes(testdb.New(t))
	var sug struct{ Items []card }
	get(t, h, "/api/search/suggest?q=witchr", &sug)
	if len(sug.Items) == 0 || sug.Items[0].Title != "The Witcher 3: Wild Hunt" {
		t.Fatalf("suggest = %+v", sug.Items)
	}
	if len(sug.Items) > 6 {
		t.Errorf("suggest returned %d items, max is 6", len(sug.Items))
	}
	// One row per game: a game with many editions must not fill the dropdown.
	get(t, h, "/api/search/suggest?q=the", &sug)
	seen := map[string]bool{}
	for _, it := range sug.Items {
		if seen[it.Title] {
			t.Errorf("%q appears twice in suggestions", it.Title)
		}
		seen[it.Title] = true
	}
	if len(sug.Items) < 2 {
		t.Errorf("expected several different games for 'the', got %d", len(sug.Items))
	}
	get(t, h, "/api/search/suggest?q=w", &sug)
	if len(sug.Items) != 0 {
		t.Errorf("1-character query should return nothing, got %d", len(sug.Items))
	}
}

func TestFiltersSortAndPaging(t *testing.T) {
	h := app.Routes(testdb.New(t))

	var res list
	get(t, h, "/api/products?platform=nintendo,pc&region=global&sort=price_asc&page_size=60", &res)
	if res.Total == 0 {
		t.Fatal("no products for nintendo/pc global")
	}
	prev := -1
	for _, c := range res.Items {
		if (c.Platform != "nintendo" && c.Platform != "pc") || c.Region != "global" {
			t.Errorf("filter leak: %+v", c)
		}
		if c.PriceCents != nil {
			if *c.PriceCents < prev {
				t.Errorf("not sorted by price: %d after %d", *c.PriceCents, prev)
			}
			prev = *c.PriceCents
		}
	}

	get(t, h, "/api/products?min_price=1000&max_price=2000&page_size=60", &res)
	for _, c := range res.Items {
		if c.PriceCents == nil || *c.PriceCents < 1000 || *c.PriceCents > 2000 {
			t.Errorf("price filter leak: %+v", c)
		}
	}

	// Pages must not overlap (stable ordering via the p.id tie-breaker).
	var p1, p2 list
	get(t, h, "/api/products?page_size=20&page=1", &p1)
	get(t, h, "/api/products?page_size=20&page=2", &p2)
	seen := map[string]bool{}
	for _, c := range p1.Items {
		seen[c.Slug] = true
	}
	for _, c := range p2.Items {
		if seen[c.Slug] {
			t.Errorf("%s on page 1 and page 2", c.Slug)
		}
	}

	for _, bad := range []string{"platform=ps9", "sort=cheap", "min_price=9&max_price=1", "page=0", "page_size=999"} {
		if code := get(t, h, "/api/products?"+bad, nil); code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", bad, code)
		}
	}
}

func TestProductDetailOffersCheapestFirst(t *testing.T) {
	h := app.Routes(testdb.New(t))
	var d struct {
		Title  string `json:"title"`
		Offers []struct {
			PriceCents int `json:"price_cents"`
			Stock      int `json:"stock"`
		} `json:"offers"`
		Editions []struct{ Slug string } `json:"editions"`
	}
	if code := get(t, h, "/api/products/elden-ring-pc-global", &d); code != 200 {
		t.Fatalf("status %d", code)
	}
	if len(d.Offers) < 2 || len(d.Editions) < 2 {
		t.Fatalf("expected several offers and editions, got %d / %d", len(d.Offers), len(d.Editions))
	}
	// In-stock offers come first, cheapest first; sold-out offers after.
	inStockDone := false
	prev := 0
	for _, o := range d.Offers {
		if o.Stock == 0 {
			inStockDone = true
			continue
		}
		if inStockDone {
			t.Error("in-stock offer listed after a sold-out one")
		}
		if o.PriceCents < prev {
			t.Errorf("offers not cheapest first: %d after %d", o.PriceCents, prev)
		}
		prev = o.PriceCents
	}
	if code := get(t, h, "/api/products/does-not-exist", nil); code != http.StatusNotFound {
		t.Errorf("missing product: status %d, want 404", code)
	}
}

// Search must not depend on, or change, connection-level state. With a pool of
// one connection, every request reuses the same server session, so a leaked
// setting would show up here.
func TestSearchLeavesNoConnectionState(t *testing.T) {
	conn := testdb.New(t)
	conn.SetMaxOpenConns(1)
	h := app.Routes(conn)

	threshold := func() string {
		var v string
		// The setting only exists once pg_trgm is loaded; similarity() loads it.
		if err := conn.QueryRow(`SELECT similarity('a','a')::text, current_setting('pg_trgm.word_similarity_threshold')`).Scan(new(string), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if got := threshold(); got != "0.6" {
		t.Fatalf("test db should start at the pg_trgm default 0.6, got %s", got)
	}

	var res list
	get(t, h, "/api/products?q=witchr", &res)
	if len(res.Items) == 0 {
		t.Fatal("typo search found nothing while the session default is 0.6")
	}
	if got := threshold(); got != "0.6" {
		t.Errorf("search leaked its threshold into the session: %s", got)
	}
}
