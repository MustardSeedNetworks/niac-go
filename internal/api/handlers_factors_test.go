// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	pqtotp "github.com/pquerna/otp/totp"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

// totpCode is the code for secret at now plus offset steps. Each code is
// accepted once, so a test that checks several takes each from its own step.
func totpCode(t *testing.T, secret string, offset int) string {
	t.Helper()
	code, err := pqtotp.GenerateCode(secret, time.Now().Add(time.Duration(offset)*30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	return code
}

// factorsHarness is a signed-in administrator with helpers for the settings
// routes.
type factorsHarness struct {
	*stepUpHarness
}

func newFactorsHarness(t *testing.T) *factorsHarness {
	t.Helper()
	return &factorsHarness{newStepUpHarness(t)}
}

// as sends a CSRF-carrying request for the session in cookies.
func (h *factorsHarness) as(
	cookies []*http.Cookie, method, path, body string, extra map[string]string,
) *httptest.ResponseRecorder {
	h.t.Helper()
	header := map[string]string{"X-Csrf-Token": h.csrfFor(cookies)}
	maps.Copy(header, extra)
	return h.do(method, path, body, cookies, header)
}

func (h *factorsHarness) grant() map[string]string {
	h.t.Helper()
	status, grant, failed := h.stepUp(accountTestPassword)
	if status != http.StatusOK {
		h.t.Fatalf("step-up: %d %+v", status, failed)
	}
	return map[string]string{StepUpHeader: grant.Token}
}

// beginTOTP begins an enrolment for the session in cookies, stepped up.
func (h *factorsHarness) beginTOTP(cookies []*http.Cookie) string {
	h.t.Helper()
	rec := h.as(cookies, http.MethodPost, "/api/v1/auth/totp/begin", "", h.grant())
	if rec.Code != http.StatusOK {
		h.t.Fatalf("totp begin: %d %s", rec.Code, rec.Body)
	}
	var enrolment TOTPEnrolmentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &enrolment); err != nil {
		h.t.Fatal(err)
	}
	if enrolment.Secret == "" || !strings.HasPrefix(enrolment.URI, "otpauth://totp/") {
		h.t.Fatalf("enrolment = %+v", enrolment)
	}
	return enrolment.Secret
}

// enrolTOTP enrols a factor for the harness session and returns its secret.
// The confirming code is from the previous step, leaving now and later free.
func (h *factorsHarness) enrolTOTP() string {
	h.t.Helper()
	secret := h.beginTOTP(h.cookies)
	body := `{"code":"` + totpCode(h.t, secret, -1) + `"}`
	rec := h.as(h.cookies, http.MethodPost, "/api/v1/auth/totp/confirm", body, nil)
	if rec.Code != http.StatusNoContent {
		h.t.Fatalf("totp confirm: %d %s", rec.Code, rec.Body)
	}
	return secret
}

func (h *factorsHarness) login(password string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(http.MethodPost, "/api/v1/auth/login", `{"username":"admin","password":"`+password+`"}`, nil, nil)
}

// challenge signs in with the right password and returns the TOTP challenge.
func (h *factorsHarness) challenge() string {
	h.t.Helper()
	rec := h.login(accountTestPassword)
	if rec.Code != http.StatusOK {
		h.t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	var due TOTPRequiredResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &due); err != nil {
		h.t.Fatal(err)
	}
	if !due.TOTPRequired || due.Challenge == "" || len(rec.Result().Cookies()) != 0 {
		h.t.Fatalf("password with TOTP on: %s, cookies %v; want a challenge and no session",
			rec.Body, rec.Result().Cookies())
	}
	return due.Challenge
}

func (h *factorsHarness) loginTOTP(challenge, code string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(http.MethodPost, "/api/v1/auth/login/totp", `{"challenge":"`+challenge+`","code":"`+code+`"}`, nil, nil)
}

func decodeFailure(t *testing.T, rec *httptest.ResponseRecorder) apiErrorBody {
	t.Helper()
	var failed apiErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &failed); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return failed
}

