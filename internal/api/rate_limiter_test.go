package api

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api/ratelimit"
)

// TestRateLimitKeysOnTheClientAddress checks the limiter and the client-address
// policy compose: two clients behind one trusted proxy get separate budgets.
func TestRateLimitKeysOnTheClientAddress(t *testing.T) {
	srv := serverWithTrustedProxies(t, "")
	h := ratelimit.Write(
		ratelimit.New(1, 1), slog.New(slog.DiscardHandler), srv.clientIP, errorFunc,
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) },
	)

	post := func(xff string) int {
		req := httptest.NewRequest(http.MethodPost, "/test", nil)
		req.RemoteAddr = "127.0.0.1:1234"
		req.Header.Set("X-Forwarded-For", xff)
		rec := httptest.NewRecorder()
		h(rec, req)

		if rec.Code == http.StatusTooManyRequests && rec.Header().Get("Retry-After") == "" {
			t.Error("429 carries no Retry-After")
		}

		return rec.Code
	}

	if got := post("203.0.113.1"); got != http.StatusOK {
		t.Fatalf("first client = %d, want 200", got)
	}
	if got := post("203.0.113.1"); got != http.StatusTooManyRequests {
		t.Fatalf("same client again = %d, want 429", got)
	}
	if got := post("203.0.113.2"); got != http.StatusOK {
		t.Errorf("second client = %d, want its own budget", got)
	}
}
