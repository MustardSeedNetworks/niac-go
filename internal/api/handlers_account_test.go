// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver"

	"github.com/MustardSeedNetworks/roots/pkg/password"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/api/ratelimit"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/securedirtest"
)

const accountTestPassword = "correct horse battery staple 42"

func TestMain(m *testing.M) {
	flag.Bool(updatePackTopologiesFlag, false,
		"rewrite the pack topologies the browser E2E suite lays out")
	password.UseTestCost()
	os.Exit(runIsolated(m))
}

// runIsolated runs the package's tests against a content library of their
// own: a test server built with no LibraryRoot opens the default one, which on
// a developer's machine is their real library, and one built with no CertDir
// takes the installed service's, which Windows even makes for it.
func runIsolated(m *testing.M) int {
	root, err := os.MkdirTemp("", "niac-api-library-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "create test library root:", err)
		return 1
	}
	defer os.RemoveAll(root)
	if err = errors.Join(
		os.Setenv("NIAC_LIBRARY_ROOT", root),
		os.Setenv(CertDirEnv, filepath.Join(root, "certs")),
	); err != nil {
		fmt.Fprintln(os.Stderr, "isolate the test directories:", err)
		return 1
	}
	return securedirtest.RunAdminOnly(m)
}

// accountHarness is a server with the human login open under a temporary
// data directory and an API token configured, so the loopback no-token path
// is off and every request has to authenticate.
type accountHarness struct {
	t      *testing.T
	server *Server
	mux    http.Handler
	bearer string
}

func newAccountHarness(t *testing.T) *accountHarness {
	t.Helper()
	server, _, bearer := newTestServerWithAuth(t)
	server.authLimiter = ratelimit.New(DefaultRateLimit, DefaultBurst)
	server.writeLimiter = ratelimit.New(WriteRateLimit, WriteBurst)
	server.cfg.DataDir = t.TempDir()
	// Start publishes the CLI credential once the listener has its
	// certificate; the harness has no listener, so it makes the certificate
	// and publishes the way Start does.
	server.cfg.CertDir = t.TempDir()
	certPath, keyPath := DefaultCertPaths(server.cfg.CertDir)
	if _, err := httpserver.EnsureCertificate(server.logger, certPath, keyPath, ServerCertOptions()); err != nil {
		t.Fatalf("certificate: %v", err)
	}
	if err := server.openAccount(); err != nil {
		t.Fatalf("openAccount: %v", err)
	}
	if err := server.republishCLIToken(); err != nil {
		t.Fatalf("publish the CLI credential: %v", err)
	}
	return &accountHarness{t: t, server: server, mux: server.apiHandler(), bearer: bearer}
}

func (h *accountHarness) do(
	method, path, body string,
	cookies []*http.Cookie,
	header map[string]string,
) *httptest.ResponseRecorder {
	h.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = "192.0.2.10:40000"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, req)
	return rec
}

