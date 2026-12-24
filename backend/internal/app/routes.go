// Package app wires every feature's handlers onto one router.
package app

import (
	"database/sql"
	"net/http"

	"github.com/keynest/backend/internal/auth"
	"github.com/keynest/backend/internal/catalog"
	"github.com/keynest/backend/internal/checkout"
	"github.com/keynest/backend/internal/home"
	"github.com/keynest/backend/internal/httpx"
)

// Routes returns the full HTTP handler. Go 1.22+ ServeMux understands
// "METHOD /path/{param}" patterns, so no third-party router is needed.
func Routes(conn *sql.DB) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		if err := conn.PingContext(r.Context()); err != nil {
			httpx.Fail(w, http.StatusServiceUnavailable, "db_unavailable", "Database is not reachable.")
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	cat := catalog.New(conn)
	mux.HandleFunc("GET /api/products", cat.List)
	mux.HandleFunc("GET /api/products/{slug}", cat.Detail)
	mux.HandleFunc("GET /api/filters", cat.Filters)
	mux.HandleFunc("GET /api/search/suggest", cat.Suggest)

	// Homepage: one endpoint per block, each loaded separately by the frontend.
	hm := home.New(conn)
	mux.HandleFunc("GET /api/home/banners", hm.Banners)
	mux.HandleFunc("GET /api/home/best-sellers", hm.BestSellers)
	mux.HandleFunc("GET /api/home/deals", hm.Deals)

	au := auth.New(conn)
	mux.HandleFunc("POST /api/auth/signup", au.SignUp)
	mux.HandleFunc("POST /api/auth/signin", au.SignIn)
	mux.HandleFunc("POST /api/auth/signout", au.SignOut)
	mux.HandleFunc("GET /api/auth/me", au.RequireUser(au.Me))

	co := checkout.New(conn)
	mux.HandleFunc("POST /api/cart/validate", co.Validate)
	// Checkout and order history require a signed-in user.
	mux.HandleFunc("POST /api/orders", au.RequireUser(co.CreateOrder))
	mux.HandleFunc("POST /api/orders/{id}/pay", au.RequireUser(co.Pay))
	mux.HandleFunc("GET /api/orders", au.RequireUser(co.List))
	mux.HandleFunc("GET /api/orders/{id}", au.RequireUser(co.Get))

	// Unknown /api routes get a JSON 404 instead of Go's plain-text one.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.Fail(w, http.StatusNotFound, "not_found", "No such endpoint.")
	})

	return httpx.Middleware(mux)
}
