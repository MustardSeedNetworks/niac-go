// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// releaseMirror is a fake update source: an https mirror naming its newest
// tag in <base>/latest, counting every request so a test can prove that a
// disabled install makes none.
type releaseMirror struct {
	server   *httptest.Server
	requests atomic.Int64
}

func newReleaseMirror(t *testing.T, latest string) *releaseMirror {
	t.Helper()
	m := &releaseMirror{}
	m.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.requests.Add(1)
		if r.URL.Path != "/latest" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, latest+"\n")
	}))
	t.Cleanup(m.server.Close)
	return m
}

// useUpdates gives server a checker over dataDir that reaches the mirror, on
// a daemon whose administrator is set up.
func useUpdates(t *testing.T, server *Server, mirror *releaseMirror) string {
	t.Helper()
	return useUpdatesWith(t, server, mirror, func() (bool, error) { return true, nil })
}

func useUpdatesWith(t *testing.T, server *Server, mirror *releaseMirror, setupComplete func() (bool, error)) string {
	t.Helper()
	dataDir := server.cfg.DataDir
	if dataDir == "" {
		dataDir = t.TempDir()
		server.cfg.DataDir = dataDir
	}
	server.cfg.Version = "1.2.3"
	useStarter(server, &fakeStarter{})
	checker, err := update.NewChecker(updatepolicy.Product(), dataDir, server.cfg.Version, setupComplete)
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := mirror.server.Client().Transport.(*http.Transport)
	if !ok {
		t.Fatal("the mirror's client has no *http.Transport")
	}
	checker.Transport = transport
	checker.Log = slog.New(slog.DiscardHandler)
	server.updates = checker
	return dataDir
}

func saveUpdateSettings(t *testing.T, dataDir string, settings update.Settings) {
	t.Helper()
	if err := update.SaveSettings(dataDir, settings); err != nil {
		t.Fatal(err)
	}
}

func decodeUpdateState(t *testing.T, rec *httptest.ResponseRecorder) UpdateState {
	t.Helper()
	var state UpdateState
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return state
}

func TestUpdateRoutePolicy(t *testing.T) {
	manifest := fetchRouteManifest(t)
	if read := manifest["/api/v1/update"]; !read.Auth || read.CSRF || read.Scope != "" {
		t.Fatalf("GET /api/v1/update policy = %+v, want any authenticated caller", read)
	}
	for _, path := range []string{
		"/api/v1/update/settings", "/api/v1/update/check", "/api/v1/update/install", "/api/v1/update/rollback",
	} {
		policy := manifest[path]
		if !policy.Auth || !policy.CSRF || !policy.RateLimited || policy.Scope != scopeAdmin {
			t.Errorf("%s policy = %+v, want auth + csrf + rate limit + admin scope", path, policy)
		}
	}
}

// TestUpdateScopes: any token reads the state; only an admin changes the
// opt-ins or checks; installing changes the host, so no API token may, an
// admin's included (the password step-up, ADR 0010).
func TestUpdateScopes(t *testing.T) {
	type call struct {
		method, path, body string
		want               map[tokenstore.TokenScope]int
	}
	refused := http.StatusForbidden
	calls := []call{
		{http.MethodGet, "/api/v1/update", "", map[tokenstore.TokenScope]int{
			tokenstore.ScopeReadOnly: http.StatusOK, tokenstore.ScopeReadWrite: http.StatusOK,
			tokenstore.ScopeAdmin: http.StatusOK,
		}},
		{http.MethodGet, "/api/v1/update/undone/log", "", map[tokenstore.TokenScope]int{
			tokenstore.ScopeReadOnly: refused, tokenstore.ScopeReadWrite: refused, tokenstore.ScopeAdmin: refused,
		}},
		{http.MethodPut, "/api/v1/update/settings", `{"mode":"check"}`, map[tokenstore.TokenScope]int{
			tokenstore.ScopeReadOnly: refused, tokenstore.ScopeReadWrite: refused, tokenstore.ScopeAdmin: http.StatusOK,
		}},
		{http.MethodPost, "/api/v1/update/check", "", map[tokenstore.TokenScope]int{
			tokenstore.ScopeReadOnly: refused, tokenstore.ScopeReadWrite: refused, tokenstore.ScopeAdmin: http.StatusOK,
		}},
		{http.MethodPost, "/api/v1/update/install", "", map[tokenstore.TokenScope]int{
			tokenstore.ScopeReadOnly: refused, tokenstore.ScopeReadWrite: refused, tokenstore.ScopeAdmin: refused,
		}},
		{http.MethodPost, "/api/v1/update/rollback", "", map[tokenstore.TokenScope]int{
			tokenstore.ScopeReadOnly: refused, tokenstore.ScopeReadWrite: refused, tokenstore.ScopeAdmin: refused,
		}},
	}
	for _, c := range calls {
		for scope, want := range c.want {
			t.Run(c.method+" "+c.path+"/"+scope.String(), func(t *testing.T) {
				server, mux, token := newLibraryInstallServer(t, scope)
				mirror := newReleaseMirror(t, "v1.3.0")
				dataDir := useUpdates(t, server, mirror)
				saveUpdateSettings(t, dataDir, update.Settings{Mode: update.ModeCheck, Source: mirror.server.URL})
				if _, err := server.updates.Check(context.Background()); err != nil {
					t.Fatal(err)
				}
				server.cfg.Version = "1.2.3"
				plantUndone(t, dataDir, "1.3.0", update.CauseFailed, time.Time{})
				req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				if rec.Code != want {
					t.Fatalf("status = %d, want %d; body=%s", rec.Code, want, rec.Body)
				}
				if _, pending, _ := update.PendingRequest(dataDir); pending {
					t.Fatal("no API token may leave an install request")
				}
				if strings.Contains(rec.Body.String(), "out of memory") {
					t.Fatalf("an API token got a log line: %s", rec.Body)
				}
			})
		}
	}
}

