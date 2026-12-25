// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/passkey/passkeytest"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"
	"github.com/go-webauthn/webauthn/protocol"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
)

const (
	recoverBegin    = account.PasskeyRecoveryPath + "begin"
	recoverFinish   = account.PasskeyRecoveryPath + "finish"
	recoverComplete = account.PasskeyRecoveryPath + "complete"
	recoveredWord   = "violet umbrella marching sideways 7"
)

// proveForRecovery runs begin and finish with auth.
func (h *factorsHarness) proveForRecovery(
	auth *passkeytest.Authenticator, extra []*http.Cookie,
) *httptest.ResponseRecorder {
	h.t.Helper()
	rec := h.do(http.MethodPost, recoverBegin, "", extra, nil)
	if rec.Code != http.StatusOK {
		h.t.Fatalf("recovery begin: %d %s", rec.Code, rec.Body)
	}
	var options protocol.PublicKeyCredentialRequestOptions
	if err := json.Unmarshal(rec.Body.Bytes(), &options); err != nil {
		h.t.Fatal(err)
	}
	cookie := ceremonyCookie(h.t, rec, account.PasskeyRecoveryPath)
	body := auth.Assert(h.t, options.Challenge.String(), auth.Handle)
	return h.do(http.MethodPost, recoverFinish, string(body), append([]*http.Cookie{cookie}, extra...), nil)
}

// recoveryGrant is the grant and browser cookie a verified passkey earns.
func (h *factorsHarness) recoveryGrant(
	auth *passkeytest.Authenticator, extra []*http.Cookie,
) (string, *http.Cookie) {
	h.t.Helper()
	rec := h.proveForRecovery(auth, extra)
	var grant recovery.PasskeyGrant
	if err := json.Unmarshal(rec.Body.Bytes(), &grant); err != nil || rec.Code != http.StatusOK || grant.Grant == "" {
		h.t.Fatalf("recovery finish = %d %s, want a grant", rec.Code, rec.Body)
	}
	return grant.Grant, ceremonyCookie(h.t, rec, account.PasskeyRecoveryPath)
}

func (h *factorsHarness) spendGrant(grant, password string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	h.t.Helper()
	body, err := json.Marshal(recovery.PasskeyCompleteRequest{Grant: grant, Password: password})
	if err != nil {
		h.t.Fatal(err)
	}
	return h.do(http.MethodPost, recoverComplete, string(body), cookies, nil)
}

func TestPasskeyRecoveryRoutePolicy(t *testing.T) {
	manifest := fetchRouteManifest(t)
	for _, path := range []string{recoverBegin, recoverFinish, recoverComplete} {
		p, ok := manifest[path]
		if !ok || p.Auth || p.CSRF || !p.RateLimited || p.Scope != "" {
			t.Errorf("%s policy = %+v, want a public, rate-limited route like login", path, p)
		}
	}
}

