package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/csrf"

	captureengine "github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

// decodeAPIError reads a failed response's apierr body, failing the test
// when it is not one.
func decodeAPIError(t *testing.T, rec *httptest.ResponseRecorder) apierr.Body {
	t.Helper()
	var body apierr.Body
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not an apierr body: %v: %s", err, rec.Body.String())
	}
	if body.Code == "" || body.Message == "" || body.RequestID == "" {
		t.Fatalf("apierr body lacks code, message or request ID: %s", rec.Body.String())
	}
	return body
}

// assertRefusal checks a failed response's status, code, and that its message
// and hint contain the given text (either may be empty to skip).
func assertRefusal(
	t *testing.T, rec *httptest.ResponseRecorder, status int, code apierr.Code, message, hint string,
) apierr.Body {
	t.Helper()
	body := decodeAPIError(t, rec)
	if rec.Code != status || body.Code != code ||
		!strings.Contains(body.Message, message) || !strings.Contains(body.Hint, hint) {
		t.Fatalf("got %d %+v, want %d %s (message ~ %q, hint ~ %q)", rec.Code, body, status, code, message, hint)
	}
	return body
}

// assertContainsAll fails for each want missing from text.
func assertContainsAll(t *testing.T, what, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s lacks %q: %s", what, want, text)
		}
	}
}

// captureLogs routes the process logger into a buffer for the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logs
}

func TestWriteAPIErrorAnswersTheCodeAndLogsTheCause(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   apierr.Code
		wantInBody []string
		wantInLog  []string
		notInBody  []string
	}{
		{
			name:       "input refusal names the field and the next step",
			err:        apierr.Invalid("sessionId", "The scenario ID is not valid.", sessionIDHint),
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput,
			wantInBody: []string{`"field":"sessionId"`, "lowercase letters"},
			wantInLog:  []string{"level=WARN", "code=invalid_input"},
		},
		{
			name: "internal fault keeps the cause in the log only",
			err: internalFault(
				errors.New("open /var/lib/niac/x: disk on fire"),
				"The library could not be read.",
			),
			wantStatus: http.StatusInternalServerError,
			wantCode:   apierr.Internal,
			wantInBody: []string{"The library could not be read.", "request ID"},
			wantInLog:  []string{"level=ERROR", "disk on fire"},
			notInBody:  []string{"disk on fire", "/var/lib/niac"},
		},
		{
			name: "a host without Npcap is a precondition naming where to get it",
			err: HostInterfaceListFailure(fmt.Errorf("%w: couldn't load wpcap.dll",
				captureengine.ErrCaptureLibraryMissing)),
			wantStatus: http.StatusUnprocessableEntity, wantCode: apierr.Precondition,
			wantInBody: []string{"Npcap is not installed", "https://npcap.com/"},
			wantInLog:  []string{"wpcap.dll"},
		},
		{
			name:       "any other interface listing failure stays an internal fault",
			err:        HostInterfaceListFailure(errors.New("pcap_findalldevs: socket failed")),
			wantStatus: http.StatusInternalServerError, wantCode: apierr.Internal,
			wantInBody: []string{"The network interfaces could not be listed."},
			wantInLog:  []string{"socket failed"},
		},
		{
			name:       "a plain error is an internal fault with a generic message",
			err:        errors.New("raw text naming 10.0.0.1"),
			wantStatus: http.StatusInternalServerError, wantCode: apierr.Internal,
			wantInLog: []string{"raw text naming 10.0.0.1"},
			notInBody: []string{"10.0.0.1"},
		},
		{
			name: "a credential in the cause is scrubbed from the log",
			err: apierr.Wrap(errors.New("agent refused password hunter2"), apierr.Precondition,
				"The agent refused the request.", "Check the agent."),
			wantStatus: http.StatusUnprocessableEntity, wantCode: apierr.Precondition,
			wantInLog: []string{"password"},
			notInBody: []string{"hunter2"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t)
			rec := httptest.NewRecorder()
			writeAPIError(rec, httptest.NewRequest(http.MethodPost, "/api/v1/x", nil), tt.err)

			body := assertRefusal(t, rec, tt.wantStatus, tt.wantCode, "", "")
			assertContainsAll(t, "body", rec.Body.String(), tt.wantInBody...)
			assertContainsAll(t, "log", logs.String(), append(tt.wantInLog, "request_id="+body.RequestID)...)
			for _, gone := range append(tt.notInBody, "hunter2") {
				if strings.Contains(rec.Body.String(), gone) ||
					(gone == "hunter2" && strings.Contains(logs.String(), gone)) {
					t.Errorf("%q leaked; body=%s log=%s", gone, rec.Body.String(), logs.String())
				}
			}
		})
	}
}

