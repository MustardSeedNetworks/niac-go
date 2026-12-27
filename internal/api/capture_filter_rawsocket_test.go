//go:build rawsocket

package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"

	captureengine "github.com/MustardSeedNetworks/niac-go/internal/capture"
)

// newLoopbackCaptureServer builds a test server whose stack has a real
// capture engine attached to the loopback interface, so BPF filter
// validation exercises the actual libpcap compiler.
func newLoopbackCaptureServer(t *testing.T) *Server {
	t.Helper()

	var iface string

	for _, name := range []string{"lo", "lo0", "Loopback"} {
		if captureengine.InterfaceExists(name) {
			iface = name

			break
		}
	}

	if iface == "" {
		t.Fatal("no loopback interface")
	}

	engine, err := captureengine.New(iface, 0)
	if err != nil {
		t.Fatalf("open a live capture: %v", err)
	}

	t.Cleanup(engine.Close)

	cfg := mustLoadConfig(t, baseConfigYAML)
	stack := protocols.NewStack(engine, cfg, logging.NewDebugConfig(0))

	return &Server{
		cfg: ServerConfig{
			Stack:     stack,
			Config:    cfg,
			Interface: iface,
			Version:   "test",
		},
		logger:    slog.Default(),
		pcapCache: capture.NewCache(),
	}
}

// TestRealInterfaceRefusedFilterGivesLibpcapReason verifies that a
// malformed BPF filter surfaces the real libpcap compile error in the
// response body, not just the generic "invalid" message.
func TestRealInterfaceRefusedFilterGivesLibpcapReason(t *testing.T) {
	server := newLoopbackCaptureServer(t)

	for _, filter := range []string{"tcp port", "nonsense &&"} {
		t.Run(filter, func(t *testing.T) {
			assertRejectedFilterHasLibpcapReason(t, server, filter)
		})
	}
}

// assertRejectedFilterHasLibpcapReason submits filter and checks that the
// 400 response carries the real libpcap compile error as an apierr.Detail,
// not just the generic top-level message.
func assertRejectedFilterHasLibpcapReason(t *testing.T, server *Server, filter string) {
	t.Helper()

	req := httptest.NewRequest(
		http.MethodPut,
		"/api/v1/capture/filter",
		strings.NewReader(`{"filter":"`+filter+`"}`),
	)
	rec := httptest.NewRecorder()

	server.handleCaptureFilter(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp apierr.Body
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode error response: %v", err)
	}

	if resp.Code != apierr.InvalidInput || resp.Field != "filter" || resp.Hint == "" {
		t.Fatalf("expected invalid_input on the filter field with a hint, got %+v", resp)
	}

	if len(resp.Details) != 1 {
		t.Fatalf("expected 1 error detail, got %d: %+v", len(resp.Details), resp.Details)
	}

	detail := resp.Details[0]
	if detail.Field != "filter" {
		t.Fatalf("expected detail field %q, got %q", "filter", detail.Field)
	}

	if detail.Reason == "" || detail.Reason == resp.Message {
		t.Fatalf("expected real libpcap compile error, got %q", detail.Reason)
	}
}

// TestRealInterfaceTakesAValidFilter confirms a valid filter still
// succeeds and returns no error details.
func TestRealInterfaceTakesAValidFilter(t *testing.T) {
	server := newLoopbackCaptureServer(t)

	req := httptest.NewRequest(
		http.MethodPut,
		"/api/v1/capture/filter",
		strings.NewReader(`{"filter":"ip"}`),
	)
	rec := httptest.NewRecorder()

	server.handleCaptureFilter(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("a valid filter was refused: %s", rec.Body.String())
	}
}
