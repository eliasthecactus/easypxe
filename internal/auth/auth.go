// Package auth: one admin account from the environment, cookie sessions,
// a login rate limit and a CSRF header check.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"
)

const (
	CookieName = "easypxe_session"
	CSRFHeader = "X-Easypxe" // must be present on every API write
	sessionTTL = 12 * time.Hour
	maxFails   = 10
	failWindow = 15 * time.Minute
)

var (
	ErrInvalid     = errors.New("wrong user name or password")
	ErrRateLimited = errors.New("too many failed logins, try again later")
)

type Auth struct {
	userHash, passHash [32]byte
	secure             bool

	mu       sync.Mutex
	sessions map[string]time.Time // token -> expiry
	fails    map[string][]time.Time
	now      func() time.Time
}

// New creates the authenticator. secure marks cookies Secure (HTTPS).
func New(user, pass string, secure bool) *Auth {
	return &Auth{
		userHash: sha256.Sum256([]byte(user)), passHash: sha256.Sum256([]byte(pass)),
		secure: secure, sessions: map[string]time.Time{}, fails: map[string][]time.Time{}, now: time.Now,
	}
}

// Login checks the credentials and returns a new session token.
func (a *Auth) Login(user, pass, ip string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	recent := a.fails[ip][:0]
	for _, t := range a.fails[ip] {
		if now.Sub(t) < failWindow {
			recent = append(recent, t)
		}
	}
	a.fails[ip] = recent
	if len(recent) >= maxFails {
		return "", ErrRateLimited
	}
	u, p := sha256.Sum256([]byte(user)), sha256.Sum256([]byte(pass))
	okU := subtle.ConstantTimeCompare(u[:], a.userHash[:])
	okP := subtle.ConstantTimeCompare(p[:], a.passHash[:])
	if okU&okP != 1 {
		a.fails[ip] = append(a.fails[ip], now)
		return "", ErrInvalid
	}
	delete(a.fails, ip)
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	for t, exp := range a.sessions { // drop expired sessions
		if now.After(exp) {
			delete(a.sessions, t)
		}
	}
	a.sessions[tok] = now.Add(sessionTTL)
	return tok, nil
}

func (a *Auth) Valid(tok string) bool {
	if tok == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.sessions[tok]
	if ok && a.now().After(exp) {
		delete(a.sessions, tok)
		return false
	}
	return ok
}

func (a *Auth) Logout(tok string) {
	a.mu.Lock()
	delete(a.sessions, tok)
	a.mu.Unlock()
}

func (a *Auth) SetCookie(w http.ResponseWriter, tok string) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: tok, Path: "/", HttpOnly: true, Secure: a.secure,
		SameSite: http.SameSiteStrictMode, MaxAge: int(sessionTTL.Seconds()),
	})
}

func (a *Auth) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

func Token(r *http.Request) string {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// Require wraps an API handler: valid session, and the CSRF header on writes.
func (a *Auth) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.Valid(Token(r)) {
			writeErr(w, http.StatusUnauthorized, "login required")
			return
		}
		if !CSRFOK(r) {
			writeErr(w, http.StatusForbidden, "missing "+CSRFHeader+" header")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// CSRFOK: safe methods pass; writes need the custom header, which a browser
// only sends cross-site after a CORS preflight that we never allow.
func CSRFOK(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	return r.Header.Get(CSRFHeader) != ""
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