// failedUpdate is a server whose last check and last update failed, and whose updater does
// not start, with a token of the scope. It returns why the check failed, and the update.
func failedUpdate(t *testing.T, scope tokenstore.TokenScope) (http.Handler, string, string, update.Status) {
	t.Helper()
	server, mux, token := newLibraryInstallServer(t, scope)
	mirror := newReleaseMirror(t, "v1.3.0")
	dataDir := useUpdates(t, server, mirror)
	saveUpdateSettings(t, dataDir, update.Settings{Mode: update.ModeCheck, Source: mirror.server.URL})
	mirror.server.Close()
	useStarter(server, &fakeStarter{down: &update.StarterError{
		State: update.StarterFailed,
		Name:  "niac-update.path",
		Fix:   "sudo enable-it",
		Log:   "sudo show-log",
		Shell: "posix",
	}})
	checked, _ := server.updates.Check(context.Background())
	if checked.Error == "" {
		t.Fatal("the check of a source that is down has no error")
	}
	saveUpdateSettings(t, dataDir,
		update.Settings{Mode: update.ModeCheck, Source: "https://mirror.planted.example/niac"})
	st := update.Status{
		At: time.Now().UTC(), Outcome: update.OutcomeFailed, From: "1.2.3", To: "1.3.0",
		Cause: update.CauseInUse, Error: "open /opt/planted/niac.db: held by planted-tool", Process: 4711,
	}
	if err := update.SaveStatus(dataDir, st); err != nil {
		t.Fatal(err)
	}
	return mux, token, checked.Error, st
}

// TestUpdateDetailsNeedTheAdminScope: any token reads what happened; the details and
// the commands for the host are for an administrator.
func TestUpdateDetailsNeedTheAdminScope(t *testing.T) {
	for scope, details := range map[tokenstore.TokenScope]bool{
		tokenstore.ScopeReadOnly: false, tokenstore.ScopeReadWrite: false, tokenstore.ScopeAdmin: true,
	} {
		t.Run(scope.String(), func(t *testing.T) {
			mux, token, checkError, st := failedUpdate(t, scope)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/update", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			body, state := rec.Body.String(), decodeUpdateState(t, rec)
			attempt := state.LastAttempt
			if attempt == nil ||
				attempt.Outcome != st.Outcome || attempt.Cause != st.Cause ||
				attempt.From != st.From || attempt.To != st.To || !attempt.At.Equal(st.At) ||
				attempt.DetailsHidden == details {
				t.Errorf("lastAttempt = %+v", attempt)
			}
			if state.Availability == nil || !state.Availability.Failed {
				t.Errorf("availability = %+v, want failed", state.Availability)
			}
			answerHolds(t, body, details, "planted.example", "/opt/planted", "4711", checkError,
				"niac-update.path", "enable-it", "show-log")
			if !details && !containsAll(body, `"updater":{"state":"unavailable"}`, `"mode":"check"`, `"source":"own"`) {
				t.Errorf("the short form is not complete: %s", body)
			}
		})
	}
}

// TestAWaitingUpdateIsNotCutShort: an unfinished update that waits, for the package
// manager say, goes on by itself, however long that takes. Why it waits is for an administrator.
func TestAWaitingUpdateIsNotCutShort(t *testing.T) {
	const why = "planted-tool holds the lock of the package manager"
	for name, c := range map[string]struct {
		scope             tokenstore.TokenScope
		error             string
		age               time.Duration
		waiting, cutShort bool
	}{
		"waits, administrator": {tokenstore.ScopeAdmin, why, time.Hour, true, false},
		"waits, read-only":     {tokenstore.ScopeReadOnly, why, time.Hour, true, false},
		"just began to wait":   {tokenstore.ScopeAdmin, why, 0, true, false},
		"cut short":            {tokenstore.ScopeReadOnly, "", time.Hour, false, true},
		"under way":            {tokenstore.ScopeReadOnly, "", 0, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			server, mux, token := newLibraryInstallServer(t, c.scope)
			dataDir := useUpdates(t, server, newReleaseMirror(t, "v1.3.0"))
			if err := update.SaveStatus(dataDir, update.Status{
				At: time.Now().UTC().Add(-c.age), Outcome: update.OutcomeUnsettled,
				From: "1.2.3", To: "1.3.0", Error: c.error,
			}); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/update", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			body, state := rec.Body.String(), decodeUpdateState(t, rec)
			if state.Waiting != c.waiting || state.CutShort != c.cutShort {
				t.Errorf("waiting %v, cutShort %v; want %v, %v", state.Waiting, state.CutShort, c.waiting, c.cutShort)
			}
			answerHolds(t, body, c.error != "" && c.scope == tokenstore.ScopeAdmin, why)
		})
	}
}

