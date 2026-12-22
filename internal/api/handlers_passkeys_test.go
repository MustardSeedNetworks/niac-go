// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/passkey"
	"github.com/go-webauthn/webauthn/protocol"

	"github.com/MustardSeedNetworks/roots/pkg/passkey/passkeytest"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

const (
	passkeyTestRPID   = "niac.example.com"
	passkeyTestOrigin = "https://niac.example.com:8445"
)

func newPasskeyHarness(t *testing.T) *factorsHarness {
	t.Helper()
	h := newFactorsHarness(t)
	if err := h.server.account.EnablePasskeys(passkey.ConfigFor(passkeyTestOrigin, 8445, "NIAC")); err != nil {
		t.Fatal(err)
	}
	return h
}

// ceremonyCookie is the one cookie a begin route set.
func ceremonyCookie(t *testing.T, rec *httptest.ResponseRecorder, path string) *http.Cookie {
	t.Helper()
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("begin set %d cookies, want the ceremony's", len(cookies))
	}
	c := cookies[0]
	if c.Path != path || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("ceremony cookie = %+v, want HttpOnly, Secure, SameSite=Strict on %s", c, path)
	}
	return c
}

// enrolPasskey adds a soft authenticator through the settings routes.
func (h *factorsHarness) enrolPasskey() *passkeytest.Authenticator {
	h.t.Helper()
	rec := h.as(h.cookies, http.MethodPost, "/api/v1/auth/passkeys/begin", "", h.grant())
	if rec.Code != http.StatusOK {
		h.t.Fatalf("passkeys begin: %d %s", rec.Code, rec.Body)
	}
	var options protocol.PublicKeyCredentialCreationOptions
	if err := json.Unmarshal(rec.Body.Bytes(), &options); err != nil {
		h.t.Fatal(err)
	}
	id, ok := options.User.ID.(string)
	if !ok {
		h.t.Fatalf("user.id is %T", options.User.ID)
	}
	var handle protocol.URLEncodedBase64
	if err := handle.UnmarshalJSON([]byte(`"` + id + `"`)); err != nil {
		h.t.Fatal(err)
	}
	cookie := ceremonyCookie(h.t, rec, account.WebAuthnRegisterFinishPath)
	auth := passkeytest.New(h.t, passkeyTestRPID, passkeyTestOrigin)
	body, err := json.Marshal(PasskeyFinishRequest{
		Name: "laptop", Credential: auth.Register(h.t, options.Challenge.String(), handle),
	})
	if err != nil {
		h.t.Fatal(err)
	}
	rec = h.as(
		append(slices.Clone(h.cookies), cookie),
		http.MethodPost,
		account.WebAuthnRegisterFinishPath,
		string(body),
		nil,
	)
	if rec.Code != http.StatusOK {
		h.t.Fatalf("passkeys finish: %d %s", rec.Code, rec.Body)
	}
	return auth
}

// passkeySignIn runs the sign-in routes with auth, carrying extra cookies.
func (h *factorsHarness) passkeySignIn(
	auth *passkeytest.Authenticator,
	extra []*http.Cookie,
) *httptest.ResponseRecorder {
	h.t.Helper()
	rec := h.do(http.MethodPost, "/api/v1/auth/passkey/login/begin", "", extra, nil)
	if rec.Code != http.StatusOK {
		h.t.Fatalf("login begin: %d %s", rec.Code, rec.Body)
	}
	var options protocol.PublicKeyCredentialRequestOptions
	if err := json.Unmarshal(rec.Body.Bytes(), &options); err != nil {
		h.t.Fatal(err)
	}
	cookie := ceremonyCookie(h.t, rec, account.WebAuthnLoginFinishPath)
	body := auth.Assert(h.t, options.Challenge.String(), auth.Handle)
	return h.do(
		http.MethodPost,
		account.WebAuthnLoginFinishPath,
		string(body),
		append(slices.Clone(extra), cookie),
		nil,
	)
}

func TestPasskeyRoutePolicy(t *testing.T) {
	manifest := fetchRouteManifest(t)
	for _, path := range []string{
		"/api/v1/auth/passkeys/begin", account.WebAuthnRegisterFinishPath,
		"/api/v1/auth/passkeys/rename", "/api/v1/auth/passkeys/remove",
	} {
		if p := manifest[path]; !p.Auth || !p.CSRF || !p.RateLimited || p.Scope != scopeAdmin {
			t.Errorf("%s policy = %+v, want auth + csrf + rate limit + admin scope", path, p)
		}
	}
	for _, path := range []string{
		"/api/v1/auth/passkey", "/api/v1/auth/passkey/login/begin", account.WebAuthnLoginFinishPath,
	} {
		if p := manifest[path]; p.Auth || p.CSRF || !p.RateLimited || p.Scope != "" {
			t.Errorf("%s policy = %+v, want a public, rate-limited route like login", path, p)
		}
	}
}

// Every route that changes state without a CSRF token is one a caller uses
// before it has a session, so it must sit behind the auth limiter.
func TestEveryCSRFExemptWriteIsRateLimited(t *testing.T) {
	for path, p := range fetchRouteManifest(t) {
		writes := slices.ContainsFunc(p.Methods, func(m string) bool {
			return m != http.MethodGet && m != http.MethodHead && m != http.MethodOptions
		})
		if writes && !p.CSRF && !p.Auth && !p.RateLimited {
			t.Errorf("%s: a public write with no CSRF token and no rate limit (%+v)", path, p)
		}
	}
}

