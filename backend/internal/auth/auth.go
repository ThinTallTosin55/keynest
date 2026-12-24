// Package auth handles sign-up, sign-in, sign-out and sessions.
//
// A session is a random 32-byte token in an httpOnly cookie. The database only
// stores SHA-256(token), so someone who reads the sessions table still cannot
// sign in as anyone. Sign-out deletes the row, so the session really ends.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/keynest/backend/internal/httpx"
	"github.com/lib/pq"
)

const (
	CookieName  = "kn_session"
	sessionTTL  = 30 * 24 * time.Hour
	minPassword = 8
	maxPassword = 128 // PBKDF2 cost grows with input length; cap it
)

type Handler struct {
	db      *sql.DB
	limiter *failLimiter
}

func New(db *sql.DB) *Handler {
	return &Handler{db: db, limiter: newFailLimiter(5, 15*time.Minute)}
}

// User is what the API exposes about the signed-in user.
type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// SignUp handles POST /api/auth/signup.
func (h *Handler) SignUp(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if !httpx.DecodeJSON(w, r, &c) {
		return
	}
	email, ok := normalizeEmail(c.Email)
	if !ok {
		httpx.Fail(w, http.StatusBadRequest, "bad_email", "Enter a valid email address.")
		return
	}
	if n := utf8.RuneCountInString(c.Password); n < minPassword || n > maxPassword {
		httpx.Fail(w, http.StatusBadRequest, "bad_password", "Password must be 8 to 128 characters.")
		return
	}
	hash, err := HashPassword(c.Password)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}

	var u User
	err = h.db.QueryRowContext(r.Context(),
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id, email`, email, hash).Scan(&u.ID, &u.Email)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" { // unique_violation
		httpx.Fail(w, http.StatusConflict, "email_taken", "An account with this email already exists.")
		return
	}
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if err := h.startSession(w, r, u.ID); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]User{"user": u})
}

// SignIn handles POST /api/auth/signin. Unknown email and wrong password get
// the same message and take the same time, so neither reveals which emails exist.
func (h *Handler) SignIn(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if !httpx.DecodeJSON(w, r, &c) {
		return
	}
	email, _ := normalizeEmail(c.Email)
	if len(c.Password) > maxPassword*4 { // bytes, generous for multi-byte runes
		httpx.Fail(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect.")
		return
	}
	if h.limiter.blocked(email) {
		httpx.Fail(w, http.StatusTooManyRequests, "too_many_attempts", "Too many failed sign-ins. Try again in 15 minutes.")
		return
	}

	var u User
	var stored string
	err := h.db.QueryRowContext(r.Context(),
		`SELECT id, email, password_hash FROM users WHERE email = $1`, email).Scan(&u.ID, &u.Email, &stored)
	if errors.Is(err, sql.ErrNoRows) {
		stored = dummyHash() // keep timing equal to a real check
	} else if err != nil {
		httpx.Internal(w, r, err)
		return
	}

	match, verr := VerifyPassword(c.Password, stored)
	// A malformed hash (e.g. the locked sales-history account's "!") just fails.
	if err != nil || verr != nil || !match {
		h.limiter.fail(email)
		httpx.Fail(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect.")
		return
	}
	h.limiter.reset(email)
	if err := h.startSession(w, r, u.ID); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]User{"user": u})
}

// SignOut handles POST /api/auth/signout: deletes the session and the cookie.
func (h *Handler) SignOut(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		if _, err := h.db.ExecContext(r.Context(), `DELETE FROM sessions WHERE token_hash = $1`, hashToken(c.Value)); err != nil {
			httpx.Internal(w, r, err)
			return
		}
	}
	http.SetCookie(w, sessionCookie(r, "", -1))
	w.WriteHeader(http.StatusNoContent)
}

// Me handles GET /api/auth/me: who is signed in (401 if nobody).
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]User{"user": *UserFrom(r.Context())})
}

// ---- Sessions ---------------------------------------------------------------

func (h *Handler) startSession(w http.ResponseWriter, r *http.Request, userID int64) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	if _, err := h.db.ExecContext(r.Context(),
		`INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		userID, hashToken(token), time.Now().Add(sessionTTL)); err != nil {
		return err
	}
	http.SetCookie(w, sessionCookie(r, token, int(sessionTTL.Seconds())))
	return nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// sessionCookie: httpOnly (JavaScript cannot read it, so XSS cannot steal it),
// SameSite=Lax (not sent on cross-site POSTs), Secure whenever the request
// came over HTTPS. Behind Render's proxy that shows up as X-Forwarded-Proto.
func sessionCookie(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode,
	}
}

// ---- Middleware -------------------------------------------------------------

type ctxKey struct{}

// UserFrom returns the signed-in user put in the context by RequireUser.
func UserFrom(ctx context.Context) *User {
	u, _ := ctx.Value(ctxKey{}).(*User)
	return u
}

// RequireUser rejects requests without a valid, unexpired session with 401.
func (h *Handler) RequireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(CookieName)
		if err != nil || c.Value == "" {
			httpx.Fail(w, http.StatusUnauthorized, "not_signed_in", "Please sign in to continue.")
			return
		}
		var u User
		err = h.db.QueryRowContext(r.Context(), `
			SELECT u.id, u.email FROM sessions s JOIN users u ON u.id = s.user_id
			WHERE s.token_hash = $1 AND s.expires_at > now()`, hashToken(c.Value)).Scan(&u.ID, &u.Email)
		if errors.Is(err, sql.ErrNoRows) {
			http.SetCookie(w, sessionCookie(r, "", -1)) // clear a dead cookie
			httpx.Fail(w, http.StatusUnauthorized, "not_signed_in", "Your session has ended. Please sign in again.")
			return
		}
		if err != nil {
			httpx.Internal(w, r, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, &u)))
	}
}

// normalizeEmail trims and lowercases, and checks the address parses as
// "local@domain" with a dot in the domain.
func normalizeEmail(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > 254 {
		return "", false
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return "", false
	}
	at := strings.LastIndexByte(s, '@')
	return s, at > 0 && strings.Contains(s[at+1:], ".")
}
