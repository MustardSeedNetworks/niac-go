// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

const sessionScenario = "devices:\n  - name: r1\n    type: router\n    mac: \"02:00:00:00:00:01\"\n    ips: [\"192.0.2.1\"]\n"

func unsavedRequest(
	t *testing.T, scope tokenstore.TokenScope, daemon *preflightDaemon, method, path, body string,
) (*Server, *httptest.ResponseRecorder) {
	t.Helper()
	server, mux, token := newLibraryInstallServer(t, scope)
	server.daemon = daemon
	server.UpdateSimulationSession("lab", nil, &config.Config{}, "", "eth0", nil)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return server, rec
}

func TestEndingAnUnsavedSession(t *testing.T) {
	stop, forget := func(d *preflightDaemon) string { return d.stopped }, func(d *preflightDaemon) string { return d.forgotten }
	for _, tt := range []struct {
		path, code string
		ended      func(*preflightDaemon) string
	}{
		{"/api/v1/simulation?sessionId=lab", "stop_unsaved", stop},
		{"/api/v1/sessions/lab?", "stop_unsaved", stop},
		{"/api/v1/simulation/recovery?sessionId=lab", "forget_unsaved", forget},
	} {
		t.Run(tt.path, func(t *testing.T) {
			daemon := &preflightDaemon{scenario: SessionScenario{Unsaved: true}}
			for _, query := range []string{"", "&discardUnsaved=false", "&discardUnsaved="} {
				_, rec := unsavedRequest(t, tokenstore.ScopeAdmin, daemon, http.MethodDelete, tt.path+query, "")
				if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), tt.code) {
					t.Fatalf("%q = %d %s, want 409 %s", query, rec.Code, rec.Body, tt.code)
				}
				if got := tt.ended(daemon); got != "" {
					t.Fatalf("%q ended session %q", query, got)
				}
			}
			_, rec := unsavedRequest(
				t, tokenstore.ScopeAdmin, daemon, http.MethodDelete, tt.path+"&discardUnsaved=true", "")
			if rec.Code != http.StatusOK || tt.ended(daemon) != "lab" {
				t.Fatalf("discard = %d %s, ended %q", rec.Code, rec.Body, tt.ended(daemon))
			}
		})
	}
}

func TestSimulationUnsaved(t *testing.T) {
	for _, tt := range []struct {
		name, query string
		daemon      *preflightDaemon
		status      int
		want        string
	}{
		{"unsaved", "?sessionId=lab", &preflightDaemon{scenario: SessionScenario{Unsaved: true}}, http.StatusOK, `"unsaved":true`},
		{"saved", "", &preflightDaemon{}, http.StatusOK, `"unsaved":false`},
		{"no such session", "?sessionId=lab", &preflightDaemon{scenarioErr: ErrSimulationSessionNotFound}, http.StatusNotFound, ""},
		{"unreadable", "", &preflightDaemon{scenarioErr: errors.New("disk")}, http.StatusInternalServerError, ""},
		{"invalid ID", "?sessionId=a%2Fb", &preflightDaemon{}, http.StatusBadRequest, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, rec := unsavedRequest(
				t, tokenstore.ScopeReadOnly, tt.daemon, http.MethodGet, "/api/v1/simulation/unsaved"+tt.query, "")
			body := strings.ReplaceAll(rec.Body.String(), " ", "")
			if rec.Code != tt.status || !strings.Contains(body, tt.want) {
				t.Fatalf("answer = %d %s, want %d %s", rec.Code, body, tt.status, tt.want)
			}
		})
	}
}

func TestSaveTheScenarioOfASession(t *testing.T) {
	body := func(fields map[string]string) string {
		data, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	request := body(map[string]string{"name": "kept", "fromSession": "lab"})
	daemon := &preflightDaemon{scenario: SessionScenario{Content: sessionScenario, Unsaved: true}}
	const path = "/api/v1/library/networks"

	server, rec := unsavedRequest(t, tokenstore.ScopeReadWrite, daemon, http.MethodPost, path, request)
	if rec.Code != http.StatusCreated {
		t.Fatalf("save = %d %s", rec.Code, rec.Body)
	}
	saved, err := server.library.ReadNetwork("kept")
	if err != nil || saved.Content != sessionScenario {
		t.Fatalf("saved = %+v, %v; want the session's scenario unchanged", saved, err)
	}
	if _, err = server.library.SaveNew("kept", []byte("other")); err == nil {
		t.Fatal("a second save replaced the scenario")
	}

	for _, tt := range []struct {
		name   string
		scope  tokenstore.TokenScope
		daemon *preflightDaemon
		body   string
		status int
	}{
		{"read-only", tokenstore.ScopeReadOnly, daemon, request, http.StatusForbidden},
		{"no name", tokenstore.ScopeReadWrite, daemon, body(map[string]string{"fromSession": "lab"}), http.StatusBadRequest},
		{
			"content too", tokenstore.ScopeReadWrite, daemon,
			body(map[string]string{"name": "kept", "fromSession": "lab", "content": sessionScenario}), http.StatusBadRequest,
		},
		{
			"name of an example", tokenstore.ScopeReadWrite, daemon,
			body(map[string]string{"name": "hospital", "fromSession": "lab"}), http.StatusConflict,
		},
		{
			"no such session", tokenstore.ScopeReadWrite,
			&preflightDaemon{scenarioErr: ErrSimulationSessionNotFound}, request, http.StatusNotFound,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, refused := unsavedRequest(
				t, tt.scope, tt.daemon, http.MethodPost, path, tt.body); refused.Code != tt.status {
				t.Fatalf("answer = %d %s, want %d", refused.Code, refused.Body, tt.status)
			}
		})
	}
}

func TestSaveAScenarioThatIsRefusedToday(t *testing.T) {
	const refused = "devices:  # a comment stays\n  - name: r1\n    no_such_key: 7\n"
	daemon := &preflightDaemon{scenario: SessionScenario{Content: refused, Unsaved: true}}
	server, rec := unsavedRequest(t, tokenstore.ScopeReadWrite, daemon, http.MethodPost,
		"/api/v1/library/networks", `{"name":"kept","fromSession":"lab"}`)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), "no_such_key") {
		t.Fatalf("save = %d %s, want a success that names the problem", rec.Code, rec.Body)
	}
	if saved, err := server.library.ReadNetwork("kept"); err != nil || saved.Content != refused {
		t.Fatalf("saved = %+v, %v; want the scenario unchanged", saved, err)
	}
}
