package api

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
	"github.com/MustardSeedNetworks/niac-go/internal/library"

	"github.com/MustardSeedNetworks/roots/pkg/csrf"

	"github.com/MustardSeedNetworks/niac-go/internal/api/ratelimit"

	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
)

// newTestServerWithAuth creates a test server with auth and rate
// limiting initialized. Returns (server, tmpDir, bearerToken). The
// CSRF token for the bearer is minted via the manager and exposed via
// testCSRFToken(server, bearerToken) so each test case can request a
// token for the session it's exercising (#1257 per-session CSRF).
func newTestServerWithAuth(t *testing.T) (*Server, string, string) {
	t.Helper()
	server, tmpDir := newTestServer(t)

	// Initialize server components
	server.rateLimiter = ratelimit.New(DefaultRateLimit, DefaultBurst)
	server.csrf = csrf.NewManager()
	t.Cleanup(server.csrf.Stop)

	// Generate auth token. Wave 2: seed the tokenstore.TokenStore directly. The
	// cfg.Token field is left set so the legacy Wave 1 gate code path
	// (server.go:enforceNonLoopbackAuthGate) sees a configured-auth
	// state even though the middleware reads from s.tokens.
	token := generateTestToken()
	server.cfg.Token = token
	server.SetTokens([]tokenstore.ScopedToken{{Value: token, Scope: tokenstore.ScopeReadWrite}})

	return server, tmpDir, token
}

// testCSRFToken mints (or fetches) the per-session CSRF token for the
// given bearer so test cases can pass it as X-Csrf-Token. Replaces
// the pre-#1257 testCSRFToken(t, server, token) global the old tests reached for.
func testCSRFToken(t *testing.T, server *Server, bearer string) string {
	t.Helper()
	tok, err := server.csrf.GetOrCreate(csrf.SessionKey(bearer))
	if err != nil {
		t.Fatalf("mint test CSRF token: %v", err)
	}

	return tok
}

// TestCSRF_TokenValidation verifies CSRF token validation works correctly.
func TestCSRF_TokenValidation(t *testing.T) {
	server, tmpDir, token := newTestServerWithAuth(t)

	defer func() { _ = os.RemoveAll(tmpDir) }()

	// Test valid CSRF token on protected endpoint
	reqBody := strings.NewReader(`{"packetsThreshold":1000}`)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/alerts", reqBody)
	req.Header.Set("If-Match", anyRevision)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()

	handler := auth.Middleware(server.authDeps(), csrf.Protect(server.csrf, errorFunc, server.handleAlerts))
	handler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Valid CSRF token should be accepted, got status: %d", w.Code)
	}
}

// TestCSRF_InvalidTokenRejection verifies invalid CSRF tokens are rejected.
func TestCSRF_InvalidTokenRejection(t *testing.T) {
	server, tmpDir, token := newTestServerWithAuth(t)

	defer func() { _ = os.RemoveAll(tmpDir) }()

	// Try to use an invalid CSRF token
	reqBody := strings.NewReader(`{"packetsThreshold":1000}`)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/alerts", reqBody)
	req.Header.Set("If-Match", anyRevision)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Csrf-Token", "invalid-token-12345")
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()

	handler := auth.Middleware(server.authDeps(), csrf.Protect(server.csrf, errorFunc, server.handleAlerts))
	handler(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Invalid CSRF token should be rejected with 403, got: %d", w.Code)
	}
}

// TestCSRF_MissingTokenRejection verifies missing CSRF tokens are rejected.
func TestCSRF_MissingTokenRejection(t *testing.T) {
	server, tmpDir, token := newTestServerWithAuth(t)

	defer func() { _ = os.RemoveAll(tmpDir) }()

	// Try to make a state-changing request without CSRF token
	reqBody := strings.NewReader(`{"packetsThreshold":1000}`)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/alerts", reqBody)
	req.Header.Set("If-Match", anyRevision)
	req.Header.Set("Authorization", "Bearer "+token)
	// Deliberately omit X-CSRF-Token header
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()

	handler := auth.Middleware(server.authDeps(), csrf.Protect(server.csrf, errorFunc, server.handleAlerts))
	handler(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("Missing CSRF token should be rejected with 403, got: %d", w.Code)
	}
}