func TestTOTPEnrolThenSignInTakesACode(t *testing.T) {
	h := newFactorsHarness(t)
	secret := h.enrolTOTP()

	rec := h.as(h.cookies, http.MethodGet, "/api/v1/auth/totp", "", nil)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"enabled":true}` {
		t.Fatalf("status: %d %s", rec.Code, rec.Body)
	}

	challenge := h.challenge()
	rec = h.loginTOTP(challenge, "000000")
	if failed := decodeFailure(t, rec); rec.Code != http.StatusUnauthorized || failed.Field != "code" {
		t.Fatalf("wrong code: %d %+v, want 401 on field code", rec.Code, failed)
	}
	rec = h.loginTOTP(challenge, totpCode(t, secret, 0))
	if failed := decodeFailure(t, rec); rec.Code != http.StatusUnauthorized || failed.Field != "" {
		t.Fatalf("spent challenge: %d %+v, want 401 naming no field", rec.Code, failed)
	}

	rec = h.loginTOTP(h.challenge(), totpCode(t, secret, 0))
	if rec.Code != http.StatusOK || len(rec.Result().Cookies()) == 0 {
		t.Fatalf("right code: %d %s", rec.Code, rec.Body)
	}
	rec = h.loginTOTP(h.challenge(), totpCode(t, secret, 0))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("replayed code: %d, want 401", rec.Code)
	}
	logs := h.logs.String()
	if !strings.Contains(logs, "event=auth.login") || !strings.Contains(logs, "reason=credentials") {
		t.Fatalf("TOTP sign-in must be audited, success and failure:\n%s", logs)
	}
}

func TestTOTPConfirmFromAnotherSessionFails(t *testing.T) {
	h := newFactorsHarness(t)
	rec := h.login(accountTestPassword)
	if rec.Code != http.StatusOK {
		t.Fatalf("second login: %d %s", rec.Code, rec.Body)
	}
	other := rec.Result().Cookies()

	secret := h.beginTOTP(h.cookies)
	body := `{"code":"` + totpCode(t, secret, -1) + `"}`
	rec = h.as(other, http.MethodPost, "/api/v1/auth/totp/confirm", body, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("confirm from another session: %d %s, want 409", rec.Code, rec.Body)
	}
	rec = h.as(h.cookies, http.MethodPost, "/api/v1/auth/totp/confirm", body, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("confirm from the session that began it: %d %s", rec.Code, rec.Body)
	}
}

func TestTOTPRoutesNeedABrowserSession(t *testing.T) {
	h := newFactorsHarness(t)
	local, err := h.server.account.IssueLocal()
	if err != nil {
		t.Fatal(err)
	}
	for _, bearer := range []string{h.bearer, local.Token} {
		header := map[string]string{
			"Authorization": "Bearer " + bearer,
			"X-Csrf-Token":  testCSRFToken(t, h.server, bearer),
		}
		for _, call := range []struct{ method, path, body string }{
			{http.MethodGet, "/api/v1/auth/totp", ""},
			{http.MethodPost, "/api/v1/auth/totp/begin", ""},
			{http.MethodPost, "/api/v1/auth/totp/confirm", `{"code":"123456"}`},
			{http.MethodPost, "/api/v1/auth/totp/disable", `{"code":"123456"}`},
			{
				http.MethodPost, "/api/v1/auth/password",
				`{"currentPassword":"` + accountTestPassword + `","newPassword":"a brand new long passphrase 7"}`,
			},
		} {
			rec := h.do(call.method, call.path, call.body, nil, header)
			if rec.Code != http.StatusForbidden {
				t.Errorf("%s %s with a bearer token: %d %s, want 403", call.method, call.path, rec.Code, rec.Body)
			}
		}
	}
	if !strings.Contains(h.logs.String(), "reason=scope") {
		t.Fatalf("refusals must be audited as scope:\n%s", h.logs)
	}
}

func TestTOTPBeginAndDisableNeedAStepUp(t *testing.T) {
	h := newFactorsHarness(t)
	rec := h.as(h.cookies, http.MethodPost, "/api/v1/auth/totp/begin", "", nil)
	if failed := decodeFailure(t, rec); rec.Code != http.StatusForbidden || failed.Field != StepUpHeader {
		t.Fatalf("begin without step-up: %d %+v", rec.Code, failed)
	}
	secret := h.enrolTOTP()
	body := `{"code":"` + totpCode(t, secret, 0) + `"}`
	rec = h.as(h.cookies, http.MethodPost, "/api/v1/auth/totp/disable", body, nil)
	if failed := decodeFailure(t, rec); rec.Code != http.StatusForbidden || failed.Field != StepUpHeader {
		t.Fatalf("disable without step-up: %d %+v", rec.Code, failed)
	}
}

// requireLogLine fails the test unless one line of logs carries every
// fragment, so attributes of different records are not mistaken for one.
func requireLogLine(t *testing.T, logs string, fragments ...string) {
	t.Helper()
	for line := range strings.SplitSeq(logs, "\n") {
		if !slices.ContainsFunc(fragments, func(f string) bool { return !strings.Contains(line, f) }) {
			return
		}
	}
	t.Errorf("no log line with %q in:\n%s", fragments, logs)
}

// requireNoLogLine fails the test if any line of logs carries fragment.
func requireNoLogLine(t *testing.T, logs, fragment string) {
	t.Helper()
	if strings.Contains(logs, fragment) {
		t.Errorf("unexpected %q in:\n%s", fragment, logs)
	}
}

func TestTOTPDisableNeedsACurrentCode(t *testing.T) {
	h := newFactorsHarness(t)
	secret := h.enrolTOTP()
	requireLogLine(t, h.logs.String(), "event=auth.factor.enrolled", "factor=totp", "username=admin")

	rec := h.as(h.cookies, http.MethodPost, "/api/v1/auth/totp/disable", `{"code":"000000"}`, h.grant())
	if failed := decodeFailure(t, rec); rec.Code != http.StatusForbidden || failed.Field != "code" {
		t.Fatalf("wrong code: %d %+v, want 403 on field code", rec.Code, failed)
	}
	body := `{"code":"` + totpCode(t, secret, 0) + `"}`
	rec = h.as(h.cookies, http.MethodPost, "/api/v1/auth/totp/disable", body, h.grant())
	if rec.Code != http.StatusNoContent {
		t.Fatalf("disable: %d %s", rec.Code, rec.Body)
	}
	requireLogLine(t, h.logs.String(), "event=auth.factor.removed", "factor=totp", "username=admin")
	if rec = h.login(accountTestPassword); rec.Code != http.StatusOK || len(rec.Result().Cookies()) == 0 {
		t.Fatalf("password sign-in after disable: %d %s", rec.Code, rec.Body)
	}
}

// TestWrongCodesLockLikeWrongPasswords: password and code failures share the
// guard, and a correct password alone does not clear them.
func TestWrongCodesLockLikeWrongPasswords(t *testing.T) {
	h := newFactorsHarness(t)
	h.enrolTOTP()
	for range account.MaxFailedLogins - 1 {
		h.login("wrong password here")
	}
	if rec := h.loginTOTP(h.challenge(), "000000"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong code: %d", rec.Code)
	}
	if rec := h.login(accountTestPassword); rec.Code != http.StatusUnauthorized {
		t.Fatalf("after five failures the password must be refused: %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(h.logs.String(), "reason=locked") {
		t.Fatalf("the locked refusal must be audited:\n%s", h.logs)
	}
}

// TestCompletedSignInClearsFailures: a password-and-code sign-in resets the
// count, as a password-only sign-in does.
func TestCompletedSignInClearsFailures(t *testing.T) {
	h := newFactorsHarness(t)
	secret := h.enrolTOTP()
	for range account.MaxFailedLogins - 1 {
		h.login("wrong password here")
	}
	if rec := h.loginTOTP(h.challenge(), totpCode(t, secret, 0)); rec.Code != http.StatusOK {
		t.Fatalf("sign-in: %d %s", rec.Code, rec.Body)
	}
	for range account.MaxFailedLogins - 1 {
		h.login("wrong password here")
	}
	h.challenge()
}

func TestChangePassword(t *testing.T) {
	const next = "a brand new long passphrase 7"
	change := func(h *factorsHarness, current, newPassword string) *httptest.ResponseRecorder {
		return h.as(h.cookies, http.MethodPost, "/api/v1/auth/password",
			`{"currentPassword":"`+current+`","newPassword":"`+newPassword+`"}`, nil)
	}
	tests := []struct {
		name, current, next string
		want                int
		wantField           string
		wantCode            apierr.Code
	}{
		{
			"wrong current", "not the password at all 99", next,
			http.StatusForbidden, "password", apierr.PermissionDenied,
		},
		{
			"policy refusal", accountTestPassword, "short",
			http.StatusBadRequest, "newPassword", apierr.InvalidInput,
		},
		{
			"same password", accountTestPassword, accountTestPassword,
			http.StatusBadRequest, "newPassword", apierr.InvalidInput,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newFactorsHarness(t)
			rec := change(h, tt.current, tt.next)
			failed := decodeFailure(t, rec)
			if rec.Code != tt.want || failed.Field != tt.wantField || failed.Code != tt.wantCode {
				t.Fatalf("%d %+v, want %d %s on %s", rec.Code, failed, tt.want, tt.wantCode, tt.wantField)
			}
			requireNoLogLine(t, h.logs.String(), "event=auth.password_changed")
		})
	}

	t.Run("changed", func(t *testing.T) {
		h := newFactorsHarness(t)
		rec := h.login(accountTestPassword)
		other := rec.Result().Cookies()

		rec = change(h, accountTestPassword, next)
		if rec.Code != http.StatusOK || len(rec.Result().Cookies()) == 0 {
			t.Fatalf("change: %d %s", rec.Code, rec.Body)
		}
		fresh := rec.Result().Cookies()
		for name, cookies := range map[string][]*http.Cookie{"old": h.cookies, "other": other} {
			if got := h.do(
				http.MethodGet,
				"/api/v1/auth/scope",
				"",
				cookies,
				nil,
			).Code; got != http.StatusUnauthorized {
				t.Errorf("%s session after the change: %d, want 401", name, got)
			}
		}
		if got := h.do(http.MethodGet, "/api/v1/auth/scope", "", fresh, nil).Code; got != http.StatusOK {
			t.Errorf("new session: %d, want 200", got)
		}
		if got := h.login(accountTestPassword).Code; got != http.StatusUnauthorized {
			t.Errorf("old password: %d, want 401", got)
		}
		if got := h.login(next).Code; got != http.StatusOK {
			t.Errorf("new password: %d, want 200", got)
		}
		requireLogLine(t, h.logs.String(), "event=auth.password_changed", "username=admin")
	})
}

func TestFactorRoutePolicy(t *testing.T) {
	manifest := fetchRouteManifest(t)
	for _, path := range []string{
		"/api/v1/auth/totp/begin", "/api/v1/auth/totp/confirm", "/api/v1/auth/totp/disable", "/api/v1/auth/password",
	} {
		if p := manifest[path]; !p.CSRF || !p.RateLimited || p.Scope != scopeAdmin ||
			p.MaxBodyBytes != maxAuthBodySize {
			t.Errorf("%s policy = %+v, want csrf + rate limit + admin scope + auth body cap", path, p)
		}
	}
	if p := manifest["/api/v1/auth/totp"]; !p.RateLimited || p.Scope != scopeAdmin {
		t.Errorf("/api/v1/auth/totp policy = %+v, want rate limit + admin scope", p)
	}
	if p := manifest["/api/v1/auth/login/totp"]; !p.RateLimited || p.CSRF || p.Scope != "" {
		t.Errorf("/api/v1/auth/login/totp policy = %+v, want a public, rate-limited route like login", p)
	}
}