func (h *accountHarness) setupCode() string {
	h.t.Helper()
	status, err := h.server.account.SetupStatus()
	if err != nil {
		h.t.Fatal(err)
	}
	b, err := os.ReadFile(status.SetupCodeStep.File)
	if err != nil {
		h.t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

// setUp completes first-run setup and returns the session cookies.
func (h *accountHarness) setUp() []*http.Cookie {
	h.t.Helper()
	rec := h.do(
		http.MethodPost,
		"/api/v1/setup/complete",
		`{"code":"`+h.setupCode()+`","username":"admin","password":"`+accountTestPassword+`","updates":"off"}`,
		nil,
		nil,
	)
	if rec.Code != http.StatusOK {
		h.t.Fatalf("setup: %d %s", rec.Code, rec.Body)
	}
	return rec.Result().Cookies()
}

func (h *accountHarness) csrfFor(cookies []*http.Cookie) string {
	h.t.Helper()
	rec := h.do(http.MethodGet, "/api/v1/csrf-token", "", cookies, nil)
	if rec.Code != http.StatusOK {
		h.t.Fatalf("csrf-token: %d %s", rec.Code, rec.Body)
	}
	var body struct{ Token string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		h.t.Fatal(err)
	}
	return body.Token
}

func cookieNamed(cookies []*http.Cookie, name string) *http.Cookie {
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// jsonKeys is the set of top-level keys in a JSON object.
func jsonKeys(t *testing.T, data []byte) []string {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("%s: %v", data, err)
	}
	return slices.Sorted(maps.Keys(fields))
}

// The setup status is roots' setupcode.Status: while pending it says how
// to read the code on the host; once claimed it is exactly {"needsSetup":false},
// so an unauthenticated caller never learns the administrator's name.
func TestSetupStatusShapes(t *testing.T) {
	h := newAccountHarness(t)
	rec := h.do(http.MethodGet, "/api/v1/setup/status", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status: %d %s", rec.Code, rec.Body)
	}
	if got, want := jsonKeys(t, rec.Body.Bytes()),
		[]string{"defaultUpdates", "defaultUsername", "expiresAt", "needsSetup", "setupCodeStep"}; !slices.Equal(
		got,
		want,
	) {
		t.Fatalf("pending keys = %v, want %v", got, want)
	}
	var body setupcode.Status
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.NeedsSetup || body.DefaultUsername != setupcode.DefaultUsername || body.ExpiresAt == nil ||
		body.SetupCodeStep == nil || body.DefaultUpdates != setupcode.UpdatesOn {
		t.Fatalf("pending status = %s", rec.Body)
	}
	// The page shows the exact step, which names the file it reads.
	if want := securedir.ReadStep(body.SetupCodeStep.File); *body.SetupCodeStep != want {
		t.Fatalf("setupCodeStep = %+v, want %+v", *body.SetupCodeStep, want)
	}

	h.setUp()
	rec = h.do(http.MethodGet, "/api/v1/setup/status", "", nil, nil)
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != `{"needsSetup":false}` {
		t.Fatalf("claimed status = %d %s, want exactly {\"needsSetup\":false}", rec.Code, got)
	}
}

// A daemon that cannot write its setup code answers setup/status with the
// fleet's 503, naming the log and the headless claim; the cause stays in the log.
func TestSetupStatusCodeUnwritable(t *testing.T) {
	h := newAccountHarness(t)
	rec := httptest.NewRecorder()
	cause := fmt.Errorf("%w: setupcode: write code: read-only file system", account.ErrSetupCode)
	h.server.accountFailure(rec, httptest.NewRequest(http.MethodGet, "/api/v1/setup/status", nil), cause)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d %s, want 503", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	for _, want := range []string{`"code":"unavailable"`, "`niac setup --generate-password`"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body = %s, want %s", body, want)
		}
	}
	if strings.Contains(body, "read-only") {
		t.Fatalf("body = %s leaks the cause", body)
	}
}

func TestSetupComplete(t *testing.T) {
	tests := []struct {
		name     string
		body     func(code string) string
		wantCode int
		wantErr  string
	}{
		{"wrong code", func(string) string {
			return `{"code":"nope","username":"admin","password":"` + accountTestPassword + `","updates":"off"}`
		}, http.StatusForbidden, `"code":"permission_denied","message":"The setup code does not match`},
		{"weak password", func(c string) string {
			return `{"code":"` + c + `","username":"admin","password":"short","updates":"off"}`
		}, http.StatusBadRequest, `"code":"invalid_input","message":"Use at least`},
		{"bad username", func(c string) string {
			return `{"code":"` + c + `","username":"a b","password":"` + accountTestPassword + `","updates":"off"}`
		}, http.StatusBadRequest, `"code":"invalid_input","message":"That username is not valid.`},
		// The code is checked before the username rule.
		{"wrong code and bad username", func(string) string {
			return `{"code":"nope","username":"a b","password":"` + accountTestPassword + `","updates":"off"}`
		}, http.StatusForbidden, `"code":"permission_denied","message":"The setup code does not match`},
		// The update choice is required; refusing it leaves the code valid.
		{"no update choice", func(c string) string {
			return `{"code":"` + c + `","username":"admin","password":"` + accountTestPassword + `"}`
		}, http.StatusBadRequest, `"code":"invalid_input","message":"Choose whether updates are on or off.`},
		{"update choice not on or off", func(c string) string {
			return `{"code":"` + c + `","username":"admin","password":"` + accountTestPassword + `","updates":"check"}`
		}, http.StatusBadRequest, `"field":"updates"`},
		{"unknown field", func(c string) string {
			return `{"code":"` + c + `","username":"admin","password":"x","updates":"off","role":"root"}`
		}, http.StatusBadRequest, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newAccountHarness(t)
			code := h.setupCode()
			rec := h.do(http.MethodPost, "/api/v1/setup/complete", tt.body(code), nil, nil)
			if rec.Code != tt.wantCode || !strings.Contains(rec.Body.String(), tt.wantErr) {
				t.Fatalf("setup = %d %s; want %d %q", rec.Code, rec.Body, tt.wantCode, tt.wantErr)
			}
			// A refused setup leaves the code valid for another try.
			rec = h.do(http.MethodPost, "/api/v1/setup/complete",
				`{"code":"`+code+`","username":"admin","password":"`+accountTestPassword+`","updates":"off"}`, nil, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("retry with the same code = %d %s", rec.Code, rec.Body)
			}
		})
	}
}