// TestAuth_ValidToken verifies valid authentication tokens are accepted.
func TestAuth_ValidToken(t *testing.T) {
	server, tmpDir, token := newTestServerWithAuth(t)

	defer func() { _ = os.RemoveAll(tmpDir) }()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/stats", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	w := httptest.NewRecorder()

	handler := auth.Middleware(server.authDeps(), server.handleStats)
	handler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Valid token should be accepted, got status: %d", w.Code)
	}
}

// TestAuth_InvalidTokenRejection verifies invalid tokens are rejected.
func TestAuth_InvalidToken(t *testing.T) {
	server, tmpDir, _ := newTestServerWithAuth(t)

	defer func() { _ = os.RemoveAll(tmpDir) }()

	// Use a different invalid token
	req := httptest.NewRequest(http.MethodGet, "/api/v1/stats", nil)
	req.Header.Set("Authorization", "Bearer invalid-token-xyz")

	w := httptest.NewRecorder()

	handler := auth.Middleware(server.authDeps(), server.handleStats)
	handler(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Invalid token should be rejected with 401, got: %d", w.Code)
	}
}

// TestAuth_MissingToken verifies requests without tokens are rejected.
func TestAuth_MissingToken(t *testing.T) {
	server, tmpDir, _ := newTestServerWithAuth(t)

	defer func() { _ = os.RemoveAll(tmpDir) }()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/stats", nil)
	// Deliberately omit Authorization header
	w := httptest.NewRecorder()

	handler := auth.Middleware(server.authDeps(), server.handleStats)
	handler(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Missing token should be rejected with 401, got: %d", w.Code)
	}
}

// TestPanicRecovery_NilPointerPanic verifies a handler panic is answered in
// niac's JSON error envelope: the registrar recovers it, and the envelope is
// the error function niac hands the registrar.
func TestPanicRecovery_NilPointerPanic(t *testing.T) {
	panicHandler := func(_ http.ResponseWriter, _ *http.Request) {
		panic("intentional panic for testing recovery middleware")
	}

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()

	handler := throughRegistrar(nil, panicHandler)
	handler(w, req)

	// Should recover and return 500
	if w.Code != http.StatusInternalServerError {
		t.Errorf("Panic should be recovered with 500, got: %d", w.Code)
	}

	// Response should be JSON error
	var response apierr.Body
	err := json.NewDecoder(w.Body).Decode(&response)
	if err != nil {
		t.Fatalf("Failed to decode error response: %v", err)
	}

	if response.Code != apierr.Internal || response.RequestID == "" {
		t.Errorf("Expected code internal with a request ID, got: %+v", response)
	}
}

// TestGetClientIP_DirectConnection verifies IP extraction from direct connections.
func TestGetClientIP_DirectConnection(t *testing.T) {
	srv := serverWithTrustedProxies(t, "")
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "192.168.1.100:54321"

	if ip := srv.clientIP(req); ip != "192.168.1.100" {
		t.Errorf("Expected IP 192.168.1.100, got: %s", ip)
	}
}

// TestGetClientIP_XForwardedFor pins the chain semantics at the security
// boundary: a listed proxy is believed, and the left-most entry — the one the
// client itself controls — is not the answer.
func TestGetClientIP_XForwardedFor(t *testing.T) {
	srv := serverWithTrustedProxies(t, "10.0.0.0/8")
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "10.0.0.1:54321"
	req.Header.Set("X-Forwarded-For", "203.0.113.5, 198.51.100.1")

	if ip := srv.clientIP(req); ip != "198.51.100.1" {
		t.Errorf("Expected IP 198.51.100.1, got: %s", ip)
	}
}

// TestGetClientIP_XRealIP verifies X-Real-IP is read from a listed proxy and
// ignored from a private peer that is not one.
func TestGetClientIP_XRealIP(t *testing.T) {
	srv := serverWithTrustedProxies(t, "10.0.0.0/8")
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "10.0.0.1:54321"
	req.Header.Set("X-Real-IP", "203.0.113.10")

	if ip := srv.clientIP(req); ip != "203.0.113.10" {
		t.Errorf("Expected IP 203.0.113.10, got: %s", ip)
	}

	unlisted := serverWithTrustedProxies(t, "")
	if ip := unlisted.clientIP(req); ip != "10.0.0.1" {
		t.Errorf("Expected the socket address 10.0.0.1 from an unlisted peer, got: %s", ip)
	}
}