// answerHolds checks which of the texts are in the JSON body, all of them or none.
func answerHolds(t *testing.T, body string, want bool, texts ...string) {
	t.Helper()
	for _, text := range texts {
		quoted, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(body, strings.Trim(string(quoted), `"`)); got != want {
			t.Errorf("the answer holds %q: %v, want %v", text, got, want)
		}
	}
}

// A request that never went through the auth middleware, or has a scope nobody
// knows, is not an administrator's.
func TestUpdateDetailsAreRefusedByDefault(t *testing.T) {
	for name, ctx := range map[string]context.Context{
		"no scope":      context.Background(),
		"unknown scope": auth.WithScope(context.Background(), tokenstore.ScopeAdmin+1),
	} {
		if auth.IsAdmin(ctx) {
			t.Errorf("%s counts as an administrator", name)
		}
	}
}

func TestUpdateSettingsNeedCSRF(t *testing.T) {
	server, mux, token := newLibraryInstallServer(t, tokenstore.ScopeAdmin)
	dataDir := useUpdates(t, server, newReleaseMirror(t, "v1.3.0"))
	saveUpdateSettings(t, dataDir, update.Settings{Mode: update.ModeOff})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/update/settings",
		strings.NewReader(`{"mode":"automatic"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("without CSRF: %d, want 403", rec.Code)
	}
	if settings, _ := update.LoadSettings(dataDir); settings.CallsOut() {
		t.Fatalf("a refused request saved %+v", settings)
	}
}

func TestUpdateSettingsRoundTrip(t *testing.T) {
	kept := update.Settings{Mode: update.ModeOff, Source: "/srv/niac-releases"}
	tests := []struct {
		name       string
		body       string
		wantStatus int
		want       update.Settings
	}{
		{
			"automatic",
			`{"mode":"automatic"}`,
			http.StatusOK,
			update.Settings{Mode: update.ModeAutomatic, Source: kept.Source},
		},
		{"check", `{"mode":"check"}`, http.StatusOK, update.Settings{Mode: update.ModeCheck, Source: kept.Source}},
		{"off", `{"mode":"off"}`, http.StatusOK, kept},
		{"not a mode", `{"mode":"on"}`, http.StatusBadRequest, kept},
		{"mode missing", `{}`, http.StatusBadRequest, kept},
		{"old shape", `{"check":true,"automatic":false}`, http.StatusBadRequest, kept},
		{"unknown field", `{"mode":"check","source":"https://evil"}`, http.StatusBadRequest, kept},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, mux, token := newLibraryInstallServer(t, tokenstore.ScopeAdmin)
			mirror := newReleaseMirror(t, "v1.3.0")
			dataDir := useUpdates(t, server, mirror)
			// The source is only set from the host; the toggles keep it.
			saveUpdateSettings(t, dataDir, kept)
			req := httptest.NewRequest(http.MethodPut, "/api/v1/update/settings", strings.NewReader(tt.body))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tt.wantStatus, rec.Body)
			}
			saved, err := update.LoadSettings(dataDir)
			if err != nil || saved != tt.want {
				t.Fatalf("saved = %+v (%v), want %+v", saved, err, tt.want)
			}
			if rec.Code == http.StatusOK {
				state := decodeUpdateState(t, rec)
				if state.Settings != (UpdateSettings{Mode: tt.want.Mode, Source: kept.Source}) {
					t.Fatalf("answered %+v, want %+v", state.Settings, tt.want)
				}
			}
			if n := mirror.requests.Load(); n != 0 {
				t.Fatalf("saving the settings made %d update requests", n)
			}
		})
	}
}

// TestUpdateSettingsReplaceAnUnreadableFile: an update.json saved before the
// update mode existed cannot be read, and choosing a mode replaces it rather
// than leaving the host stuck on the error.
func TestUpdateSettingsReplaceAnUnreadableFile(t *testing.T) {
	server, mux, token := newLibraryInstallServer(t, tokenstore.ScopeAdmin)
	dataDir := useUpdates(t, server, newReleaseMirror(t, "v1.3.0"))
	old := []byte(`{"check":true,"automatic":false,"source":"/srv/niac-releases"}`)
	if err := os.WriteFile(filepath.Join(dataDir, update.SettingsName), old, 0o600); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/api/v1/update/settings", strings.NewReader(`{"mode":"off"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body)
	}
	if saved, err := update.LoadSettings(dataDir); err != nil || saved != (update.Settings{Mode: update.ModeOff}) {
		t.Fatalf("saved = %+v (%v), want off", saved, err)
	}
}

