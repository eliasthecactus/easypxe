package auth

import (
	"net/http/httptest"
	"testing"
)

func TestLoginAndRateLimit(t *testing.T) {
	a := New("admin", "correct horse", true)
	tok, err := a.Login("admin", "correct horse", "1.2.3.4")
	if err != nil || !a.Valid(tok) {
		t.Fatalf("login failed: %v", err)
	}
	a.Logout(tok)
	if a.Valid(tok) {
		t.Fatal("token valid after logout")
	}
	for i := 0; i < maxFails; i++ {
		if _, err := a.Login("admin", "wrong", "5.6.7.8"); err != ErrInvalid {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if _, err := a.Login("admin", "correct horse", "5.6.7.8"); err != ErrRateLimited {
		t.Fatalf("expected rate limit, got %v", err)
	}
	if _, err := a.Login("admin", "correct horse", "9.9.9.9"); err != nil {
		t.Fatalf("other IP must not be limited: %v", err)
	}
}

func TestCSRF(t *testing.T) {
	r := httptest.NewRequest("POST", "/api/x", nil)
	if CSRFOK(r) {
		t.Fatal("POST without header accepted")
	}
	r.Header.Set(CSRFHeader, "1")
	if !CSRFOK(r) {
		t.Fatal("POST with header rejected")
	}
	if !CSRFOK(httptest.NewRequest("GET", "/api/x", nil)) {
		t.Fatal("GET rejected")
	}
}