// TestAlertConfig_ConcurrentUpdates verifies concurrent alert config updates don't race (SECURITY FIX #2.8.1).
func TestAlertConfig_ConcurrentUpdates(t *testing.T) {
	server, tmpDir, token := newTestServerWithAuth(t)

	defer func() { _ = os.RemoveAll(tmpDir) }()

	// Concurrently update alert config multiple times
	const numUpdates = 10

	var wg sync.WaitGroup

	for i := range numUpdates {
		wg.Add(1)

		go func(threshold int) {
			defer wg.Done()

			reqBody := fmt.Sprintf(`{"packetsThreshold":%d}`, threshold*1000)
			req := httptest.NewRequest(http.MethodPut, "/api/v1/alerts", strings.NewReader(reqBody))
			req.Header.Set("If-Match", anyRevision)
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
			req.Header.Set("Content-Type", "application/json")

			w := httptest.NewRecorder()

			handler := auth.Middleware(server.authDeps(), csrf.Protect(server.csrf, errorFunc, server.handleAlerts))
			handler(w, req)

			if w.Code != http.StatusOK {
				t.Errorf("Alert update failed with status: %d", w.Code)
			}
		}(i)
	}

	wg.Wait()

	// Verify server is still functional
	req := httptest.NewRequest(http.MethodGet, "/api/v1/alerts", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	w := httptest.NewRecorder()

	handler := auth.Middleware(server.authDeps(), server.handleAlerts)
	handler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Final alert GET failed with status: %d", w.Code)
	}
}

