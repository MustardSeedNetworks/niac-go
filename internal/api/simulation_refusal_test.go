package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// TestSimulationStartRefusals pins the code, status, message and next step
// the operator gets for each class of start failure, and that the cause is
// logged under the request ID the response quotes and never sent. A generic
// 500 for any of these is the defect this table exists to prevent.
func TestSimulationStartRefusals(t *testing.T) {
	policyDenied := fabric.CompilePhysicalBinding(fabric.Binding{Interface: "feth0", Mode: fabric.ModeDirect})
	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantCode    apierr.Code
		wantMessage string
		wantHint    string
		wantDetail  string
	}{
		{
			name: "interface does not exist",
			err: apierr.New(apierr.InterfaceNotFound, "Interface feth0 does not exist on this host.",
				"Pick one of this host's interfaces: en0, lo0."),
			wantStatus: http.StatusNotFound, wantCode: apierr.InterfaceNotFound,
			wantMessage: "Interface feth0 does not exist", wantHint: "en0, lo0",
		},
		{
			name:       "interface not approved by attachment policy",
			err:        fabric.NewUnsafeTopologyError(policyDenied.Diagnostics),
			wantStatus: http.StatusForbidden, wantCode: apierr.InterfaceNotApproved,
			wantMessage: `interface "feth0" is not approved`,
			wantHint:    "niac attachment-policy add feth0=direct",
		},
		{
			name: "interface down",
			err: apierr.New(apierr.InterfaceDown, "Interface en16 is down.",
				"Bring the interface up: `sudo ifconfig en16 up`."),
			wantStatus: http.StatusUnprocessableEntity, wantCode: apierr.InterfaceDown,
			wantMessage: "en16 is down", wantHint: "ifconfig en16 up",
		},
		{
			name: "capture permission denied",
			err: apierr.New(apierr.PermissionDenied, "The daemon is not allowed to capture on eth0.",
				"Run the daemon as root"),
			wantStatus: http.StatusForbidden, wantCode: apierr.PermissionDenied,
			wantMessage: "not allowed to capture", wantHint: "as root",
		},
		{
			name: "semantic validation findings",
			err: &config.ListError{Errors: []*config.Error{
				{Field: "devices[1].mac", Message: "duplicate MAC address", Line: 7},
			}},
			wantStatus: http.StatusBadRequest, wantCode: apierr.ConfigInvalid,
			wantMessage: "The configuration is invalid.", wantHint: "Fix the fields listed",
			wantDetail: "devices[1].mac (line 7): duplicate MAC address",
		},
		{
			name:       "configuration does not load",
			err:        fmt.Errorf("%w: load configuration: yaml: line 3: bad indent", ErrSimulationConfigInvalid),
			wantStatus: http.StatusBadRequest, wantCode: apierr.ConfigInvalid,
			wantMessage: "The configuration is invalid.", wantHint: "Fix the problems listed",
			wantDetail: "bad indent",
		},
		{
			name: "other compiler findings",
			err: fabric.NewUnsafeTopologyError([]fabric.Diagnostic{{
				Code: fabric.CodeDuplicateInterfaceAddr, Field: "devices[a]", Message: "duplicate address",
			}}),
			wantStatus: http.StatusBadRequest, wantCode: apierr.ConfigInvalid,
			wantMessage: "cannot be compiled", wantHint: "Preflight reports the same list",
			wantDetail: "devices[a]: duplicate address",
		},
		{
			name:       "binding held by another scenario",
			err:        fmt.Errorf("%w: eth0", ErrSimulationSessionConflict),
			wantStatus: http.StatusConflict, wantCode: apierr.SessionConflict,
			wantMessage: "already used by another running scenario", wantHint: "Stop that scenario first",
		},
		{
			name:       "daemon session capacity",
			err:        ErrSimulationSessionCapacity,
			wantStatus: http.StatusConflict, wantCode: apierr.Conflict,
			wantMessage: "maximum number of scenarios", wantHint: "Stop a running scenario",
		},
		{
			name:       "too many devices for the host",
			err:        ErrSimulationDeviceLimitExceeded,
			wantStatus: http.StatusUnprocessableEntity, wantCode: apierr.Precondition,
			wantMessage: "more devices than this host", wantHint: "Remove devices",
		},
		{
			name:       "missing SSH password",
			err:        fmt.Errorf("%w: NIAC_SSH_PASSWORD", config.ErrSSHPasswordUnavailable),
			wantStatus: http.StatusBadRequest, wantCode: apierr.ConfigInvalid,
			wantMessage: "SSH password", wantHint: "ssh.passwordEnv",
		},
		{
			name:       "configuration outside managed storage",
			err:        fmt.Errorf("resolve: %w", config.ErrPathOutsideManagedRoots),
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput,
			wantMessage: "outside NIAC-managed storage", wantHint: "niac list scenarios",
		},
		{
			name: "configuration outside managed storage, as the daemon wraps it",
			err: fmt.Errorf("%w: load configuration: %w", ErrSimulationConfigInvalid,
				config.ErrPathOutsideManagedRoots),
			wantStatus: http.StatusBadRequest, wantCode: apierr.InvalidInput,
			wantMessage: "outside NIAC-managed storage", wantHint: "niac list scenarios",
		},
		{
			name: "internal fault",
			err: NewScrubbedError(
				errors.New("capture ring allocation failed"),
				"capture ring allocation failed",
			),
			wantStatus:  http.StatusInternalServerError,
			wantCode:    apierr.Internal,
			wantMessage: "internal error while starting",
			wantHint:    "report the request ID",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logs := captureLogs(t)
			server := &Server{daemon: &preflightDaemon{startErr: tt.err}}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/simulation",
				strings.NewReader(`{"interface":"feth0","scenarioName":"basic-network"}`))
			rec := httptest.NewRecorder()

			admitted(server.handleSimulationStart)(rec, req)

			body := assertRefusal(t, rec, tt.wantStatus, tt.wantCode, tt.wantMessage, tt.wantHint)
			if tt.wantDetail != "" && !strings.Contains(apierr.New(body.Code, body.Message, "").
				WithDetails(body.Details...).Error(), tt.wantDetail) {
				t.Errorf("details = %+v, want one reading %q", body.Details, tt.wantDetail)
			}
			assertContainsAll(t, "log", logs.String(), "request_id="+body.RequestID, "code="+string(tt.wantCode))
			if strings.Contains(rec.Body.String(), "capture ring") {
				t.Errorf("response carries the cause: %s", rec.Body.String())
			}
		})
	}
}