// finish earns only a grant, a signed-in caller's session is neither needed
// nor used, and complete ends every session, the caller's and the CLI's
// included, while the second factors stay.
func TestPasskeyRecoveryResetsThePasswordAndEndsEverySession(t *testing.T) {
	h := newPasskeyHarness(t)
	auth := h.enrolPasskey()
	secret := h.enrolTOTP()
	h.server.cfg.TokenFile = "tokens.json"
	h.server.SetTokens([]tokenstore.ScopedToken{
		{Value: "reader", Scope: tokenstore.ScopeReadOnly}, {Value: "writer", Scope: tokenstore.ScopeReadWrite},
	})

	// The signed-in browser sends its session with no CSRF token.
	grant, cookie := h.recoveryGrant(auth, h.cookies)
	rec := h.spendGrant(grant, recoveredWord, append([]*http.Cookie{cookie}, h.cookies...)...)
	if rec.Code != http.StatusOK {
		t.Fatalf("recovery complete = %d %s, want 200", rec.Code, rec.Body)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"apiTokens":2,"apiTokensInFile":true}` {
		t.Errorf("recovery answered %s, want the two tokens of the file", got)
	}
	if got := rec.Result().Cookies(); len(got) != 1 || got[0].Name != cookie.Name || got[0].MaxAge >= 0 {
		t.Errorf("complete set %v, want only the spent recovery cookie: recovery opens no session", got)
	}
	requireLogLine(t, h.logs.String(), "event=auth.recovery", "factor=passkey", "username=admin")

	if rec = h.do(http.MethodGet, "/api/v1/auth/scope", "", h.cookies, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("a session from before the recovery = %d, want 401", rec.Code)
	}
	if rec = h.login(accountTestPassword); rec.Code != http.StatusUnauthorized {
		t.Errorf("the old password = %d, want 401", rec.Code)
	}
	var step struct {
		TOTPRequired bool   `json:"totpRequired"`
		Challenge    string `json:"challenge"`
	}
	rec = h.login(recoveredWord)
	if err := json.Unmarshal(rec.Body.Bytes(), &step); err != nil || !step.TOTPRequired {
		t.Fatalf("the new password = %d %s, want the kept authenticator app's step", rec.Code, rec.Body)
	}
	if rec = h.loginTOTP(step.Challenge, totpCode(t, secret, 1)); rec.Code != http.StatusOK {
		t.Errorf("the kept authenticator app = %d %s", rec.Code, rec.Body)
	}
	if rec = h.passkeySignIn(auth, nil); rec.Code != http.StatusOK {
		t.Errorf("the kept passkey = %d %s", rec.Code, rec.Body)
	}
	if rec = h.spendGrant(grant, recoveredWord, cookie); rec.Code != http.StatusUnauthorized {
		t.Errorf("a spent grant = %d %s, want 401", rec.Code, rec.Body)
	}
}

// finish hands out a grant and changes nothing else.
func TestPasskeyRecoveryFinishOpensNoSession(t *testing.T) {
	h := newPasskeyHarness(t)
	auth := h.enrolPasskey()
	_, cookie := h.recoveryGrant(auth, nil)
	rec := h.do(http.MethodGet, "/api/v1/auth/scope", "", []*http.Cookie{cookie}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("the recovery cookie on an authenticated route = %d, want 401", rec.Code)
	}
	if rec = h.do(http.MethodGet, "/api/v1/auth/scope", "", h.cookies, nil); rec.Code != http.StatusOK {
		t.Errorf("a session while a recovery is unfinished = %d, want 200", rec.Code)
	}
	if rec = h.login(accountTestPassword); rec.Code != http.StatusOK {
		t.Errorf("the password while a recovery is unfinished = %d, want 200", rec.Code)
	}
}

func TestPasskeyRecoveryRefusals(t *testing.T) {
	h := newPasskeyHarness(t)
	auth := h.enrolPasskey()

	stranger := passkeytest.New(t, passkeyTestRPID, passkeyTestOrigin)
	stranger.Handle = []byte("someone-else")
	if rec := h.proveForRecovery(stranger, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("an unknown passkey = %d %s, want 401", rec.Code, rec.Body)
	}
	requireLogLine(t, h.logs.String(), "event=auth.forbidden", "reason=credentials", "source=recovery")

	// A sign-in proof does not recover.
	rec := h.do(http.MethodPost, "/api/v1/auth/passkey/login/begin", "", nil, nil)
	signIn := ceremonyCookie(t, rec, account.WebAuthnLoginFinishPath)
	signIn.Name = "niac_passkey_recovery"
	if rec = h.do(
		http.MethodPost,
		recoverFinish,
		"{}",
		[]*http.Cookie{signIn},
		nil,
	); rec.Code != http.StatusUnauthorized {
		t.Errorf("a sign-in ceremony at recovery = %d %s, want 401", rec.Code, rec.Body)
	}

	grant, cookie := h.recoveryGrant(auth, nil)
	_, otherBrowser := h.recoveryGrant(auth, nil)
	for name, cookies := range map[string][]*http.Cookie{"no cookie": nil, "another browser": {otherBrowser}} {
		if rec = h.spendGrant(grant, recoveredWord, cookies...); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s = %d %s, want 401", name, rec.Code, rec.Body)
		}
	}

	rec = h.spendGrant(grant, "short", cookie)
	if failure := decodeFailure(t, rec); rec.Code != http.StatusBadRequest || failure.Field != "password" {
		t.Errorf("a refused password = %d %s, want 400 on field password", rec.Code, rec.Body)
	}
	if rec = h.spendGrant(grant, recoveredWord, cookie); rec.Code != http.StatusOK {
		t.Errorf("the grant after a refused password = %d %s, want it still usable", rec.Code, rec.Body)
	}
	if strings.Contains(h.logs.String(), grant) {
		t.Error("the grant reached the log")
	}
}