// TestAlertConfig_NoDoubleClose verifies alert channel doesn't panic on double close (SECURITY FIX #2.8.1).
func TestAlertConfig_NoDoubleClose(t *testing.T) {
	server, tmpDir, token := newTestServerWithAuth(t)

	defer func() { _ = os.RemoveAll(tmpDir) }()

	// Enable alerts
	reqBody := `{"packetsThreshold":1000}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/alerts", strings.NewReader(reqBody))
	req.Header.Set("If-Match", anyRevision)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()

	handler := auth.Middleware(server.authDeps(), csrf.Protect(server.csrf, errorFunc, server.handleAlerts))
	handler(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Failed to enable alerts: %d", w.Code)
	}

	// Update alerts multiple times rapidly (triggers stop/start of goroutine)
	for i := range 5 {
		reqBody = fmt.Sprintf(`{"packetsThreshold":%d}`, (i+1)*1000)
		req = httptest.NewRequest(http.MethodPut, "/api/v1/alerts", strings.NewReader(reqBody))
		req.Header.Set("If-Match", anyRevision)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
		req.Header.Set("Content-Type", "application/json")

		w = httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Failed to update alerts iteration %d: %d", i, w.Code)
		}
	}

	// Disable alerts (should cleanly close channel)
	reqBody = `{"packetsThreshold":0}`
	req = httptest.NewRequest(http.MethodPut, "/api/v1/alerts", strings.NewReader(reqBody))
	req.Header.Set("If-Match", anyRevision)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
	req.Header.Set("Content-Type", "application/json")

	w = httptest.NewRecorder()

	handler(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Failed to disable alerts: %d", w.Code)
	}
	// No panic should occur
}

// TestAlertConfig_GoroutineCleanup verifies alert goroutines are cleaned up properly (SECURITY FIX #98).
func TestAlertConfig_GoroutineCleanup(t *testing.T) {
	server, tmpDir, token := newTestServerWithAuth(t)

	defer func() { _ = os.RemoveAll(tmpDir) }()

	initialGoroutines := runtime.NumGoroutine()

	// Enable and disable alerts multiple times
	for range 10 {
		// Enable
		reqBody := `{"packetsThreshold":1000}`
		req := httptest.NewRequest(http.MethodPut, "/api/v1/alerts", strings.NewReader(reqBody))
		req.Header.Set("If-Match", anyRevision)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()

		handler := auth.Middleware(server.authDeps(), csrf.Protect(server.csrf, errorFunc, server.handleAlerts))
		handler(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Failed to enable alerts: %d", w.Code)
		}

		// Disable
		reqBody = `{"packetsThreshold":0}`
		req = httptest.NewRequest(http.MethodPut, "/api/v1/alerts", strings.NewReader(reqBody))
		req.Header.Set("If-Match", anyRevision)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
		req.Header.Set("Content-Type", "application/json")

		w = httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Failed to disable alerts: %d", w.Code)
		}
	}

	// Give goroutines time to exit
	time.Sleep(100 * time.Millisecond)

	finalGoroutines := runtime.NumGoroutine()

	// Allow for some variance but ensure we don't have a goroutine leak
	// We expect at most a few more goroutines than we started with
	if finalGoroutines > initialGoroutines+5 {
		t.Errorf("Possible goroutine leak: started with %d, ended with %d", initialGoroutines, finalGoroutines)
	}
}

// Helper function to generate test authentication tokens.
func generateTestToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)

	return base64.URLEncoding.EncodeToString(b)
}

// TestCSRFWiring_LibraryNetworks is the #740 regression test
// (extended for #897 L4's library-networks unification): it drives
// requests through the real route table (apiHandler) to prove the
// library-networks mutating endpoints actually have csrfProtect in their
// middleware chain. A POST without the X-Csrf-Token header must be
// rejected with 403 — if someone removes csrfProtect from routes.go, this
// fails.
func TestCSRFWiring_LibraryNetworks(t *testing.T) {
	server, _, token := newTestServerWithAuth(t)
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open library: %v", err)
	}
	server.library = lib
	// The library routes chain through writeRateLimit, whose limiter
	// newTestServerWithAuth doesn't initialize — set it so the full mux
	// chain doesn't nil-panic before reaching csrfProtect.
	server.writeLimiter = ratelimit.New(WriteRateLimit, WriteBurst)
	mux := server.apiHandler()

	for _, path := range []string{"/api/v1/library/networks"} {
		t.Run("POST "+path+" without CSRF -> 403", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, path,
				bytes.NewReader([]byte(`{"name":"x","content":"y"}`)))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			// Deliberately NO X-Csrf-Token.
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Errorf("%s without CSRF: status = %d, want 403 (csrfProtect missing from route?)",
					path, rec.Code)
			}
		})

		t.Run("POST "+path+" with CSRF -> not 403", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, path,
				bytes.NewReader([]byte(`{"name":"x","content":"y"}`)))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			// We don't assert 200 (the body may be rejected by handler
			// validation) — only that CSRF did not block it.
			if rec.Code == http.StatusForbidden {
				t.Errorf("%s with valid CSRF still 403: %s", path, rec.Body.String())
			}
		})
	}
}

// Every response, an unauthenticated one included, carries the fleet's
// hardening headers, and a page on another origin is refused rather than
// answered without CORS headers (roots route.SecurityHeaders and route.CORS).
func TestBrowserPolicyCoversEveryResponse(t *testing.T) {
	server, _, _ := newTestServerWithAuth(t)
	mux := server.apiHandler()

	cases := []struct {
		name   string
		origin string
		want   int
	}{
		{"no origin", "", http.StatusUnauthorized},
		{"same origin", "http://example.com", http.StatusUnauthorized},
		{"other origin", "http://attacker.example", http.StatusForbidden},
		{"sandboxed frame", "null", http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d", rec.Code, tc.want)
			}
			for header, want := range map[string]string{
				"Content-Security-Policy": contentSecurityPolicy,
				"X-Content-Type-Options":  "nosniff",
				"X-Frame-Options":         "DENY",
				"Referrer-Policy":         "no-referrer",
				"Cache-Control":           "no-store",
			} {
				if got := rec.Header().Get(header); got != want {
					t.Errorf("%s = %q, want %q", header, got, want)
				}
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("Access-Control-Allow-Origin = %q, want none: niac admits no other origin", got)
			}
		})
	}
}