// A token that was there before the account keeps working, and setup says so.
func TestSetupCompleteCountsTheTokensThatWork(t *testing.T) {
	for _, tt := range []struct {
		name   string
		tokens []tokenstore.ScopedToken
		want   string
	}{
		{"in the token file", []tokenstore.ScopedToken{
			{Value: "reader", Scope: tokenstore.ScopeReadOnly}, {Value: "writer", Scope: tokenstore.ScopeReadWrite},
		}, `"apiTokens":2,"apiTokensInFile":true}`},
		{"none", nil, `"apiTokens":0,"apiTokensInFile":true}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newAccountHarness(t)
			h.server.cfg.TokenFile = "tokens.json"
			h.server.SetTokens(tt.tokens)
			if rec := h.do(http.MethodGet, "/api/v1/setup/status", "", nil, nil); strings.Contains(
				rec.Body.String(), "apiTokens") {
				t.Errorf("setup status tells anyone about the tokens: %s", rec.Body)
			}
			rec := h.do(http.MethodPost, "/api/v1/setup/complete", `{"code":"`+h.setupCode()+
				`","username":"admin","password":"`+accountTestPassword+`","updates":"off"}`, nil, nil)
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"username":"admin"`) ||
				!strings.HasSuffix(strings.TrimSpace(rec.Body.String()), tt.want) {
				t.Fatalf("setup = %d %s, want %s", rec.Code, rec.Body, tt.want)
			}
			for _, token := range tt.tokens {
				if code := getWith(h.mux, "/api/v1/stats", token.Value).Code; code != http.StatusOK {
					t.Errorf("%s after setup = %d, want 200", token.Value, code)
				}
			}
		})
	}
}

// TestSetupCompleteSavesTheUpdateChoice: the choice lands in the update.json
// the update handlers read, as the mode it maps to.
func TestSetupCompleteSavesTheUpdateChoice(t *testing.T) {
	for _, tt := range []struct {
		updates string
		want    update.Mode
	}{{"on", update.ModeCheck}, {"off", update.ModeOff}} {
		t.Run(tt.updates, func(t *testing.T) {
			h := newAccountHarness(t)
			rec := h.do(http.MethodPost, "/api/v1/setup/complete", `{"code":"`+h.setupCode()+
				`","username":"admin","password":"`+accountTestPassword+`","updates":"`+tt.updates+`"}`, nil, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("setup = %d %s", rec.Code, rec.Body)
			}
			if got, err := update.LoadSettings(h.server.cfg.DataDir); err != nil || got.Mode != tt.want {
				t.Fatalf("saved = %+v (%v), want mode %s", got, err, tt.want)
			}
		})
	}
}

