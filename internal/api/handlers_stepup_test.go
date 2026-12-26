// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/csrf"
)

const approveBody = `{"interface":"en10","mode":"direct"}`

// stepUpHarness is an account harness with an administrator signed in and a
// fake daemon behind the approval route, the first step-up-guarded action.
type stepUpHarness struct {
	*accountHarness

	daemon  *preflightDaemon
	cookies []*http.Cookie
	csrf    string
	logs    *bytes.Buffer
}

func newStepUpHarness(t *testing.T) *stepUpHarness {
	t.Helper()
	h := newAccountHarness(t)
	logs := new(bytes.Buffer)
	h.server.logger = slog.New(slog.NewTextHandler(logs, nil))
	daemon := &preflightDaemon{}
	h.server.daemon = daemon
	cookies := h.setUp()
	return &stepUpHarness{accountHarness: h, daemon: daemon, cookies: cookies, csrf: h.csrfFor(cookies), logs: logs}
}

func (h *stepUpHarness) stepUp(password string) (int, StepUpResponse, apiErrorBody) {
	h.t.Helper()
	rec := h.do(http.MethodPost, "/api/v1/auth/step-up", `{"password":"`+password+`"}`, h.cookies,
		map[string]string{"X-Csrf-Token": h.csrf})
	var ok StepUpResponse
	var failed apiErrorBody
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &ok); err != nil {
			h.t.Fatal(err)
		}
	} else if err := json.Unmarshal(rec.Body.Bytes(), &failed); err != nil {
		h.t.Fatal(err)
	}
	return rec.Code, ok, failed
}

func (h *stepUpHarness) approve(body, token string) (int, apiErrorBody) {
	h.t.Helper()
	header := map[string]string{"X-Csrf-Token": h.csrf}
	if token != "" {
		header[StepUpHeader] = token
	}
	rec := h.do(http.MethodPost, "/api/v1/attachment-policies", body, h.cookies, header)
	var failed apiErrorBody
	if rec.Code != http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &failed); err != nil {
			h.t.Fatal(err)
		}
	}
	return rec.Code, failed
}

type apiErrorBody struct {
	Code  apierr.Code `json:"code"`
	Field string      `json:"field"`
	Hint  string      `json:"hint"`
}

func TestApprovalFromABrowserNeedsAFreshStepUp(t *testing.T) {
	h := newStepUpHarness(t)

	status, failed := h.approve(approveBody, "")
	if status != http.StatusForbidden || failed.Field != StepUpHeader || failed.Hint == "" {
		t.Fatalf("without step-up: %d %+v, want 403 naming %s", status, failed, StepUpHeader)
	}

	status, grant, _ := h.stepUp(accountTestPassword)
	if status != http.StatusOK || grant.Token == "" || grant.ExpiresAt.IsZero() {
		t.Fatalf("step-up: %d %+v", status, grant)
	}
	if status, failed = h.approve(approveBody, grant.Token); status != http.StatusOK {
		t.Fatalf("with step-up: %d %+v", status, failed)
	}
	if len(h.daemon.policies) != 1 {
		t.Fatalf("daemon policies = %v, want one approval", h.daemon.policies)
	}
	if status, failed = h.approve(approveBody, grant.Token); status != http.StatusForbidden ||
		failed.Field != StepUpHeader {
		t.Fatalf("reused token: %d %+v, want 403 naming %s", status, failed, StepUpHeader)
	}
}

func TestStepUpWrongPasswordIsNotASignOut(t *testing.T) {
	h := newStepUpHarness(t)
	status, _, failed := h.stepUp("not the password at all 99")
	if status != http.StatusForbidden || failed.Code != apierr.PermissionDenied || failed.Field != "password" {
		t.Fatalf("wrong password: %d %+v, want 403 permission_denied on password", status, failed)
	}
	if status, _, _ = h.stepUp(accountTestPassword); status != http.StatusOK {
		t.Fatalf("the session must survive a wrong password: %d", status)
	}
}

func TestStepUpNeverLogsThePassword(t *testing.T) {
	h := newStepUpHarness(t)
	const wrong = "a-wrong-password-that-must-not-be-logged"
	h.stepUp(wrong)
	h.stepUp(accountTestPassword)
	logs := h.logs.String()
	for _, secret := range []string{wrong, accountTestPassword} {
		if strings.Contains(logs, secret) {
			t.Fatalf("log holds a password:\n%s", logs)
		}
	}
	if !strings.Contains(logs, "event=auth.step_up") || !strings.Contains(logs, "event=auth.forbidden") {
		t.Fatalf("step-up must be audited, success and failure:\n%s", logs)
	}
}

func TestStepUpTokenIsBoundToItsSession(t *testing.T) {
	h := newStepUpHarness(t)
	_, grant, _ := h.stepUp(accountTestPassword)

	rec := h.do(http.MethodPost, "/api/v1/auth/login",
		`{"username":"admin","password":"`+accountTestPassword+`"}`, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("second login: %d %s", rec.Code, rec.Body)
	}
	other := rec.Result().Cookies()
	header := map[string]string{"X-Csrf-Token": h.csrfFor(other), StepUpHeader: grant.Token}
	rec = h.do(http.MethodPost, "/api/v1/attachment-policies", approveBody, other, header)
	if rec.Code != http.StatusForbidden || len(h.daemon.policies) != 0 {
		t.Fatalf("token from another session: %d %s", rec.Code, rec.Body)
	}
}

