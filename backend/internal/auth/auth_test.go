package auth_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/keynest/backend/internal/app"
	"github.com/keynest/backend/internal/auth"
	"github.com/keynest/backend/internal/testdb"
)

func TestMain(m *testing.M) {
	auth.PasswordIterations = 1000 // fast tests; the real value is checked in TestRealIterations
	os.Exit(m.Run())
}

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newClient(t *testing.T, srv *httptest.Server) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: srv.URL, http: &http.Client{Jar: jar}}
}

// post sends JSON and decodes the response into out (if non-nil). Returns the status.
func (c *client) post(path string, body any, out any) int {
	c.t.Helper()
	b, _ := json.Marshal(body)
	res, err := c.http.Post(c.base+path, "application/json", bytes.NewReader(b))
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		_ = json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

func (c *client) get(path string, out any) int {
	c.t.Helper()
	res, err := c.http.Get(c.base + path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		_ = json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

type errBody struct {
	Error struct{ Code, Message string } `json:"error"`
}

func TestSignUpSignInSignOut(t *testing.T) {
	conn := testdb.New(t)
	srv := httptest.NewServer(app.Routes(conn))
	defer srv.Close()
	c := newClient(t, srv)

	if code := c.get("/api/auth/me", nil); code != 401 {
		t.Fatalf("me before sign-up: %d, want 401", code)
	}

	// Email is normalised: trimmed and lowercased.
	var res struct{ User auth.User }
	if code := c.post("/api/auth/signup", map[string]string{"email": "  Buyer@Example.com ", "password": "correct horse"}, &res); code != 201 {
		t.Fatalf("signup: %d", code)
	}
	if res.User.Email != "buyer@example.com" {
		t.Errorf("email = %q, want lowercased", res.User.Email)
	}
	if code := c.get("/api/auth/me", &res); code != 200 || res.User.Email != "buyer@example.com" {
		t.Fatalf("me after sign-up: %d %+v", code, res.User)
	}

	// The cookie is httpOnly + SameSite=Lax, and the DB stores only its hash.
	u, _ := http.NewRequest("GET", srv.URL, nil)
	cookies := c.http.Jar.Cookies(u.URL)
	if len(cookies) != 1 {
		t.Fatalf("want 1 cookie, got %d", len(cookies))
	}
	var stored int
	conn.QueryRow(`SELECT count(*) FROM sessions WHERE token_hash = $1::bytea`, []byte(cookies[0].Value)).Scan(&stored)
	if stored != 0 {
		t.Error("raw session token found in the database")
	}

	// Sign out ends the session server-side.
	if code := c.post("/api/auth/signout", map[string]string{}, nil); code != 204 {
		t.Fatalf("signout: %d", code)
	}
	if code := c.get("/api/auth/me", nil); code != 401 {
		t.Errorf("me after sign-out: %d, want 401", code)
	}

	// Sign in again with different case.
	if code := c.post("/api/auth/signin", map[string]string{"email": "BUYER@example.com", "password": "correct horse"}, &res); code != 200 {
		t.Fatalf("signin: %d", code)
	}
	if code := c.get("/api/auth/me", nil); code != 200 {
		t.Errorf("me after sign-in: %d", code)
	}
}

func TestCookieFlags(t *testing.T) {
	srv := httptest.NewServer(app.Routes(testdb.New(t)))
	defer srv.Close()
	b, _ := json.Marshal(map[string]string{"email": "flags@example.com", "password": "password123"})
	req, _ := http.NewRequest("POST", srv.URL+"/api/auth/signup", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", "https") // what Render sends in production
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	set := res.Header.Get("Set-Cookie")
	for _, want := range []string{"HttpOnly", "Secure", "SameSite=Lax", "Path=/"} {
		if !strings.Contains(set, want) {
			t.Errorf("Set-Cookie %q is missing %s", set, want)
		}
	}
}

func TestSignUpValidation(t *testing.T) {
	srv := httptest.NewServer(app.Routes(testdb.New(t)))
	defer srv.Close()
	c := newClient(t, srv)

	cases := []struct {
		email, password, wantCode string
		wantStatus                int
	}{
		{"not-an-email", "password123", "bad_email", 400},
		{"a@b", "password123", "bad_email", 400},
		{"ok@example.com", "short", "bad_password", 400},
		{"ok@example.com", strings.Repeat("x", 129), "bad_password", 400},
	}
	for _, tc := range cases {
		var e errBody
		if code := c.post("/api/auth/signup", map[string]string{"email": tc.email, "password": tc.password}, &e); code != tc.wantStatus || e.Error.Code != tc.wantCode {
			t.Errorf("%q/%d chars: got %d %s, want %d %s", tc.email, len(tc.password), code, e.Error.Code, tc.wantStatus, tc.wantCode)
		}
	}

	c.post("/api/auth/signup", map[string]string{"email": "dupe@example.com", "password": "password123"}, nil)
	var e errBody
	if code := c.post("/api/auth/signup", map[string]string{"email": "DUPE@example.com", "password": "password123"}, &e); code != 409 || e.Error.Code != "email_taken" {
		t.Errorf("duplicate email: %d %s, want 409 email_taken", code, e.Error.Code)
	}
}

func TestSignInDoesNotRevealEmails(t *testing.T) {
	srv := httptest.NewServer(app.Routes(testdb.New(t)))
	defer srv.Close()
	c := newClient(t, srv)
	c.post("/api/auth/signup", map[string]string{"email": "real@example.com", "password": "password123"}, nil)

	var wrongPw, unknown errBody
	s1 := c.post("/api/auth/signin", map[string]string{"email": "real@example.com", "password": "nope-nope"}, &wrongPw)
	s2 := c.post("/api/auth/signin", map[string]string{"email": "ghost@example.com", "password": "nope-nope"}, &unknown)
	if s1 != 401 || s2 != 401 || wrongPw.Error != unknown.Error {
		t.Errorf("wrong password (%d %+v) and unknown email (%d %+v) must look identical", s1, wrongPw.Error, s2, unknown.Error)
	}

	// The locked sales-history seed account can never sign in.
	if code := c.post("/api/auth/signin", map[string]string{"email": "sales-history@keynest.invalid", "password": "!"}, nil); code != 401 {
		t.Errorf("locked account sign-in: %d, want 401", code)
	}
}

func TestSignInLimiter(t *testing.T) {
	srv := httptest.NewServer(app.Routes(testdb.New(t)))
	defer srv.Close()
	c := newClient(t, srv)
	c.post("/api/auth/signup", map[string]string{"email": "target@example.com", "password": "password123"}, nil)

	for i := range 5 {
		if code := c.post("/api/auth/signin", map[string]string{"email": "target@example.com", "password": "guess"}, nil); code != 401 {
			t.Fatalf("attempt %d: %d, want 401", i+1, code)
		}
	}
	// Blocked now, even with the right password.
	var e errBody
	if code := c.post("/api/auth/signin", map[string]string{"email": "target@example.com", "password": "password123"}, &e); code != 429 {
		t.Errorf("6th attempt: %d %s, want 429", code, e.Error.Code)
	}
	// Other emails are unaffected.
	c.post("/api/auth/signup", map[string]string{"email": "other@example.com", "password": "password123"}, nil)
	if code := c.post("/api/auth/signin", map[string]string{"email": "other@example.com", "password": "password123"}, nil); code != 200 {
		t.Errorf("other email: %d, want 200", code)
	}
}

func TestWritesRequireJSON(t *testing.T) {
	srv := httptest.NewServer(app.Routes(testdb.New(t)))
	defer srv.Close()
	// What a forged cross-site HTML form would send.
	res, err := http.Post(srv.URL+"/api/auth/signup", "application/x-www-form-urlencoded",
		strings.NewReader("email=x%40example.com&password=password123"))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("form post: %d, want 415", res.StatusCode)
	}
}

func TestExpiredSessionRejected(t *testing.T) {
	conn := testdb.New(t)
	srv := httptest.NewServer(app.Routes(conn))
	defer srv.Close()
	c := newClient(t, srv)
	c.post("/api/auth/signup", map[string]string{"email": "old@example.com", "password": "password123"}, nil)
	conn.Exec(`UPDATE sessions SET expires_at = now() - interval '1 minute'`)
	if code := c.get("/api/auth/me", nil); code != 401 {
		t.Errorf("expired session: %d, want 401", code)
	}
}

func TestPasswordHash(t *testing.T) {
	h1, _ := auth.HashPassword("same password")
	h2, _ := auth.HashPassword("same password")
	if h1 == h2 {
		t.Error("same password gave the same hash: salt is missing")
	}
	parts := strings.Split(h1, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" {
		t.Fatalf("unexpected format %q", h1)
	}
	if salt, _ := base64.RawStdEncoding.DecodeString(parts[2]); len(salt) != 16 {
		t.Errorf("salt is %d bytes, want 16", len(salt))
	}
	if ok, _ := auth.VerifyPassword("same password", h1); !ok {
		t.Error("correct password rejected")
	}
	if ok, _ := auth.VerifyPassword("Same password", h1); ok {
		t.Error("wrong password accepted")
	}
	if _, err := auth.VerifyPassword("x", "!"); err == nil {
		t.Error("malformed hash not reported")
	}
}

// TestRealIterations hashes with the production work factor once, so the real
// setting is exercised and its cost is visible in `go test -v` output.
func TestRealIterations(t *testing.T) {
	old := auth.PasswordIterations
	auth.PasswordIterations = 600_000
	defer func() { auth.PasswordIterations = old }()

	start := time.Now()
	h, err := auth.HashPassword("production cost")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("one 600,000-iteration hash took %s", time.Since(start).Round(time.Millisecond))
	if !strings.HasPrefix(h, "pbkdf2_sha256$600000$") {
		t.Errorf("hash does not record 600000 iterations: %q", h)
	}
	if ok, _ := auth.VerifyPassword("production cost", h); !ok {
		t.Error("verify failed at production cost")
	}
}
