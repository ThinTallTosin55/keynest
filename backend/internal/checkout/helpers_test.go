package checkout_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/keynest/backend/internal/app"
	"github.com/keynest/backend/internal/auth"
	"github.com/keynest/backend/internal/testdb"
	"github.com/lib/pq"
)

func TestMain(m *testing.M) {
	auth.PasswordIterations = 1000 // fast sign-ups; production cost is tested in package auth
	os.Exit(m.Run())
}

// env is one test's database and API server.
type env struct {
	t    *testing.T
	db   *sql.DB
	srv  *httptest.Server
	used []int64 // offers already handed out by offerWithStock
}

func newEnv(t *testing.T) *env {
	conn := testdb.New(t)
	// Enough connections that 20 concurrent buyers really run in parallel
	// in Postgres instead of queueing for a connection.
	conn.SetMaxOpenConns(30)
	srv := httptest.NewServer(app.Routes(conn))
	t.Cleanup(srv.Close)
	return &env{t: t, db: conn, srv: srv, used: []int64{}} // empty, not nil: nil is sent as SQL NULL
}

type client struct {
	e    *env
	http *http.Client
}

func (e *env) guest() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, http: &http.Client{Jar: jar}}
}

// buyer signs up a new user and returns a client holding their session cookie.
func (e *env) buyer(name string) *client {
	c := e.guest()
	if code := c.post("/api/auth/signup", map[string]string{"email": name + "@example.com", "password": "password123"}, nil, nil); code != 201 {
		e.t.Fatalf("sign up %s: %d", name, code)
	}
	return c
}

// post sends JSON (plus optional headers) and decodes the reply into out.
func (c *client) post(path string, body any, headers map[string]string, out any) int {
	c.e.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", c.e.srv.URL+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.e.t.Errorf("POST %s: %v", path, err)
		return 0
	}
	defer res.Body.Close()
	if out != nil {
		_ = json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

func (c *client) get(path string, out any) int {
	c.e.t.Helper()
	res, err := c.http.Get(c.e.srv.URL + path)
	if err != nil {
		c.e.t.Fatalf("GET %s: %v", path, err)
	}
	defer res.Body.Close()
	if out != nil {
		_ = json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

// offerWithStock returns a not-yet-used offer and trims its free keys to
// exactly n (extra free keys are deleted), so tests know the precise stock.
func (e *env) offerWithStock(n int) int64 {
	e.t.Helper()
	var offerID int64
	err := e.db.QueryRow(`
		SELECT offer_id FROM keys WHERE status = 'available' AND offer_id <> ALL($2::bigint[])
		GROUP BY offer_id HAVING count(*) >= $1 ORDER BY offer_id LIMIT 1`, n, pq.Array(e.used)).Scan(&offerID)
	if err != nil {
		e.t.Fatalf("find offer with %d keys: %v", n, err)
	}
	e.used = append(e.used, offerID)
	_, err = e.db.Exec(`
		DELETE FROM keys WHERE offer_id = $1 AND status = 'available'
		  AND id NOT IN (SELECT id FROM keys WHERE offer_id = $1 AND status = 'available' ORDER BY id LIMIT $2)`, offerID, n)
	if err != nil {
		e.t.Fatal(err)
	}
	return offerID
}

func (e *env) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.QueryRow(query, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", query, err)
	}
	return n
}

type apiErr struct {
	Error struct{ Code, Message string } `json:"error"`
}

func items(pairs ...int64) []map[string]int64 {
	var out []map[string]int64
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, map[string]int64{"offer_id": pairs[i], "quantity": pairs[i+1]})
	}
	return out
}

// remarshal converts a decoded JSON map into a typed struct.
func remarshal(in any, out any) {
	b, _ := json.Marshal(in)
	_ = json.Unmarshal(b, out)
}
