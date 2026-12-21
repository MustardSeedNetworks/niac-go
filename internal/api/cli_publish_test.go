// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"

	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
)

// cliCredential is the credential the daemon currently publishes, "" when
// there is none.
func (h *accountHarness) cliCredential() string {
	h.t.Helper()
	cred, err := ReadCLICredential(h.server.cfg.DataDir)
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	if err != nil {
		h.t.Fatal(err)
	}
	return cred.Token
}

func (h *accountHarness) scopeWithBearer(token string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(http.MethodGet, "/api/v1/auth/scope", "", nil, map[string]string{"Authorization": "Bearer " + token})
}

// recoverAccount runs recovery the way the operator does on the host.
func (h *accountHarness) recoverAccount(newPassword string) {
	h.t.Helper()
	rec := h.do(http.MethodGet, "/api/v1/recovery/status", "", nil, nil)
	var status recovery.Status
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(status.TriggerStep.File, nil, 0o600); err != nil {
		h.t.Fatal(err)
	}
	rec = h.do(http.MethodGet, "/api/v1/recovery/status", "", nil, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		h.t.Fatal(err)
	}
	token, err := os.ReadFile(status.TokenStep.File)
	if err != nil {
		h.t.Fatal(err)
	}
	body := `{"token":"` + strings.TrimSpace(string(token)) + `","password":"` + newPassword + `"}`
	if rec = h.do(http.MethodPost, "/api/v1/recovery/complete", body, nil, nil); rec.Code != http.StatusNoContent {
		h.t.Fatalf("recovery = %d %s", rec.Code, rec.Body)
	}
}

// Before setup there is no administrator to speak for, so nothing is
// published, and the refusal says how to set one up. Setup publishes the
// credential; it is admin and names the account.
func TestCLICredentialIsPublishedBySetup(t *testing.T) {
	h := newAccountHarness(t)
	if got := h.cliCredential(); got != "" {
		t.Fatal("an unclaimed daemon published a CLI credential")
	}
	rec := h.scopeWithBearer("anything")
	var refusal apierr.Body
	if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil || rec.Code != http.StatusUnauthorized ||
		!strings.Contains(refusal.Hint, "`niac setup --generate-password`") {
		t.Fatalf("refusal before setup = %d %+v %v; want 401 naming `niac setup --generate-password`",
			rec.Code, refusal, err)
	}

	h.setUp()
	credential := h.cliCredential()
	if credential == "" {
		t.Fatal("setup did not publish a CLI credential")
	}
	rec = h.scopeWithBearer(credential)
	var scope AuthScopeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &scope); err != nil || rec.Code != http.StatusOK ||
		scope.Scope != "admin" || scope.Username != "admin" || scope.Browser {
		t.Fatalf("CLI credential = %d %+v %v; want admin for the administrator, not a browser", rec.Code, scope, err)
	}
}

// The credential names the certificate the daemon serves, so the CLI can
// verify a daemon whose certificate names no loopback address before it
// sends the bearer.
func TestCLICredentialPinsTheServedCertificate(t *testing.T) {
	h := newAccountHarness(t)
	h.setUp()
	cred, err := ReadCLICredential(h.server.cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	served, err := httpserver.FingerprintFile(h.server.activeCertPath())
	if err != nil {
		t.Fatal(err)
	}
	if cred.TLSFingerprint != served {
		t.Errorf("published pin = %q, want the served certificate %q", cred.TLSFingerprint, served)
	}
	// scripts/lab reads the token as the file's fourth "-separated field.
	raw, err := os.ReadFile(CLITokenPath(h.server.cfg.DataDir))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"token":"` + cred.Token + `"`; !strings.HasPrefix(string(raw), want) {
		t.Errorf("published file = %s, want it to open with %s", raw, want)
	}
}

// The credential is published for a command line that sends it as a bearer;
// a copy planted in the session cookie is refused.
func TestCLICredentialIsNotACookie(t *testing.T) {
	h := newAccountHarness(t)
	h.setUp()
	cookie := &http.Cookie{Name: "niac_access", Value: h.cliCredential()}
	if rec := h.do(http.MethodGet, "/api/v1/auth/scope", "", []*http.Cookie{cookie}, nil); rec.Code !=
		http.StatusUnauthorized {
		t.Fatalf("CLI credential as the session cookie = %d, want 401", rec.Code)
	}
}

// Recovery moves the account epoch on: the credential published before it is
// refused, and a fresh one is published.
func TestRecoveryEndsTheCLICredential(t *testing.T) {
	h := newAccountHarness(t)
	h.setUp()
	before := h.cliCredential()

	h.recoverAccount("violet umbrella marching sideways 7")

	if rec := h.scopeWithBearer(before); rec.Code != http.StatusUnauthorized {
		t.Fatalf("CLI credential issued before recovery = %d, want 401", rec.Code)
	}
	after := h.cliCredential()
	if after == "" || after == before {
		t.Fatal("recovery did not publish a fresh CLI credential")
	}
	if rec := h.scopeWithBearer(after); rec.Code != http.StatusOK {
		t.Fatalf("CLI credential published after recovery = %d, want 200", rec.Code)
	}
}

// A command that started on a credential the daemon has since replaced, and
// whose credential has since ended, re-reads the published file and carries
// on, for a read and for a write.
func TestRepublishedCredentialKeepsARunningCommandWorking(t *testing.T) {
	h := newAccountHarness(t)
	h.server.SetDaemonController(&nilDaemonController{})
	h.setUp()
	held := h.cliCredential()

	srv := httptest.NewTLSServer(h.mux)
	t.Cleanup(srv.Close)
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	client, err := cliclient.New(cliclient.Config{
		BaseURL: srv.URL, Token: held, CertPEM: certPEM, CertSource: "test server",
		Reload: h.cliCredential,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Two are kept, so the held credential ends at the second republish.
	for range 2 {
		if err = h.server.republishCLIToken(); err != nil {
			t.Fatal(err)
		}
	}
	if rec := h.scopeWithBearer(held); rec.Code != http.StatusUnauthorized {
		t.Fatalf("held credential after two republishes = %d, want it ended", rec.Code)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if _, err = client.Sessions(ctx); err != nil {
		t.Fatalf("read after the republish: %v", err)
	}
	if err = h.server.republishCLIToken(); err != nil {
		t.Fatal(err)
	}
	if err = h.server.republishCLIToken(); err != nil {
		t.Fatal(err)
	}
	if err = client.StopSimulation(ctx, "no-such-session"); errors.Is(err, cliclient.ErrUnauthorized) {
		t.Fatalf("write after the republish was refused: %v", err)
	}
}
