// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"

	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
)

// TestHandleAuthScope_EchoesContextScope proves the UI scope-discovery
// endpoint returns whatever auth() stashed (#762, companion to #743).
func TestHandleAuthScope_EchoesContextScope(t *testing.T) {
	t.Parallel()
	server := createTestServerForMiddleware(t)

	cases := []struct {
		name      string
		stash     tokenstore.TokenScope
		stashed   bool
		wantScope string
	}{
		{"read-only stashed", tokenstore.ScopeReadOnly, true, "read-only"},
		{"read-write stashed", tokenstore.ScopeReadWrite, true, "read-write"},
		{"admin stashed", tokenstore.ScopeAdmin, true, "admin"},
		// Unstashed context is the wiring-bug fallback: report the
		// safest tier so a misregistered route never accidentally
		// surfaces admin controls to the UI.
		{"no scope stashed => report read-only", 0, false, "read-only"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/scope", nil)
			if c.stashed {
				req = req.WithContext(auth.WithScope(req.Context(), c.stash))
			}
			w := httptest.NewRecorder()
			server.handleAuthScope(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
			}
			var got AuthScopeResponse
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v; body=%s", err, w.Body.String())
			}
			if got.Scope != c.wantScope {
				t.Errorf("scope = %q, want %q", got.Scope, c.wantScope)
			}
		})
	}
}

// A browser session is told it is one; the account settings are offered on that.
func TestAuthScopeNamesABrowserSession(t *testing.T) {
	h := newStepUpHarness(t)
	rec := h.do(http.MethodGet, "/api/v1/auth/scope", "", h.cookies, nil)
	var got AuthScopeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK ||
		!got.Browser || got.Username != "admin" {
		t.Fatalf("browser session scope = %d %+v %v; want browser for admin", rec.Code, got, err)
	}
}