// The page fetches a new token and sends a write again only when the refusal names
// the header: another tab renewed the session and left it with the old one's token.
func TestStaleCSRFTokenIsNamed(t *testing.T) {
	h := newStepUpHarness(t)
	for _, token := range []string{"", "another-sessions-token"} {
		rec := h.do(http.MethodPost, "/api/v1/auth/step-up", `{}`, h.cookies, map[string]string{"X-Csrf-Token": token})
		var refused apiErrorBody
		if err := json.Unmarshal(rec.Body.Bytes(), &refused); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusForbidden || !strings.EqualFold(refused.Field, csrf.HeaderName) {
			t.Errorf("token %q: %d %+v, want 403 naming %s", token, rec.Code, refused, csrf.HeaderName)
		}
	}
}

func TestStepUpRefusesCallersWithoutABrowserSession(t *testing.T) {
	h := newStepUpHarness(t)
	auth := map[string]string{"Authorization": "Bearer " + h.bearer}
	auth["X-Csrf-Token"] = testCSRFToken(t, h.server, h.bearer)
	rec := h.do(http.MethodPost, "/api/v1/auth/step-up", `{"password":"`+accountTestPassword+`"}`, nil, auth)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("API token step-up: %d %s, want 403", rec.Code, rec.Body)
	}
}

// TestLocalCLICredentialNeedsNoStepUp: reading the CLI credential already
// takes the daemon's account or root on the host, which is the proof
// `sudo niac …` asks for (ADR 0010).
func TestLocalCLICredentialNeedsNoStepUp(t *testing.T) {
	h := newStepUpHarness(t)
	local, err := h.server.account.IssueLocal()
	if err != nil {
		t.Fatal(err)
	}
	header := map[string]string{"Authorization": "Bearer " + local.Token}
	header["X-Csrf-Token"] = testCSRFToken(t, h.server, local.Token)
	rec := h.do(http.MethodPost, "/api/v1/attachment-policies", approveBody, nil, header)
	if rec.Code != http.StatusOK || len(h.daemon.policies) != 1 {
		t.Fatalf("local credential: %d %s", rec.Code, rec.Body)
	}
}

func TestStepUpConfirmedApprovalStillValidates(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		approveErr error
		wantStatus int
		wantCode   apierr.Code
	}{
		{
			"unknown field", `{"interface":"en10","mode":"direct","path":"/etc"}`, nil,
			http.StatusBadRequest, apierr.InvalidInput,
		},
		{
			"daemon refusal passes through", `{"interface":"en99","mode":"direct"}`,
			apierr.New(apierr.InterfaceNotFound, "Interface en99 does not exist on this host.", "Pick one of en10."),
			http.StatusNotFound, apierr.InterfaceNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newStepUpHarness(t)
			h.daemon.approveErr = tt.approveErr
			_, grant, _ := h.stepUp(accountTestPassword)
			status, failed := h.approve(tt.body, grant.Token)
			if status != tt.wantStatus || failed.Code != tt.wantCode || failed.Hint == "" {
				t.Fatalf("%d %+v, want %d %s with a hint", status, failed, tt.wantStatus, tt.wantCode)
			}
		})
	}
}

func TestStepUpRoutePolicy(t *testing.T) {
	policy := fetchRouteManifest(t)["/api/v1/auth/step-up"]
	if !policy.CSRF || !policy.RateLimited || policy.Scope != scopeAdmin {
		t.Fatalf("route policy = %+v, want csrf + rate limit + admin scope", policy)
	}
}

// D-NIAC-79: changing and withdrawing an approval are host actions like
// approving one, so each needs its own fresh step-up.
func TestChangeAndRemoveNeedAStepUp(t *testing.T) {
	for _, tt := range []struct {
		method, body string
		done         func(*preflightDaemon) bool
	}{
		{
			method: http.MethodPut,
			body:   `{"from":{"interface":"en10","mode":"direct"},"to":{"interface":"en10","mode":"access","accessVlan":200}}`,
			done:   func(d *preflightDaemon) bool { return d.change.To.AccessVLAN == 200 },
		},
		{
			method: http.MethodDelete,
			body:   approveBody,
			done:   func(d *preflightDaemon) bool { return d.removed.Interface == "en10" },
		},
	} {
		t.Run(tt.method, func(t *testing.T) {
			h := newStepUpHarness(t)
			header := map[string]string{"X-Csrf-Token": h.csrf}
			rec := h.do(tt.method, "/api/v1/attachment-policies", tt.body, h.cookies, header)
			if rec.Code != http.StatusForbidden || tt.done(h.daemon) {
				t.Fatalf(
					"without step-up: %d, daemon changed = %v; want 403 and no change",
					rec.Code,
					tt.done(h.daemon),
				)
			}
			_, grant, _ := h.stepUp(accountTestPassword)
			header[StepUpHeader] = grant.Token
			rec = h.do(tt.method, "/api/v1/attachment-policies", tt.body, h.cookies, header)
			if rec.Code != http.StatusOK || !tt.done(h.daemon) {
				t.Fatalf("with step-up: %d %s, daemon changed = %v", rec.Code, rec.Body, tt.done(h.daemon))
			}
		})
	}
}
