// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// restartableHarness is a step-up harness whose daemon counts restart requests.
func restartableHarness(t *testing.T) (*stepUpHarness, *int) {
	t.Helper()
	h := newStepUpHarness(t)
	restarts := new(int)
	h.server.cfg.RequestRestart = func() { *restarts++ }
	return h, restarts
}

func TestServiceRestartNeedsAStepUp(t *testing.T) {
	h, restarts := restartableHarness(t)
	header := map[string]string{"X-Csrf-Token": h.csrf}

	rec := h.do(http.MethodPost, "/api/v1/service/restart", "", h.cookies, header)
	if failed := decodeAPIError(t, rec); rec.Code != http.StatusForbidden || failed.Field != StepUpHeader {
		t.Fatalf("without step-up: %d %+v", rec.Code, failed)
	}
	if *restarts != 0 {
		t.Fatal("a refused request must not restart")
	}

	_, grant, _ := h.stepUp(accountTestPassword)
	header[StepUpHeader] = grant.Token
	rec = h.do(http.MethodPost, "/api/v1/service/restart", "", h.cookies, header)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("with step-up: %d %s", rec.Code, rec.Body)
	}
	var body ServiceRestartResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.StartedAt != h.server.startedAt() {
		t.Fatalf("body = %s (%v), want startedAt %s as /__version reports it", rec.Body, err, h.server.startedAt())
	}
	if *restarts != 1 {
		t.Fatalf("restarts = %d, want 1", *restarts)
	}
	if logs := h.logs.String(); !containsAll(logs, "event=service.restart_requested", "user=admin") {
		t.Fatalf("restart must be audited:\n%s", logs)
	}
}

func TestServiceRestartRefusesAPITokens(t *testing.T) {
	h, restarts := restartableHarness(t)
	header := map[string]string{
		"Authorization": "Bearer " + h.bearer,
		"X-Csrf-Token":  testCSRFToken(t, h.server, h.bearer),
	}
	rec := h.do(http.MethodPost, "/api/v1/service/restart", "", nil, header)
	if rec.Code != http.StatusForbidden || *restarts != 0 {
		t.Fatalf("API token: %d %s, restarts %d", rec.Code, rec.Body, *restarts)
	}
}

func TestServiceRestartRoutePolicy(t *testing.T) {
	policy := fetchRouteManifest(t)["/api/v1/service/restart"]
	if !policy.Auth || !policy.CSRF || !policy.RateLimited || policy.Scope != scopeAdmin {
		t.Fatalf("route policy = %+v, want auth + csrf + rate limit + admin scope", policy)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, part := range parts {
		if !strings.Contains(s, part) {
			return false
		}
	}
	return true
}

// TestVersionReportsWhenTheDaemonStarted: the restart dialog waits for the
// restarted daemon by polling /__version until startedAt changes.
func TestVersionReportsWhenTheDaemonStarted(t *testing.T) {
	s := newProbeServer(t, true, false)
	s.startTime = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	rec := httptest.NewRecorder()
	s.apiHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/__version", nil))
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["startedAt"] != "2026-12-09T12:00:00Z" {
		t.Fatalf("startedAt = %q in %s", body["startedAt"], rec.Body)
	}
}