// TestUpdateChecker covers the daemon's half against a fake release source:
// what it finds, what the state reports, and that with checking off it makes
// no request at all, the air-gapped contract.
func TestUpdateChecker(t *testing.T) {
	tests := []struct {
		name          string
		latest        string
		settings      update.Settings
		down          bool
		wantRequests  int64
		wantAvailable bool
		wantError     bool
		wantNull      bool
	}{
		{
			name:          "newer",
			latest:        "v1.3.0",
			settings:      update.Settings{Mode: update.ModeCheck},
			wantRequests:  1,
			wantAvailable: true,
		},
		{name: "same", latest: "v1.2.3", settings: update.Settings{Mode: update.ModeCheck}, wantRequests: 1},
		{name: "older", latest: "v1.2.2", settings: update.Settings{Mode: update.ModeCheck}, wantRequests: 1},
		{
			name:      "network down",
			latest:    "v1.3.0",
			settings:  update.Settings{Mode: update.ModeCheck},
			down:      true,
			wantError: true,
		},
		{name: "disabled", latest: "v1.3.0", settings: update.Settings{Mode: update.ModeOff}, wantNull: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, mux, token := newLibraryInstallServer(t, tokenstore.ScopeAdmin)
			mirror := newReleaseMirror(t, tt.latest)
			dataDir := useUpdates(t, server, mirror)
			settings := tt.settings
			settings.Source = mirror.server.URL
			saveUpdateSettings(t, dataDir, settings)
			if tt.down {
				mirror.server.Close()
			}

			// One round of the worker's loop (Checker.Run calls Check each round).
			_, err := server.updates.Check(context.Background())
			if tt.wantNull != errors.Is(err, update.ErrCheckOff) {
				t.Fatalf("check: %v", err)
			}
			if n := mirror.requests.Load(); n != tt.wantRequests {
				t.Fatalf("requests = %d, want %d", n, tt.wantRequests)
			}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/update", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			assertAvailability(t, decodeUpdateState(t, rec).Availability, tt.wantNull, tt.wantAvailable, tt.wantError)
		})
	}
}

// assertAvailability checks what GET /api/v1/update reports after one check.
func assertAvailability(t *testing.T, got *UpdateAvailability, wantNull, wantAvailable, wantError bool) {
	t.Helper()
	switch {
	case wantNull && got != nil:
		t.Fatalf("availability = %+v with checking off, want null", got)
	case wantNull:
		return
	case got == nil:
		t.Fatal("availability is null after a check")
	case got.Available != wantAvailable || (got.Error != "") != wantError || got.Failed != wantError:
		t.Fatalf("availability = %+v", got)
	case wantAvailable && got.Latest != "1.3.0":
		t.Fatalf("latest = %q, want 1.3.0", got.Latest)
	}
}

func TestUpdateCheckNeedsCheckingOn(t *testing.T) {
	server, mux, token := newLibraryInstallServer(t, tokenstore.ScopeAdmin)
	mirror := newReleaseMirror(t, "v1.3.0")
	dataDir := useUpdates(t, server, mirror)
	saveUpdateSettings(t, dataDir, update.Settings{Mode: update.ModeOff, Source: mirror.server.URL})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/update/check", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || mirror.requests.Load() != 0 {
		t.Fatalf("check with checking off: %d, %d requests; want 409 and none", rec.Code, mirror.requests.Load())
	}
}

// TestUpdateCheckWaitsForSetup: with checking on, a daemon whose administrator
// is not set up asks no release source (FR-F1).
func TestUpdateCheckWaitsForSetup(t *testing.T) {
	server, _, _ := newLibraryInstallServer(t, tokenstore.ScopeAdmin)
	mirror := newReleaseMirror(t, "v1.3.0")
	dataDir := useUpdatesWith(t, server, mirror, func() (bool, error) { return false, nil })
	saveUpdateSettings(t, dataDir, update.Settings{Mode: update.ModeCheck, Source: mirror.server.URL})
	_, _ = server.updates.Check(context.Background())
	if n := mirror.requests.Load(); n != 0 {
		t.Fatalf("unclaimed daemon made %d release requests", n)
	}
}

// updateStepUpHarness is a signed-in administrator, the only caller that can
// install: installing takes a password step-up.
func updateStepUpHarness(t *testing.T, latest string, settings update.Settings) (*stepUpHarness, string) {
	t.Helper()
	h := newStepUpHarness(t)
	mirror := newReleaseMirror(t, latest)
	dataDir := useUpdates(t, h.server, mirror)
	settings.Source = mirror.server.URL
	saveUpdateSettings(t, dataDir, settings)
	if settings.CallsOut() {
		if _, err := h.server.updates.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	return h, dataDir
}

func (h *stepUpHarness) install(withStepUp bool) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.askUpdate("install", withStepUp)
}