func TestSetupSetsSecureSessionCookies(t *testing.T) {
	h := newAccountHarness(t)
	cookies := h.setUp()
	for _, name := range []string{"niac_access", "niac_refresh"} {
		c := cookieNamed(cookies, name)
		if c == nil || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
			t.Fatalf("%s cookie = %+v; want Secure, HttpOnly, SameSite=Strict", name, c)
		}
	}
	rec := h.do(http.MethodGet, "/api/v1/auth/scope", "", cookies, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"admin"`) ||
		!strings.Contains(rec.Body.String(), `"username":"admin"`) {
		t.Fatalf("scope with session = %d %s", rec.Code, rec.Body)
	}
	if rec = h.do(
		http.MethodPost,
		"/api/v1/setup/complete",
		`{"code":"x","username":"admin","password":"`+accountTestPassword+`","updates":"off"}`,
		nil,
		nil,
	); rec.Code != http.StatusConflict {
		t.Fatalf("second setup = %d %s, want 409", rec.Code, rec.Body)
	}
}

func TestLoginAndLogout(t *testing.T) {
	h := newAccountHarness(t)
	h.setUp()

	rec := h.do(
		http.MethodPost,
		"/api/v1/auth/login",
		`{"username":"admin","password":"wrong password here"}`,
		nil,
		nil,
	)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"code":"unauthenticated"`) {
		t.Fatalf("bad login = %d %s", rec.Code, rec.Body)
	}
	rec = h.do(
		http.MethodPost,
		"/api/v1/auth/login",
		`{"username":"root","password":"`+accountTestPassword+`"}`,
		nil,
		nil,
	)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"code":"unauthenticated"`) {
		t.Fatalf("unknown user = %d %s; must read exactly like a wrong password", rec.Code, rec.Body)
	}
	rec = h.do(
		http.MethodPost,
		"/api/v1/auth/login",
		`{"username":"admin","password":"`+accountTestPassword+`"}`,
		nil,
		nil,
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d %s", rec.Code, rec.Body)
	}
	cookies := rec.Result().Cookies()

	// A session write needs the session's CSRF token.
	if rec = h.do(http.MethodPost, "/api/v1/auth/logout", "", cookies, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("logout without CSRF = %d, want 403", rec.Code)
	}
	rec = h.do(
		http.MethodPost,
		"/api/v1/auth/logout",
		"",
		cookies,
		map[string]string{"X-Csrf-Token": h.csrfFor(cookies)},
	)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout = %d %s", rec.Code, rec.Body)
	}
	if c := cookieNamed(rec.Result().Cookies(), "niac_access"); c == nil || c.MaxAge >= 0 {
		t.Fatalf("logout did not clear the access cookie: %+v", c)
	}
	if rec = h.do(http.MethodGet, "/api/v1/auth/scope", "", cookies, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("scope after logout = %d, want 401", rec.Code)
	}
}

func TestBearerTokensStillWorkBesideSessions(t *testing.T) {
	h := newAccountHarness(t)
	h.setUp()
	rec := h.do(http.MethodGet, "/api/v1/auth/scope", "", nil, map[string]string{"Authorization": "Bearer " + h.bearer})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"read-write"`) ||
		strings.Contains(rec.Body.String(), "username") {
		t.Fatalf("bearer scope = %d %s", rec.Code, rec.Body)
	}
}

func TestRefreshRotatesAndRefusesReplay(t *testing.T) {
	h := newAccountHarness(t)
	cookies := h.setUp()
	refresh := []*http.Cookie{cookieNamed(cookies, "niac_refresh")}
	rec := h.do(http.MethodPost, "/api/v1/auth/refresh", "", refresh, nil)
	if rec.Code != http.StatusOK || cookieNamed(rec.Result().Cookies(), "niac_access") == nil {
		t.Fatalf("refresh = %d %s", rec.Code, rec.Body)
	}
	// Two tabs share the cookie: the one that comes second gets no session, and
	// must not delete the first one's.
	rec = h.do(http.MethodPost, "/api/v1/auth/refresh", "", refresh, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("refresh with a token just spent = %d, want 409", rec.Code)
	}
	if set := rec.Result().Cookies(); len(set) != 0 {
		t.Errorf("refresh with a token just spent set cookies: %v", set)
	}
	if rec = h.do(http.MethodPost, "/api/v1/auth/refresh", "", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh without a cookie = %d, want 401", rec.Code)
	}
}