// TestSimulationPreflightRefusalsMatchStart: preflight answers a failure it
// cannot compile past with the same code and next step start would.
func TestSimulationPreflightRefusalsMatchStart(t *testing.T) {
	server := &Server{daemon: &preflightDaemon{
		err: fmt.Errorf("%w: behaviour target core-1 does not exist", ErrSimulationConfigInvalid),
	}}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/preflight",
		strings.NewReader(`{"interface":"eth0","configData":"devices: []"}`))
	rec := httptest.NewRecorder()

	admitted(server.handleSimulationPreflight)(rec, req)

	body := decodeAPIError(t, rec)
	if rec.Code != http.StatusBadRequest || body.Code != apierr.ConfigInvalid || body.Hint == "" {
		t.Fatalf("got %d %+v, want 400 config_invalid with a hint", rec.Code, body)
	}
	if len(body.Details) == 0 || !strings.Contains(body.Details[len(body.Details)-1].Reason, "core-1") {
		t.Fatalf("details = %+v, want the finding", body.Details)
	}
}

// TestRefusalLogCarriesNoUnscrubbedCause: a classified refusal logs its code,
// request ID and operator message. Its cause is logged only as the daemon
// scrubbed it: one that never passed the scrub can quote configuration values,
// so only its type is logged. The response carries no cause either.
func TestRefusalLogCarriesNoUnscrubbedCause(t *testing.T) {
	const secret = "s3cret-community"
	logs := captureLogs(t)
	server := &Server{daemon: &preflightDaemon{startErr: apierr.Wrap(
		fmt.Errorf("load: device core rejected %s", secret),
		apierr.ConfigInvalid, "The configuration is invalid.", "Fix it.")}}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/simulation",
		strings.NewReader(`{"interface":"eth0","scenarioName":"basic-network"}`))
	rec := httptest.NewRecorder()

	admitted(server.handleSimulationStart)(rec, req)

	body := decodeAPIError(t, rec)
	for _, want := range []string{"code=config_invalid", "request_id=" + body.RequestID, "The configuration is invalid."} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log lacks %q: %s", want, logs.String())
		}
	}
	if strings.Contains(logs.String(), secret) || strings.Contains(rec.Body.String(), secret) {
		t.Fatalf("cause leaked; log=%s body=%s", logs.String(), rec.Body.String())
	}
}