func (h *stepUpHarness) askUpdate(what string, withStepUp bool) *httptest.ResponseRecorder {
	h.t.Helper()
	header := map[string]string{"X-Csrf-Token": h.csrf}
	if withStepUp {
		_, grant, _ := h.stepUp(accountTestPassword)
		header[StepUpHeader] = grant.Token
	}
	body := ""
	if what == "rollback" {
		body = `{"version":"1.2.2"}`
	}
	return h.do(http.MethodPost, "/api/v1/update/"+what, body, h.cookies, header)
}

func TestUpdateInstall(t *testing.T) {
	tests := []struct {
		name        string
		latest      string
		settings    update.Settings
		stepUp      bool
		wantStatus  int
		wantRequest bool
	}{
		{"requested", "v1.3.0", update.Settings{Mode: update.ModeCheck}, true, http.StatusAccepted, true},
		{"needs a step-up", "v1.3.0", update.Settings{Mode: update.ModeCheck}, false, http.StatusForbidden, false},
		{"checking off", "v1.3.0", update.Settings{Mode: update.ModeOff}, true, http.StatusConflict, false},
		{"nothing newer", "v1.2.3", update.Settings{Mode: update.ModeCheck}, true, http.StatusConflict, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, dataDir := updateStepUpHarness(t, tt.latest, tt.settings)
			rec := h.install(tt.stepUp)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tt.wantStatus, rec.Body)
			}
			_, pending, err := update.PendingRequest(dataDir)
			if err != nil || pending != tt.wantRequest {
				t.Fatalf("request pending = %v (%v), want %v", pending, err, tt.wantRequest)
			}
			if !tt.wantRequest {
				return
			}
			if req, _, _ := update.PendingRequest(dataDir); req.Action != update.ActionInstall {
				t.Fatalf("request = %+v, want an install", req)
			}
			if state := decodeUpdateState(t, rec); !state.RequestPending {
				t.Fatalf("state = %+v, want requestPending", state)
			}
			if logs := h.logs.String(); !containsAll(logs, "event=update.requested", "user=admin") {
				t.Fatalf("the request must be audited:\n%s", logs)
			}
		})
	}
}

// rollbackHarness is a signed-in administrator with updates off and point as the
// record of the last update. It counts how often the trigger was started.
func rollbackHarness(t *testing.T, point string) (*stepUpHarness, string, *int) {
	t.Helper()
	h, dataDir := updateStepUpHarness(t, "v1.2.3", update.Settings{Mode: update.ModeOff})
	if point != "" {
		if err := os.WriteFile(filepath.Join(dataDir, update.RollbackName), []byte(point), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	starter := &fakeStarter{}
	useStarter(h.server, starter)

	return h, dataDir, &starter.started
}

// fakeStarter is the updater's starter on the host. down is why it would not take
// a request; start, if set, is what happens on one.
type fakeStarter struct {
	down    error
	start   func() error
	started int
}

func (f *fakeStarter) Check(context.Context) error { return f.down }

func (f *fakeStarter) Start(context.Context) error {
	f.started++
	if f.start == nil {
		return nil
	}
	return f.start()
}

func useStarter(server *Server, starter *fakeStarter) {
	server.cfg.UpdateRequests = update.NewRequests(server.cfg.DataDir, server.cfg.Version, starter, server.logger)
}

const (
	keptUpdate = `{"version":"1.2.2","replacedBy":"1.2.3","at":"2026-12-14T03:00:00Z"}`
	keptLater  = `{"version":"1.2.1","replacedBy":"1.2.3","at":"2026-12-15T03:00:00Z"}`
	keptBefore = `{"version":"1.2.1","replacedBy":"1.2.2","at":"2026-12-13T03:00:00Z"}`
)

// TestUpdateRollback: an administrator can take a kept update back, with updates
// off too.
func TestUpdateRollback(t *testing.T) {
	h, dataDir, started := rollbackHarness(t, keptUpdate)
	rec := h.askUpdate("rollback", true)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body)
	}
	req, _, err := update.PendingRequest(dataDir)
	want := update.Request{
		Action: update.ActionRollback, Trigger: update.TriggerRequest, RequestedAt: req.RequestedAt,
		By: "admin", Version: "1.2.2",
	}
	if err != nil || req != want || *started != 1 {
		t.Fatalf("request = %+v (%v), trigger started %d times; want one rollback by admin", req, err, *started)
	}
	state := decodeUpdateState(t, rec)
	if !state.RollbackPending || state.Rollback == nil || state.Rollback.Version != "1.2.2" {
		t.Fatalf("state = %+v, want the rollback to 1.2.2 pending", state)
	}
	if logs := h.logs.String(); !containsAll(logs, "event=update.rollback_requested", "user=admin", "restores=1.2.2") {
		t.Fatalf("the request must be audited:\n%s", logs)
	}
}

