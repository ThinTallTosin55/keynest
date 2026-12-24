// Package httpx holds small HTTP helpers shared by every feature package.
package httpx

import (
	"encoding/json"
	"log"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

// Error is the JSON shape of every error response: {"error":{"code":..,"message":..}}.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// JSON writes v as a JSON response with the given status.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

// Fail writes a JSON error. code is a stable machine-readable string the
// frontend can switch on; message is for humans.
func Fail(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, map[string]Error{"error": {Code: code, Message: message}})
}

// Internal logs the real error and returns a generic 500, so internals
// (SQL, stack details) never leak to the client.
func Internal(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("ERROR %s %s: %v", r.Method, r.URL.Path, err)
	Fail(w, http.StatusInternalServerError, "internal", "Something went wrong on our side. Please try again.")
}

// DecodeJSON reads a JSON body (max 64 KB) into dst and rejects unknown fields.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		Fail(w, http.StatusBadRequest, "bad_json", "Request body is not valid JSON.")
		return false
	}
	return true
}

// IntParam parses an integer query parameter, falling back to def when absent.
// ok is false when the value is present but not a valid integer.
func IntParam(r *http.Request, name string, def int) (val int, ok bool) {
	s := r.URL.Query().Get(name)
	if s == "" {
		return def, true
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

// statusRecorder captures the status code so the logger can print it.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// jsonIfWrite reports whether a request is either read-only or sends JSON.
//
// CSRF defence in depth (the main one is the SameSite=Lax cookie): a malicious
// page can make the browser submit an HTML form to our API with the user's
// cookie, but a form can only send form or text content types. Sending
// application/json cross-site requires a CORS preflight, which we never
// approve. So requiring JSON on every write blocks forged form posts.
func jsonIfWrite(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	ct := r.Header.Get("Content-Type")
	return ct == "application/json" || strings.HasPrefix(ct, "application/json;")
}

// Middleware wraps a handler with panic recovery, one-line request logging
// and the JSON-only rule for writes.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if p := recover(); p != nil {
				log.Printf("PANIC %s %s: %v\n%s", r.Method, r.URL.Path, p, debug.Stack())
				Fail(rec, http.StatusInternalServerError, "internal", "Something went wrong on our side. Please try again.")
			}
			log.Printf("%s %s %d %s", r.Method, r.URL.RequestURI(), rec.status, time.Since(start).Round(time.Millisecond))
		}()
		rec.Header().Set("X-Content-Type-Options", "nosniff")
		if !jsonIfWrite(r) {
			Fail(rec, http.StatusUnsupportedMediaType, "json_required", "Requests that change data must send JSON.")
			return
		}
		next.ServeHTTP(rec, r)
	})
}