// Before setup there is nothing to recover: the status is exactly
// {"active":false}, naming no trigger file.
func TestRecoveryStatusBeforeSetup(t *testing.T) {
	h := newAccountHarness(t)
	rec := h.do(http.MethodGet, "/api/v1/recovery/status", "", nil, nil)
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != `{"active":false}` {
		t.Fatalf("recovery status before setup = %d %s, want exactly {\"active\":false}", rec.Code, got)
	}
}

func TestRecoveryResetsPasswordEndsSessionsKeepsAPITokens(t *testing.T) {
	h := newAccountHarness(t)
	var logs bytes.Buffer
	h.server.logger = slog.New(slog.NewTextHandler(&logs, nil))
	h.mux = h.server.apiHandler()
	cookies := h.setUp()

	rec := h.do(http.MethodGet, "/api/v1/recovery/status", "", nil, nil)
	if got, want := jsonKeys(t, rec.Body.Bytes()), []string{"active", "triggerStep"}; !slices.Equal(got, want) {
		t.Fatalf("recovery status keys = %v, want %v (%s)", got, want, rec.Body)
	}
	var status recovery.Status
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil || status.Active || status.TriggerStep == nil ||
		*status.TriggerStep != securedir.CreateStep(status.TriggerStep.File) {
		t.Fatalf("recovery status = %d %s %v", rec.Code, rec.Body, err)
	}
	if err := os.WriteFile(status.TriggerStep.File, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	rec = h.do(http.MethodGet, "/api/v1/recovery/status", "", nil, nil)
	status = recovery.Status{}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil || !status.Active || status.TokenStep == nil ||
		*status.TokenStep != securedir.ReadStep(status.TokenStep.File) || status.ExpiresAt == nil ||
		status.TriggerStep == nil {
		t.Fatalf("recovery status after trigger = %s %v", rec.Body, err)
	}
	token, err := os.ReadFile(status.TokenStep.File)
	if err != nil {
		t.Fatal(err)
	}

	newPassword := "violet umbrella marching sideways 7"
	if rec = h.do(http.MethodPost, "/api/v1/recovery/complete",
		`{"token":"wrong","password":"short"}`, nil, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong token = %d %s; the token is checked before the password", rec.Code, rec.Body)
	}
	if rec = h.do(
		http.MethodPost,
		"/api/v1/recovery/complete",
		`{"token":"`+strings.TrimSpace(
			string(token),
		)+`","password":"`+newPassword+`"}`,
		nil,
		nil,
	); rec.Code != http.StatusOK {
		t.Fatalf("recovery = %d %s", rec.Code, rec.Body)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"apiTokens":1,"apiTokensInFile":false}` {
		t.Errorf("recovery answered %s, want the one token the daemon was started with", got)
	}
	requireLogLine(t, logs.String(), "event=auth.recovery", "username=admin")
	if rec = h.do(http.MethodGet, "/api/v1/auth/scope", "", cookies, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("pre-recovery session = %d, want 401", rec.Code)
	}
	if rec = h.do(http.MethodGet, "/api/v1/auth/scope", "", nil,
		map[string]string{"Authorization": "Bearer " + h.bearer}); rec.Code != http.StatusOK {
		t.Fatalf("API token after recovery = %d, want 200: automation tokens are not the human account's", rec.Code)
	}
	if rec = h.do(http.MethodPost, "/api/v1/auth/login",
		`{"username":"admin","password":"`+newPassword+`"}`, nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("login with the new password = %d %s", rec.Code, rec.Body)
	}
}

func TestAuthRoutesAreRateLimited(t *testing.T) {
	h := newAccountHarness(t)
	h.server.authLimiter = ratelimit.New(AuthRateLimit, AuthBurst)
	h.mux = h.server.apiHandler()
	limited := false
	for range AuthBurst + 5 {
		if h.do(http.MethodGet, "/api/v1/setup/status", "", nil, nil).Code == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatalf("no 429 within %d requests from one client", AuthBurst+5)
	}
}

// A failed login must not log an unverified username: it is often the
// password typed into the wrong field.
func TestFailedLoginDoesNotLogAnUnknownUsername(t *testing.T) {
	h := newAccountHarness(t)
	h.setUp()
	var logs bytes.Buffer
	h.server.logger = slog.New(slog.NewTextHandler(&logs, nil))
	h.mux = h.server.apiHandler()

	const typedPassword = "MyS3cretPassw0rdInTheWrongBox"
	rec := h.do(http.MethodPost, "/api/v1/auth/login",
		`{"username":"`+typedPassword+`","password":"whatever it was"}`, nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login = %d", rec.Code)
	}
	if strings.Contains(logs.String(), typedPassword) {
		t.Fatalf("an unknown username reached the log: %s", logs.String())
	}
	if !strings.Contains(logs.String(), "auth.forbidden") {
		t.Fatalf("the denial was not logged: %s", logs.String())
	}

	logs.Reset()
	h.do(http.MethodPost, "/api/v1/auth/login", `{"username":"admin","password":"wrong password here"}`, nil, nil)
	if !strings.Contains(logs.String(), "admin") {
		t.Errorf("the real account's failed login should name it: %s", logs.String())
	}
}

// A logout whose access cookie has expired still ends the session: the
// refresh cookie alone names it, and the refresh token is revoked.
func TestLogoutWithOnlyTheRefreshCookieRevokesIt(t *testing.T) {
	h := newAccountHarness(t)
	refresh := []*http.Cookie{cookieNamed(h.setUp(), "niac_refresh")}
	rec := h.do(http.MethodPost, "/api/v1/auth/logout", "", refresh, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout with only the refresh cookie = %d %s", rec.Code, rec.Body)
	}
	for _, name := range []string{"niac_access", "niac_refresh"} {
		if c := cookieNamed(rec.Result().Cookies(), name); c == nil || c.MaxAge >= 0 {
			t.Errorf("logout did not expire %s: %+v", name, c)
		}
	}
	if rec = h.do(http.MethodPost, "/api/v1/auth/refresh", "", refresh, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout = %d, want 401", rec.Code)
	}
	// Another tab can have signed in meanwhile, and the tabs share the cookies.
	if touched := rec.Result().Cookies(); len(touched) != 0 {
		t.Errorf("the refusal touched the shared cookies: %v", touched)
	}
}

// A locked account answers exactly like a wrong password: same status, same
// code, message and hint, no Retry-After. Anything else would tell a caller
// which username exists (ADR 0006 amendment).
func TestLockedLoginReadsLikeAWrongPassword(t *testing.T) {
	h := newAccountHarness(t)
	h.setUp()
	login := func(password string) *httptest.ResponseRecorder {
		return h.do(http.MethodPost, "/api/v1/auth/login",
			`{"username":"admin","password":"`+password+`"}`, nil, nil)
	}
	type refusal struct{ Error, Message, Hint string }
	answer := func(rec *httptest.ResponseRecorder) refusal {
		t.Helper()
		var body apierr.Body
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s: %v", rec.Body, err)
		}
		return refusal{string(body.Code), body.Message, body.Hint}
	}

	wrong := login("wrong password here")
	for range account.MaxFailedLogins - 1 {
		login("wrong password here")
	}
	locked := login(accountTestPassword)

	if wrong.Code != http.StatusUnauthorized || locked.Code != wrong.Code {
		t.Fatalf("status wrong=%d locked=%d, want both 401", wrong.Code, locked.Code)
	}
	if answer(locked) != answer(wrong) {
		t.Fatalf("locked answer %+v differs from a wrong password's %+v", answer(locked), answer(wrong))
	}
	if locked.Header().Get("Retry-After") != "" {
		t.Fatal("a locked answer carries Retry-After")
	}
	if !strings.Contains(answer(wrong).Hint, "15 minutes") {
		t.Errorf("hint %q does not state the lockout rule", answer(wrong).Hint)
	}
}
