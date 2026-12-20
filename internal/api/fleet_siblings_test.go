package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/fleet"

	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
)

func TestSiblingsRouteRequiresAuthAndAdmitsReadScope(t *testing.T) {
	tests := []struct {
		name     string
		bearer   string
		wantCode int
	}{
		{name: "unauthenticated", wantCode: http.StatusUnauthorized},
		{name: "read-only token", bearer: "ro-secret", wantCode: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newProbeServer(t, true, false)
			s.SetTokens([]tokenstore.ScopedToken{{Value: "ro-secret", Scope: tokenstore.ScopeReadOnly}})
			req := httptest.NewRequest(http.MethodGet, fleet.SiblingsPath, nil)
			req.RemoteAddr = "192.168.1.1:1234"
			// A served request carries the address it arrived on, which the
			// handler lists siblings against.
			req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey,
				&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8445}))
			if tt.bearer != "" {
				req.Header.Set("Authorization", "Bearer "+tt.bearer)
			}
			rec := httptest.NewRecorder()
			s.apiHandler().ServeHTTP(rec, req)
			if rec.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.wantCode, rec.Body)
			}
			if tt.wantCode != http.StatusOK {
				return
			}
			var body struct {
				Siblings []fleet.Instance `json:"siblings"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("body %s: %v", rec.Body, err)
			}
			if body.Siblings == nil {
				t.Fatalf("siblings is not an array in %s", rec.Body)
			}
		})
	}
}

func TestVersionReportsProduct(t *testing.T) {
	s := newProbeServer(t, true, false)
	rec := httptest.NewRecorder()
	s.apiHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/__version", nil))
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["product"] != fleet.NIAC {
		t.Fatalf("product = %q in %s", body["product"], rec.Body)
	}
}
