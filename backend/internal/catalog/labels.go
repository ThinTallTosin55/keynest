package catalog

// Display labels live on the backend so the frontend never hardcodes them.

var platformLabels = map[string]string{
	"pc":          "PC",
	"playstation": "PlayStation",
	"xbox":        "Xbox",
	"nintendo":    "Nintendo",
}

var regionLabels = map[string]string{
	"global":         "Global",
	"europe":         "Europe",
	"north_america":  "North America",
	"united_kingdom": "United Kingdom",
}

// Display order for filter lists (maps have no order in Go).
var platformOrder = []string{"pc", "playstation", "xbox", "nintendo"}
var regionOrder = []string{"global", "europe", "north_america", "united_kingdom"}

type sortOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

var sortOptions = []sortOption{
	{"relevance", "Relevance"},
	{"best_selling", "Best selling"},
	{"price_asc", "Price: low to high"},
	{"price_desc", "Price: high to low"},
	{"newest", "Newest"},
}

// orderBy maps a sort value to SQL. Products with no stock always go last.
// p.id is the final tie-breaker so pages are stable (no item shows on two pages).
var orderBy = map[string]string{
	"relevance":    "(b.price_cents IS NULL), relevance DESC, sales DESC, p.id",
	"best_selling": "(b.price_cents IS NULL), sales DESC, p.id",
	"price_asc":    "(b.price_cents IS NULL), b.price_cents ASC, p.id",
	"price_desc":   "(b.price_cents IS NULL), b.price_cents DESC, p.id",
	"newest":       "(b.price_cents IS NULL), g.release_date DESC, p.id",
}

// PlatformLabel and RegionLabel let other packages (checkout, orders) show
// the same labels as the catalog without keeping their own copy.
func PlatformLabel(v string) string { return platformLabels[v] }
func RegionLabel(v string) string   { return regionLabels[v] }