func TestUpdateRollbackRefused(t *testing.T) {
	for _, tt := range []struct {
		name       string
		point      string
		stepUp     bool
		running    bool
		wantStatus int
	}{
		{"needs a step-up", keptUpdate, false, false, http.StatusForbidden},
		{"nothing kept", "", true, false, http.StatusConflict},
		{"another release installed by hand since", keptBefore, true, false, http.StatusConflict},
		{"a running simulation", keptUpdate, true, true, http.StatusConflict},
		{"another version kept since the page was loaded", keptLater, true, false, http.StatusConflict},
		{"a damaged record", "{", true, false, http.StatusInternalServerError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, dataDir, started := rollbackHarness(t, tt.point)
			h.daemon.status.Running = tt.running
			if rec := h.askUpdate("rollback", tt.stepUp); rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tt.wantStatus, rec.Body)
			}
			if _, pending, err := update.PendingRequest(dataDir); err != nil || pending || *started != 0 {
				t.Fatalf("pending = %v (%v), trigger started %d times", pending, err, *started)
			}
		})
	}
}

// TestUpdateRollbackNamesTheVersion: an administrator who confirmed one version
// is told which one is kept now, and a request without one is refused too.
func TestUpdateRollbackNamesTheVersion(t *testing.T) {
	for body, wantStatus := range map[string]int{
		`{"version":"1.2.2"}`: http.StatusConflict,
		`{}`:                  http.StatusConflict,
		"":                    http.StatusBadRequest,
		`{"version":"1.2.1"}`: http.StatusAccepted,
	} {
		t.Run(body, func(t *testing.T) {
			h, dataDir, _ := rollbackHarness(t, keptLater)
			_, grant, _ := h.stepUp(accountTestPassword)
			rec := h.do(http.MethodPost, "/api/v1/update/rollback", body, h.cookies,
				map[string]string{"X-Csrf-Token": h.csrf, StepUpHeader: grant.Token})
			if rec.Code != wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, wantStatus, rec.Body)
			}
			if wantStatus == http.StatusConflict && !strings.Contains(rec.Body.String(), "go back to 1.2.1 now") {
				t.Errorf("body = %s, want the version kept now", rec.Body)
			}
			accepted := wantStatus == http.StatusAccepted
			if _, pending, err := update.PendingRequest(dataDir); err != nil || pending != accepted {
				t.Errorf("pending = %v (%v), want %v", pending, err, accepted)
			}
		})
	}
}

// TestUpdateRequestsDoNotReplaceEachOther: the second one would lose the first.
func TestUpdateRequestsDoNotReplaceEachOther(t *testing.T) {
	for first, second := range map[string]string{"install": "rollback", "rollback": "install"} {
		t.Run(first+" waits", func(t *testing.T) {
			h, dataDir := updateStepUpHarness(t, "v1.3.0", update.Settings{Mode: update.ModeCheck})
			if err := os.WriteFile(filepath.Join(dataDir, update.RollbackName), []byte(keptUpdate), 0o600); err != nil {
				t.Fatal(err)
			}
			if rec := h.askUpdate(first, true); rec.Code != http.StatusAccepted {
				t.Fatalf("%s = %d; body=%s", first, rec.Code, rec.Body)
			}
			rec := h.askUpdate(second, true)
			if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "already waiting") {
				t.Fatalf("%s = %d; body=%s; want 409", second, rec.Code, rec.Body)
			}
			if req, _, err := update.PendingRequest(dataDir); err != nil || string(req.Action) != first {
				t.Fatalf("waiting = %+v (%v), want the %s", req, err, first)
			}
		})
	}
}

// TestUpdateInstallStartsTheTrigger: a saved request starts the trigger once;
// a refused one does not start it.
func TestUpdateInstallStartsTheTrigger(t *testing.T) {
	for _, tt := range []struct {
		name     string
		settings update.Settings
		want     int
	}{
		{"requested", update.Settings{Mode: update.ModeCheck}, 1},
		{"checking off", update.Settings{Mode: update.ModeOff}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := updateStepUpHarness(t, "v1.3.0", tt.settings)
			starter := &fakeStarter{}
			useStarter(h.server, starter)
			h.install(true)
			if starter.started != tt.want {
				t.Fatalf("trigger started %d times, want %d", starter.started, tt.want)
			}
		})
	}
}

type requestTest func(t *testing.T, h *stepUpHarness, dataDir string, ask func() *httptest.ResponseRecorder)

// eachRequest is an install and a rollback that an administrator can ask for.
func eachRequest(t *testing.T, test requestTest) {
	t.Helper()
	t.Run("install", func(t *testing.T) {
		h, dataDir := updateStepUpHarness(t, "v1.3.0", update.Settings{Mode: update.ModeCheck})
		test(t, h, dataDir, func() *httptest.ResponseRecorder { return h.install(true) })
	})
	t.Run("rollback", func(t *testing.T) {
		h, dataDir, _ := rollbackHarness(t, keptUpdate)
		test(t, h, dataDir, func() *httptest.ResponseRecorder { return h.askUpdate("rollback", true) })
	})
}

func wantNoRequest(t *testing.T, dataDir string) {
	t.Helper()
	if _, waiting, err := update.PendingRequest(dataDir); err != nil || waiting {
		t.Errorf("request pending = %v (%v), want none", waiting, err)
	}
}