func TestErrorFuncKeepsTheMiddlewareStatus(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		code      string
		wantCode  apierr.Code
		wantField string
		wantText  string
	}{
		{
			"method gate stays 405",
			http.StatusMethodNotAllowed,
			"method_not_allowed",
			apierr.InvalidInput,
			"",
			"method_not_allowed",
		},
		{
			"another origin",
			http.StatusForbidden,
			"cors_origin_refused",
			apierr.PermissionDenied,
			"",
			"cors_origin_refused",
		},
		{"body cap stays 413", http.StatusRequestEntityTooLarge, "request_too_large", apierr.InvalidInput, "", ""},
		{"scope refusal", http.StatusForbidden, "forbidden", apierr.PermissionDenied, "", ""},
		{
			"stale CSRF token names the header",
			http.StatusForbidden,
			"csrf_token_invalid",
			apierr.PermissionDenied,
			csrf.HeaderName,
			"csrf_token_invalid",
		},
		{
			"missing CSRF token names the header",
			http.StatusForbidden,
			"csrf_token_missing",
			apierr.PermissionDenied,
			csrf.HeaderName,
			"csrf_token_missing",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t)
			rec := httptest.NewRecorder()
			errorFunc(rec, httptest.NewRequest(http.MethodPost, "/api/v1/x", nil), tt.status, tt.code, "refused")

			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d", rec.Code, tt.status)
			}
			body := decodeAPIError(t, rec)
			if body.Code != tt.wantCode || body.Field != tt.wantField {
				t.Errorf("body = %+v, want code %q field %q", body, tt.wantCode, tt.wantField)
			}
			text := ""
			if body.Text != nil {
				text = body.Text.Code
			}
			if text != tt.wantText {
				t.Errorf("text code = %q, want %q", text, tt.wantText)
			}
			if !strings.Contains(logs.String(), tt.code) {
				t.Errorf("log lacks the middleware code %q: %s", tt.code, logs.String())
			}
		})
	}
}

func TestDetailAtFoldsTheSourcePosition(t *testing.T) {
	tests := []struct {
		field        string
		line, column int
		want         string
	}{
		{"devices[0].ip", 7, 3, "devices[0].ip (line 7, column 3)"},
		{"", 7, 0, "line 7"},
		{"", 7, 2, "line 7, column 2"},
		{"name", 0, 0, "name"},
	}
	for _, tt := range tests {
		if got := detailAt(tt.field, "bad", tt.line, tt.column); got.Field != tt.want || got.Reason != "bad" {
			t.Errorf("detailAt(%q, %d, %d) = %+v, want field %q", tt.field, tt.line, tt.column, got, tt.want)
		}
	}
}

// A daemon failure is logged only as the daemon scrubbed it: a refusal whose
// cause never passed the scrub has the cause's text withheld, and a refusal
// the daemon wrapped in its scrub keeps its code.
func TestDaemonFailureLogsOnlyScrubbedText(t *testing.T) {
	const secret = "s3cret-community"
	raw := errors.New("device core rejected " + secret)
	tests := []struct {
		name     string
		err      error
		wantCode apierr.Code
		wantLog  string
	}{
		{
			name:     "refusal with an unscrubbed cause",
			err:      apierr.Wrap(raw, apierr.ConfigInvalid, "The configuration is invalid.", "Fix it."),
			wantCode: apierr.ConfigInvalid, wantLog: "text withheld",
		},
		{
			name: "refusal with a scrubbed cause",
			err: apierr.Wrap(NewScrubbedError(raw, "device core rejected [REDACTED]"), apierr.ConfigInvalid,
				"The configuration is invalid.", "Fix it."),
			wantCode: apierr.ConfigInvalid, wantLog: "device core rejected [REDACTED]",
		},
		{
			name: "scrubbed wrapper around a refusal",
			err: NewScrubbedError(
				apierr.Wrap(raw, apierr.InterfaceNotFound, "Interface x does not exist.", "Pick one."),
				"scrubbed",
			),
			wantCode: apierr.InterfaceNotFound,
			wantLog:  "text withheld",
		},
		{
			name: "unclassified scrubbed fault", err: NewScrubbedError(raw, "core failed [REDACTED]"),
			wantCode: apierr.Internal, wantLog: "core failed [REDACTED]",
		},
		{name: "unclassified unscrubbed fault", err: raw, wantCode: apierr.Internal, wantLog: "text withheld"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t)
			rec := httptest.NewRecorder()
			writeAPIError(rec, httptest.NewRequest(http.MethodPost, "/api/v1/simulation", nil), daemonFailure(tt.err))

			if body := decodeAPIError(t, rec); body.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", body.Code, tt.wantCode)
			}
			if !strings.Contains(logs.String(), tt.wantLog) {
				t.Errorf("log lacks %q: %s", tt.wantLog, logs.String())
			}
			if strings.Contains(logs.String(), secret) || strings.Contains(rec.Body.String(), secret) {
				t.Fatalf("secret leaked; log=%s body=%s", logs.String(), rec.Body.String())
			}
		})
	}
}