func TestPasskeyConfigNamesTheOrigin(t *testing.T) {
	h := newFactorsHarness(t)
	var off PasskeyConfigResponse
	if rec := h.do(http.MethodGet, "/api/v1/auth/passkey", "", nil, nil); rec.Code != http.StatusOK ||
		json.Unmarshal(rec.Body.Bytes(), &off) != nil || off.Origin != "" {
		t.Fatalf("passkeys off: %d %s", rec.Code, rec.Body)
	}
	if rec := h.do(
		http.MethodPost,
		"/api/v1/auth/passkey/login/begin",
		"",
		nil,
		nil,
	); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("login begin with passkeys off: %d, want 503", rec.Code)
	}
	if err := h.server.account.EnablePasskeys(passkey.ConfigFor(passkeyTestOrigin, 8445, "NIAC")); err != nil {
		t.Fatal(err)
	}
	var on PasskeyConfigResponse
	if rec := h.do(
		http.MethodGet,
		"/api/v1/auth/passkey",
		"",
		nil,
		nil,
	); json.Unmarshal(
		rec.Body.Bytes(),
		&on,
	) != nil ||
		on.Origin != passkeyTestOrigin {
		t.Fatalf("passkeys on: %s", rec.Body)
	}
}

func TestPasskeyEnrolListRenameRemoveAndSignIn(t *testing.T) {
	h := newPasskeyHarness(t)
	auth := h.enrolPasskey()

	var listed []PasskeyResponse
	rec := h.as(h.cookies, http.MethodGet, "/api/v1/auth/passkeys", "", nil)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &listed) != nil || len(listed) != 1 ||
		listed[0].Name != "laptop" || listed[0].LastUsedAt != nil {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	id := listed[0].ID
	requireLogLine(t, h.logs.String(), "event=auth.factor.enrolled", "factor=passkey", "passkey=laptop",
		"username=admin")

	// A sign-in with an existing session ignores it and answers a new one.
	rec = h.passkeySignIn(auth, h.cookies)
	if rec.Code != http.StatusOK || len(rec.Result().Cookies()) < 2 {
		t.Fatalf("passkey sign-in: %d %s, cookies %v", rec.Code, rec.Body, rec.Result().Cookies())
	}
	if !strings.Contains(h.logs.String(), "event=auth.login") || !strings.Contains(h.logs.String(), "factor=passkey") {
		t.Errorf("sign-in not logged as a passkey login:\n%s", h.logs)
	}

	if rec = h.as(h.cookies, http.MethodPost, "/api/v1/auth/passkeys/rename",
		`{"id":"`+id+`","name":"work laptop"}`, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body)
	}
	if rec = h.as(h.cookies, http.MethodPost, "/api/v1/auth/passkeys/rename",
		`{"id":"`+id+`","name":""}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("rename to empty: %d, want 400", rec.Code)
	}
	if rec = h.as(
		h.cookies,
		http.MethodPost,
		"/api/v1/auth/passkeys/remove",
		`{"id":"`+id+`"}`,
		nil,
	); rec.Code != http.StatusForbidden {
		t.Fatalf("remove without a step-up: %d, want 403", rec.Code)
	}
	if rec = h.as(
		h.cookies,
		http.MethodPost,
		"/api/v1/auth/passkeys/remove",
		`{"id":"`+id+`"}`,
		h.grant(),
	); rec.Code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	requireLogLine(t, h.logs.String(), "event=auth.factor.removed", "factor=passkey", "username=admin")
	if rec = h.as(
		h.cookies,
		http.MethodPost,
		"/api/v1/auth/passkeys/remove",
		`{"id":"`+id+`"}`,
		h.grant(),
	); rec.Code != http.StatusNotFound {
		t.Fatalf("remove again: %d, want 404", rec.Code)
	}
}

func TestPasskeyBeginNeedsAStepUp(t *testing.T) {
	h := newPasskeyHarness(t)
	if rec := h.as(
		h.cookies,
		http.MethodPost,
		"/api/v1/auth/passkeys/begin",
		"",
		nil,
	); rec.Code != http.StatusForbidden {
		t.Fatalf("begin without a step-up: %d, want 403", rec.Code)
	}
}

func TestRefusedPasskeySignInIsLoggedAsForbidden(t *testing.T) {
	h := newPasskeyHarness(t)
	h.enrolPasskey()
	stranger := passkeytest.New(t, passkeyTestRPID, passkeyTestOrigin)
	stranger.Handle = []byte("someone-else")
	rec := h.passkeySignIn(stranger, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown passkey: %d %s, want 401", rec.Code, rec.Body)
	}
	if got := rec.Result().Cookies(); len(got) != 1 || got[0].MaxAge >= 0 {
		t.Errorf("refusal must expire only the ceremony cookie, got %v", got)
	}
	if !strings.Contains(h.logs.String(), "event=auth.forbidden") ||
		!strings.Contains(h.logs.String(), "reason=credentials") {
		t.Errorf("refusal not logged as auth.forbidden:\n%s", h.logs)
	}
}