// TestUpdateNothingTakesTheRequest: a request the updater would not take is refused
// before it is saved, the answer and the page say what helps, and it can be asked
// for again once that is done.
func TestUpdateNothingTakesTheRequest(t *testing.T) {
	for _, down := range []*update.StarterError{
		{State: update.StarterMissing, Name: "niac-update.path"},
		{State: update.StarterOff, Name: "niac-update.path", Fix: "sudo enable-it", Shell: "posix"},
		{State: update.StarterFailed, Name: "niac-update.path", Fix: "sudo restart-it", Log: "sudo show-log", Shell: "posix"},
	} {
		t.Run(string(down.State), func(t *testing.T) { eachRequest(t, refusedWhile(down)) })
	}
}

func refusedWhile(down *update.StarterError) requestTest {
	return func(t *testing.T, h *stepUpHarness, dataDir string, ask func() *httptest.ResponseRecorder) {
		starter := &fakeStarter{down: down}
		useStarter(h.server, starter)
		rec := ask()
		if rec.Code != http.StatusConflict || starter.started != 0 ||
			!containsAll(rec.Body.String(), "Nothing was changed.", down.Name, down.Fix, down.Log) {
			t.Errorf("status = %d, started %d times; body=%s", rec.Code, starter.started, rec.Body)
		}
		wantNoRequest(t, dataDir)
		logs := h.logs.String()
		if strings.Count(logs, "event=update.trigger_failed") != 1 || strings.Contains(logs, "event=update.requested") {
			t.Errorf("logs:\n%s", logs)
		}
		state := decodeUpdateState(t, h.do(http.MethodGet, "/api/v1/update", "", h.cookies, nil))
		if state.Updater == nil || state.Updater.State != down.State || state.Updater.Fix != down.Fix ||
			state.RequestPending {
			t.Errorf("state = %+v, updater = %+v", state, state.Updater)
		}

		starter.down = nil
		state = decodeUpdateState(t, h.do(http.MethodGet, "/api/v1/update", "", h.cookies, nil))
		if state.Updater != nil {
			t.Errorf("updater = %+v once it is ready, want none", state.Updater)
		}
		if rec = ask(); rec.Code != http.StatusAccepted || decodeUpdateState(t, rec).Updater != nil {
			t.Errorf("asked again: status = %d; body=%s", rec.Code, rec.Body)
		}
	}
}

// TestUpdateRequestIsStillThere: the answer must not say that nothing was changed.
func TestUpdateRequestIsStillThere(t *testing.T) {
	eachRequest(t, func(t *testing.T, h *stepUpHarness, dataDir string, ask func() *httptest.ResponseRecorder) {
		useStarter(h.server, &fakeStarter{start: func() error {
			if err := os.WriteFile(filepath.Join(dataDir, update.RequestName), []byte("{"), 0o600); err != nil {
				t.Error(err)
			}
			return &update.StarterError{State: update.StarterFailed, Name: "NiAC Update"}
		}})
		rec := ask()
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "may still take it") {
			t.Errorf("status = %d; body=%s", rec.Code, rec.Body)
		}
	})
}

// TestUpdateRollbackExpires: the page says that nothing took a rollback, and it can
// be asked for again.
func TestUpdateRollbackExpires(t *testing.T) {
	h, dataDir, _ := rollbackHarness(t, keptUpdate)
	if err := update.SaveRequest(dataDir, update.Request{
		Action: update.ActionRollback, Trigger: update.TriggerRequest, Version: "1.2.2",
		RequestedAt: time.Now().Add(-time.Hour), By: "admin",
	}); err != nil {
		t.Fatal(err)
	}
	state := decodeUpdateState(t, h.do(http.MethodGet, "/api/v1/update", "", h.cookies, nil))
	if state.RequestPending || state.RollbackPending || state.LastAttempt == nil ||
		state.LastAttempt.Outcome != update.OutcomeRollbackRefused {
		t.Fatalf("state = %+v, want no request and a refused rollback", state)
	}
	if logs := h.logs.String(); !strings.Contains(logs, "event=update.rollback_refused") {
		t.Fatalf("the refusal must be logged:\n%s", logs)
	}
	if rec := h.askUpdate("rollback", true); rec.Code != http.StatusAccepted {
		t.Fatalf("asked again: status = %d; body=%s", rec.Code, rec.Body)
	}
}

// TestUpdateStateReportsARunAndTheLastAttempt: the notice says when a running
// simulation holds the update back, and what the last attempt did.
func TestUpdateStateReportsARunAndTheLastAttempt(t *testing.T) {
	h, dataDir := updateStepUpHarness(t, "v1.3.0", update.Settings{Mode: update.ModeCheck})
	h.daemon.status.Running = true
	attempt := update.StatusFor(time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC), "1.2.3", "", update.ErrRunActive)
	if err := update.SaveStatus(dataDir, attempt); err != nil {
		t.Fatal(err)
	}
	rec := h.do(http.MethodGet, "/api/v1/update", "", h.cookies, nil)
	state := decodeUpdateState(t, rec)
	if !state.RunActive || state.LastAttempt == nil || state.LastAttempt.Outcome != update.OutcomeRunActive {
		t.Fatalf("state = %+v, want runActive and a run_active last attempt", state)
	}
}

