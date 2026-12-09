package ratelimit

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	frl "github.com/MustardSeedNetworks/foundation/pkg/ratelimit"
)

func peerIP(r *http.Request) string { return r.RemoteAddr }

func writeErr(w http.ResponseWriter, _ *http.Request, status int, code, _ string) {
	w.Header().Set("X-Code", code)
	w.WriteHeader(status)
}

func TestWrappersRefuseWithTheirCodeAndRetryAfter(t *testing.T) {
	type wrapper func(*Limiter, *slog.Logger, ClientIPFunc, ErrorFunc, http.HandlerFunc) http.HandlerFunc

	tests := []struct {
		name   string
		wrap   wrapper
		method string
		code   string
	}{
		{"upload", Upload, http.MethodPost, "upload_rate_limit_exceeded"},
		{"write", Write, http.MethodPost, "write_rate_limit_exceeded"},
		{"walk", Walk, http.MethodGet, "walk_rate_limit_exceeded"},
		{"file", File, http.MethodGet, "file_rate_limit_exceeded"},
		{"auth", Auth, http.MethodGet, "auth_rate_limit_exceeded"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := slog.New(slog.DiscardHandler)
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
			h := tt.wrap(New(1, 1), logger, peerIP, writeErr, next)

			serve := func(remote string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(tt.method, "/x", nil)
				req.RemoteAddr = remote
				rec := httptest.NewRecorder()
				h(rec, req)

				return rec
			}

			if rec := serve("192.0.2.1"); rec.Code != http.StatusOK {
				t.Fatalf("first request = %d, want 200", rec.Code)
			}
			rec := serve("192.0.2.1")
			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("second request = %d, want 429", rec.Code)
			}
			if got := rec.Header().Get("X-Code"); got != tt.code {
				t.Errorf("code = %q, want %q", got, tt.code)
			}
			if got := rec.Header().Get("Retry-After"); got != "1" {
				t.Errorf("Retry-After = %q, want 1", got)
			}
			if other := serve("192.0.2.2"); other.Code != http.StatusOK {
				t.Errorf("a different client = %d, want its own bucket", other.Code)
			}
		})
	}
}

func TestWriteMetersOnlyStateChangingMethods(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h := Write(New(1, 1), logger, peerIP, writeErr, next)

	for range 3 {
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.RemoteAddr = "192.0.2.1"
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET = %d, want unmetered 200", rec.Code)
		}
	}
}

func TestRefuseRoundsRetryAfterUpToWholeSeconds(t *testing.T) {
	tests := []struct {
		after time.Duration
		want  string
	}{
		{0, "1"},
		{time.Millisecond, "1"},
		{time.Second, "1"},
		{1001 * time.Millisecond, "2"},
		{90 * time.Second, "90"},
	}

	for _, tt := range tests {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		Refuse(rec, req, writeErr, frl.Decision{RetryAfter: tt.after}, "c", "m")
		if got := rec.Header().Get("Retry-After"); got != tt.want {
			t.Errorf("RetryAfter %s -> %q, want %q", tt.after, got, tt.want)
		}
		if rec.Code != http.StatusTooManyRequests {
			t.Errorf("status = %d, want 429", rec.Code)
		}
	}
}