func TestSimulationStopRefusals(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   apierr.Code
		wantHint   string
	}{
		{
			"nothing running",
			ErrNoSimulationRunning,
			http.StatusUnprocessableEntity,
			apierr.Precondition,
			"Nothing to stop",
		},
		{
			"unknown scenario",
			ErrSimulationSessionNotFound,
			http.StatusNotFound,
			apierr.NotFound,
			"list what is running",
		},
		{
			"internal fault", errors.New("persist sessions: disk full"),
			http.StatusInternalServerError, apierr.Internal, "report the request ID",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := &Server{daemon: &preflightDaemon{stopErr: tt.err}}
			req := httptest.NewRequest(http.MethodDelete, "/api/v1/simulation", nil)
			rec := httptest.NewRecorder()

			server.handleSimulationStop(rec, req)

			body := decodeAPIError(t, rec)
			if rec.Code != tt.wantStatus || body.Code != tt.wantCode || !strings.Contains(body.Hint, tt.wantHint) {
				t.Fatalf("got %d %+v, want %d %s with hint %q", rec.Code, body, tt.wantStatus, tt.wantCode, tt.wantHint)
			}
			if strings.Contains(rec.Body.String(), "disk full") {
				t.Fatalf("response carries the cause: %s", rec.Body.String())
			}
		})
	}
}

// TestStopFaultLogsTheScrubbedCause: an internal stop fault the daemon
// scrubbed is logged with its text under the request ID.
func TestStopFaultLogsTheScrubbedCause(t *testing.T) {
	logs := captureLogs(t)
	cause := errors.New("persist sessions: disk full")
	server := &Server{daemon: &preflightDaemon{stopErr: NewScrubbedError(cause, cause.Error())}}
	rec := httptest.NewRecorder()

	server.handleSimulationStop(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/simulation", nil))

	body := decodeAPIError(t, rec)
	if !strings.Contains(logs.String(), "persist sessions: disk full") ||
		!strings.Contains(logs.String(), "request_id="+body.RequestID) {
		t.Fatalf("log lacks the cause or request ID: %s", logs.String())
	}
}

// TestNotApprovedRefusalLogsTheScrubbedCause: the daemon scrubs a compile
// failure before the API sees it, and the refusal logs that scrubbed text
// rather than withholding it (interface_not_approved is the case ADR 0006
// was written for).
func TestNotApprovedRefusalLogsTheScrubbedCause(t *testing.T) {
	logs := captureLogs(t)
	policyDenied := fabric.CompilePhysicalBinding(fabric.Binding{Interface: "feth0", Mode: fabric.ModeDirect})
	scrubbed := NewScrubbedError(fabric.NewUnsafeTopologyError(policyDenied.Diagnostics),
		"scrubbed compile failure for feth0")
	server := &Server{daemon: &preflightDaemon{startErr: scrubbed}}
	rec := httptest.NewRecorder()

	admitted(server.handleSimulationStart)(rec, httptest.NewRequest(http.MethodPost, "/api/v1/simulation",
		strings.NewReader(`{"interface":"feth0","scenarioName":"basic-network"}`)))

	body := assertRefusal(t, rec, http.StatusForbidden, apierr.InterfaceNotApproved, "not approved",
		"niac attachment-policy add feth0=direct")
	assertContainsAll(t, "log", logs.String(), "scrubbed compile failure for feth0", "request_id="+body.RequestID)
}