// plantUndone puts what the updater leaves in the data directory there: the
// record of an update it undid, and the log lines of the same time.
func plantUndone(t *testing.T, dataDir, release string, cause update.Cause, until time.Time) {
	t.Helper()
	at := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	record := update.UndoneUpdate{Version: release, At: at, Reason: "it did not come up", Cause: cause, Until: until}
	if cause == update.CauseNoRoom {
		record.Room = 1 << 30
	}
	for name, v := range map[string]any{
		update.UndoneName:    record,
		update.UndoneLogName: map[string]any{"at": at, "lines": []string{"opening the library", "<b>out of memory</b>"}},
	} {
		data, err := json.Marshal(v)
		if err == nil {
			err = os.WriteFile(filepath.Join(dataDir, name), data, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpdateStateShowsAnUndoneRelease(t *testing.T) {
	ahead, passed := time.Now().Add(48*time.Hour).UTC(), time.Now().Add(-time.Minute).UTC()
	for name, tc := range map[string]struct {
		mode    update.Mode
		release string
		cause   update.Cause
		until   time.Time
		want    *UndoneUpdate
	}{
		"waits for a newer release": {
			mode: update.ModeAutomatic, release: "1.3.0", cause: update.CauseStartLimit,
			want: &UndoneUpdate{Version: "1.3.0", Cause: update.CauseStartLimit, Held: true},
		},
		"waits until a date": {
			mode: update.ModeCheck, release: "1.3.0", cause: update.CauseCutShort, until: ahead,
			want: &UndoneUpdate{Version: "1.3.0", Cause: update.CauseCutShort, Held: true, Until: &ahead},
		},
		"is tried again": {
			mode: update.ModeAutomatic, release: "1.3.0", cause: update.CauseFailed, until: passed,
			want: &UndoneUpdate{Version: "1.3.0", Cause: update.CauseFailed, Until: &passed},
		},
		"updates are off": {
			mode: update.ModeOff, release: "1.3.0", cause: update.CauseFailed, until: ahead,
			want: &UndoneUpdate{Version: "1.3.0", Cause: update.CauseFailed},
		},
		"held until there is room": {
			mode: update.ModeAutomatic, release: "1.3.0", cause: update.CauseNoRoom,
			want: &UndoneUpdate{Version: "1.3.0", Cause: update.CauseNoRoom, Held: true, Room: 1 << 30},
		},
		"this version runs now": {mode: update.ModeAutomatic, release: "1.2.3", cause: update.CauseFailed, until: ahead},
	} {
		t.Run(name, func(t *testing.T) {
			h, dataDir := updateStepUpHarness(t, "v1.3.0", update.Settings{Mode: tc.mode})
			h.server.cfg.Version = "1.2.3"
			plantUndone(t, dataDir, tc.release, tc.cause, tc.until)
			rec := h.do(http.MethodGet, "/api/v1/update", "", h.cookies, nil)
			if strings.Contains(rec.Body.String(), "out of memory") {
				t.Errorf("the state carries log lines: %s", rec.Body)
			}
			got := decodeUpdateState(t, rec).Undone
			if got != nil {
				if got.At.IsZero() {
					t.Error("no time given")
				}
				got.At = time.Time{}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("undone = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// The administrator in a browser gets the lines; TestUpdateScopes has the API
// tokens, which get none.
func TestUpdateUndoneLogIsForTheAdministrator(t *testing.T) {
	const path = "/api/v1/update/undone/log"
	h, dataDir := updateStepUpHarness(t, "v1.3.0", update.Settings{Mode: update.ModeCheck})
	h.server.cfg.Version = "1.2.3"
	if rec := h.do(http.MethodGet, path, "", h.cookies, nil); rec.Code != http.StatusOK ||
		strings.TrimSpace(rec.Body.String()) != `{"lines":[]}` {
		t.Errorf("with nothing undone: %d %s", rec.Code, rec.Body)
	}
	plantUndone(t, dataDir, "1.3.0", update.CauseStartSilent, time.Time{})
	if rec := h.do(http.MethodGet, path, "", nil, nil); rec.Code != http.StatusUnauthorized ||
		strings.Contains(rec.Body.String(), "out of memory") {
		t.Errorf("read by nobody: %d %s, want 401", rec.Code, rec.Body)
	}
	rec := h.do(http.MethodGet, path, "", h.cookies, nil)
	var got UpdateUndoneLog
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if want := []string{
		"opening the library",
		"<b>out of memory</b>",
	}; rec.Code != http.StatusOK ||
		!slices.Equal(got.Lines, want) {
		t.Errorf("read by the administrator: %d %q, want %q", rec.Code, got.Lines, want)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}
