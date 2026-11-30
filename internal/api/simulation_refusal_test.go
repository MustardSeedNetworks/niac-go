package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// TestSimulationStartRefusals pins the code, status, message and next step
// the operator gets for each class of start failure. A generic 500 for any of
// these is the defect this table exists to prevent.
func TestSimulationStartRefusals(t *testing.T) {
	policyDenied := fabric.CompilePhysicalBinding(fabric.Binding{Interface: "feth0", Mode: fabric.ModeDirect})
	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantCode    string
		wantMessage string
		wantHint    string
	}{
		{
			name: "interface does not exist",
			err: &OperatorError{
				Status: http.StatusUnprocessableEntity, Code: CodeInterfaceNotFound,
				Message: "Interface feth0 does not exist on this host.",
				Hint:    "Pick one of this host's interfaces: en0, lo0.",
			},
			wantStatus: http.StatusUnprocessableEntity, wantCode: CodeInterfaceNotFound,
			wantMessage: "Interface feth0 does not exist", wantHint: "en0, lo0",
		},
		{
			name:       "interface not approved by attachment policy",
			err:        fabric.NewUnsafeTopologyError(policyDenied.Diagnostics),
			wantStatus: http.StatusUnprocessableEntity, wantCode: CodeInterfaceNotApproved,
			wantMessage: `interface "feth0" is not approved`,
			wantHint:    "niac attachment-policy add feth0=direct",
		},
		{
			name: "interface down",
			err: &OperatorError{
				Status: http.StatusConflict, Code: CodeInterfaceDown,
				Message: "Interface en16 is down.", Hint: "sudo ifconfig en16 up",
			},
			wantStatus: http.StatusConflict, wantCode: CodeInterfaceDown,
			wantMessage: "en16 is down", wantHint: "ifconfig en16 up",
		},
		{
			name: "capture permission denied",
			err: &OperatorError{
				Status: http.StatusConflict, Code: CodePermissionDenied,
				Message: "The daemon is not allowed to capture on eth0.", Hint: "Run the daemon as root",
			},
			wantStatus: http.StatusConflict, wantCode: CodePermissionDenied,
			wantMessage: "not allowed to capture", wantHint: "as root",
		},
		{
			name: "semantic validation findings",
			err: &config.ListError{Errors: []*config.Error{
				{Field: "devices[1].mac", Message: "duplicate MAC address"},
			}},
			wantStatus: http.StatusUnprocessableEntity, wantCode: CodeConfigInvalid,
			wantMessage: "The configuration is invalid.", wantHint: "Fix the fields listed below",
		},
		{
			name:       "configuration does not load",
			err:        fmt.Errorf("%w: load configuration: yaml: line 3: bad indent", ErrSimulationConfigInvalid),
			wantStatus: http.StatusUnprocessableEntity, wantCode: CodeConfigInvalid,
			wantMessage: "The configuration is invalid.", wantHint: "Fix the problems listed below",
		},
		{
			name: "other compiler findings",
			err: fabric.NewUnsafeTopologyError([]fabric.Diagnostic{{
				Code: fabric.CodeDuplicateInterfaceAddr, Field: "devices[a]", Message: "duplicate address",
			}}),
			wantStatus: http.StatusUnprocessableEntity, wantCode: CodeConfigInvalid,
			wantMessage: "cannot be compiled", wantHint: "Preflight reports the same list",
		},
		{
			name:       "binding held by another scenario",
			err:        fmt.Errorf("%w: eth0", ErrSimulationSessionConflict),
			wantStatus: http.StatusConflict, wantCode: CodeSessionConflict,
			wantMessage: "already used by another running scenario", wantHint: "Stop that scenario first",
		},
		{
			name:       "daemon session capacity",
			err:        ErrSimulationSessionCapacity,
			wantStatus: http.StatusConflict, wantCode: "session_capacity_reached",
			wantMessage: "maximum number of scenarios", wantHint: "Stop a running scenario",
		},
		{
			name:       "missing SSH password",
			err:        fmt.Errorf("%w: NIAC_SSH_PASSWORD", config.ErrSSHPasswordUnavailable),
			wantStatus: http.StatusUnprocessableEntity, wantCode: CodeConfigInvalid,
			wantMessage: "SSH password", wantHint: "ssh.passwordEnv",
		},
		{
			name:       "internal fault",
			err:        errors.New("capture ring allocation failed"),
			wantStatus: http.StatusInternalServerError, wantCode: "simulation_start_failed",
			wantMessage: "internal error", wantHint: "request ID REQ-1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := &Server{daemon: &preflightDaemon{startErr: tt.err}}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/simulation",
				strings.NewReader(`{"interface":"feth0","scenarioName":"basic-network"}`))
			req.Header.Set("X-Request-ID", "REQ-1")
			rec := httptest.NewRecorder()

			server.handleSimulationStart(rec, req)

			var body ErrorResponse
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if rec.Code != tt.wantStatus || body.Error != tt.wantCode {
				t.Fatalf("got %d %s, want %d %s (%+v)", rec.Code, body.Error, tt.wantStatus, tt.wantCode, body)
			}
			if !strings.Contains(body.Message, tt.wantMessage) {
				t.Errorf("message = %q, want it to contain %q", body.Message, tt.wantMessage)
			}
			if !strings.Contains(body.Hint, tt.wantHint) {
				t.Errorf("hint = %q, want it to contain %q", body.Hint, tt.wantHint)
			}
			if body.RequestID != "REQ-1" {
				t.Errorf("requestId = %q, want REQ-1", body.RequestID)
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

	server.handleSimulationPreflight(rec, req)

	var body ErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if rec.Code != http.StatusUnprocessableEntity || body.Error != CodeConfigInvalid || body.Hint == "" {
		t.Fatalf("got %d %+v, want 422 config_invalid with a hint", rec.Code, body)
	}
	if len(body.Details) == 0 || !strings.Contains(body.Details[len(body.Details)-1].Issue, "core-1") {
		t.Fatalf("details = %+v, want the finding", body.Details)
	}
}

// TestRefusalLogRedactsCause: the log quotes only the text the daemon
// scrubbed of the configuration's secrets, and the response never carries
// the cause. A cause never scrubbed against a configuration logs as its type.
func TestRefusalLogRedactsCause(t *testing.T) {
	const secret = "s3cret-community"
	refusal := &OperatorError{
		Status: http.StatusUnprocessableEntity, Code: CodeConfigInvalid, Message: "The configuration is invalid.",
		Cause: fmt.Errorf("load: device core rejected %s", secret),
	}
	tests := []struct {
		name    string
		err     error
		wantLog string
	}{
		{
			"scrubbed against the configuration",
			NewScrubbedError(refusal, "load: device core rejected [REDACTED]"),
			"load: device core rejected [REDACTED]",
		},
		{"no configuration to scrub against", refusal, "text withheld"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })
			server := &Server{daemon: &preflightDaemon{startErr: tt.err}}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/simulation",
				strings.NewReader(`{"interface":"eth0","scenarioName":"basic-network"}`))
			rec := httptest.NewRecorder()

			server.handleSimulationStart(rec, req)

			if !strings.Contains(logs.String(), tt.wantLog) {
				t.Fatalf("log lacks %q: %s", tt.wantLog, logs.String())
			}
			if strings.Contains(logs.String(), secret) || strings.Contains(rec.Body.String(), secret) {
				t.Fatalf("secret leaked; log=%s body=%s", logs.String(), rec.Body.String())
			}
		})
	}
}