// A scope refusal says how to get a credential with the scope, for the CLI
// as much as the browser.
func TestScopeRefusalNamesTheCredentials(t *testing.T) {
	captureLogs(t)
	rec := httptest.NewRecorder()
	errorFunc(rec, httptest.NewRequest(http.MethodPost, "/api/v1/config", nil), http.StatusForbidden, "forbidden",
		"This action needs an admin-scoped token or a signed-in session.")

	assertRefusal(t, rec, http.StatusForbidden, apierr.PermissionDenied, "admin-scoped", "NIAC_API_TOKEN")
}

// A failure on the daemon's own storage names what the operator can fix, with the
// path in the text and beside it, so that the page can say it in its language.
func TestStorageRefusalNamesWhatToFix(t *testing.T) {
	const path = "/var/lib/niac/alerts.json"
	onPath := func(err error) error { return &fs.PathError{Op: "open", Path: path, Err: err} }
	tests := []struct {
		name     string
		err      error
		wantCode apierr.Code
		wantText i18n.Refusal
	}{
		{"full disk", onPath(errDiskFull), apierr.Precondition, i18n.RefusedDiskFull},
		{"full disk without a path", errDiskFull, apierr.Precondition, i18n.RefusedDiskFull},
		{"missing", onPath(fs.ErrNotExist), apierr.NotFound, i18n.RefusedPathMissing},
		{"no permission", onPath(fs.ErrPermission), apierr.PermissionDenied, i18n.RefusedPathDenied},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := storageRefusal(fmt.Errorf("save: %w", tt.err))
			if got == nil || got.Code != tt.wantCode || got.Text == nil || got.Text.Code != string(tt.wantText) {
				t.Fatalf("storageRefusal() = %+v, want %s and %s", got, tt.wantCode, tt.wantText)
			}
			if strings.Contains(got.Message+got.Hint, "{{") {
				t.Errorf("a value is missing: %q %q", got.Message, got.Hint)
			}
			if named, ok := got.Text.Values["path"]; ok && named != path {
				t.Errorf("path = %v, want %s", named, path)
			}
		})
	}
	for _, err := range []error{errors.New("bad descriptor"), fs.ErrPermission} {
		if got := storageRefusal(err); got != nil {
			t.Errorf("storageRefusal(%v) = %+v, want nothing", err, got)
		}
	}
}

func TestAccessCommandCanBePasted(t *testing.T) {
	tests := []struct{ goos, path, want string }{
		{"linux", "/var/lib/niac", "ls -ld '/var/lib/niac'"},
		{"darwin", "/Library/Application Support/NIAC", "ls -ld '/Library/Application Support/NIAC'"},
		{"linux", "/srv/lab's $(id); data", `ls -ld '/srv/lab'\''s $(id); data'`},
		{"windows", `C:\Program Files\NIAC`, `icacls "C:\Program Files\NIAC"`},
	}
	for _, tt := range tests {
		if got := accessCommand(tt.goos, tt.path); got != tt.want {
			t.Errorf("accessCommand(%s, %s) = %s, want %s", tt.goos, tt.path, got, tt.want)
		}
	}
}
