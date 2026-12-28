package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

type preflightDaemon struct {
	request        SimulationRequest
	report         fabric.Report
	err            error
	policies       []fabric.PhysicalAttachmentPolicy
	attachments    SimulationAttachments
	attachmentsErr error
	startErr       error
	stopErr        error
	selectErr      error
	selected       string
	stopped        string
	started        bool
	pinned         AttachmentPin
	pinSession     string
	pinErr         error
	forgetErr      error
	forgotten      string
	approveErr     error
	approval       AttachmentApproval
	replaced       []string
	flags          []fabric.PhysicalAttachmentPolicy
	change         AttachmentChange
	removed        AttachmentPolicy
	status         SimulationStatus
	scenario       SessionScenario
	scenarioErr    error
}

func (d *preflightDaemon) PreflightSimulation(req SimulationRequest) (fabric.Report, error) {
	d.request = req
	return d.report, d.err
}

func (d *preflightDaemon) AttachmentPolicies() []fabric.PhysicalAttachmentPolicy {
	return d.policies
}

func (d *preflightDaemon) ApproveAttachment(approval AttachmentApproval) ([]string, error) {
	if d.approveErr != nil {
		return nil, d.approveErr
	}
	d.approval = approval
	d.policies = append(d.policies, fabric.PhysicalAttachmentPolicy{
		Interface: approval.Interface, Mode: fabric.AttachmentMode(approval.Mode),
	})
	return d.replaced, nil
}

func (d *preflightDaemon) ChangeAttachment(change AttachmentChange) ([]string, error) {
	if d.approveErr != nil {
		return nil, d.approveErr
	}
	d.change = change
	return d.replaced, nil
}

func (d *preflightDaemon) RemoveAttachment(policy AttachmentPolicy) error {
	if d.approveErr != nil {
		return d.approveErr
	}
	d.removed = policy
	return nil
}

func (d *preflightDaemon) AttachmentPolicyFlags() []fabric.PhysicalAttachmentPolicy { return d.flags }

func (d *preflightDaemon) SimulationAttachments(
	req SimulationRequest,
) (SimulationAttachments, error) {
	d.request = req
	return d.attachments, d.attachmentsErr
}

func (d *preflightDaemon) PinAttachmentClient(sessionID string, pin AttachmentPin) error {
	d.pinSession, d.pinned = sessionID, pin
	return d.pinErr
}

func TestHandleSimulationPreflightReturnsManagedPathValidationError(t *testing.T) {
	daemon := &preflightDaemon{err: config.ErrPathOutsideManagedRoots}
	server := &Server{daemon: daemon}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/preflight", strings.NewReader(`{
  "interface":"eth0",
  "configPath":"/etc/niac.yaml"
}`))
	rec := httptest.NewRecorder()

	admitted(server.handleSimulationPreflight)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if response := decodeAPIError(t, rec); response.Code != apierr.InvalidInput || response.Field != "config_path" {
		t.Fatalf("response = %#v", response)
	}
}

func TestHandleSimulationPreflightAcceptsGeneratedFleetBody(t *testing.T) {
	configData := "devices: []\n" + strings.Repeat("# generated fleet padding\n", 50_000)
	body, err := json.Marshal(SimulationRequest{Interface: "eth0", ConfigData: configData})
	if err != nil {
		t.Fatal(err)
	}
	if len(body) <= MaxRequestBodySize {
		t.Fatalf(
			"request body = %d bytes, want more than legacy limit %d",
			len(body),
			MaxRequestBodySize,
		)
	}
	daemon := &preflightDaemon{}
	server := &Server{daemon: daemon}
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/simulation/preflight",
		bytes.NewReader(body),
	)
	rec := httptest.NewRecorder()

	admitted(server.handleSimulationPreflight)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if daemon.request.ConfigData != configData {
		t.Fatalf(
			"preflight received %d config bytes, want %d",
			len(daemon.request.ConfigData),
			len(configData),
		)
	}
}

func (d *preflightDaemon) StartSimulation(_ SimulationRequest) error {
	d.started = true
	return d.startErr
}

func (d *preflightDaemon) StopSimulation(sessionID string) error {
	d.stopped = sessionID
	return d.stopErr
}

func (d *preflightDaemon) ForgetSavedSession(sessionID string) error {
	d.forgotten = sessionID
	return d.forgetErr
}

func (d *preflightDaemon) StopSavedSimulation(sessionID string) error {
	if d.scenario.Unsaved {
		return &UnsavedScenarioError{SessionID: sessionID}
	}
	return d.StopSimulation(sessionID)
}

func (d *preflightDaemon) ForgetSavedScenario(sessionID string) error {
	if d.scenario.Unsaved {
		return &UnsavedScenarioError{SessionID: sessionID}
	}
	return d.ForgetSavedSession(sessionID)
}

func (d *preflightDaemon) SessionScenario(string) (SessionScenario, error) {
	return d.scenario, d.scenarioErr
}

func (d *preflightDaemon) SelectSimulation(sessionID string) error {
	d.selected = sessionID
	return d.selectErr
}

func TestHandleSimulationSelectTargetsOneSession(t *testing.T) {
	daemon := &preflightDaemon{}
	server := &Server{daemon: daemon}
	req := httptest.NewRequest(http.MethodPut, "/api/v1/simulation", strings.NewReader(`{"sessionId":"hospital"}`))
	rec := httptest.NewRecorder()

	admitted(server.handleSimulation)(rec, req)

	if rec.Code != http.StatusOK || daemon.selected != "hospital" {
		t.Fatalf("status = %d, selected = %q", rec.Code, daemon.selected)
	}
}
func (d *preflightDaemon) GetStatus() SimulationStatus { return d.status }

func TestHandleSimulationStartReturnsManagedPathValidationError(t *testing.T) {
	server := &Server{daemon: &preflightDaemon{startErr: config.ErrPathOutsideManagedRoots}}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/simulation", strings.NewReader(`{
  "interface":"eth0",
  "configPath":"/etc/niac.yaml"
}`))
	rec := httptest.NewRecorder()

	admitted(server.handleSimulationStart)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if response := decodeAPIError(t, rec); response.Code != apierr.InvalidInput || response.Field != "config_path" {
		t.Fatalf("response = %#v", response)
	}
}

func TestHandleSimulationStartReturnsSessionConflict(t *testing.T) {
	server := &Server{
		daemon: &preflightDaemon{startErr: ErrSimulationSessionConflict},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/simulation", strings.NewReader(`{
  "sessionId":"warehouse",
  "interface":"eth0",
  "configData":"devices: []"
}`))
	rec := httptest.NewRecorder()

	admitted(server.handleSimulationStart)(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
}

func TestHandleSimulationStopReturnsSessionNotFound(t *testing.T) {
	server := &Server{daemon: &preflightDaemon{stopErr: ErrSimulationSessionNotFound}}
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/simulation?sessionId=hospital", nil)
	rec := httptest.NewRecorder()

	server.handleSimulationStop(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

// An unclassified start failure is the daemon's own fault: the cause goes to
// the daemon log under the request ID, and only the ID goes to the client.
// The log used to omit the cause in case it held config-derived secrets, which
// left a bare "Failed to start simulation" that no one could act on. The cause
// is now logged once the daemon has scrubbed the configuration's own secret
// values from it.
func TestHandleSimulationStartLogsCauseNotResponse(t *testing.T) {
	const secret = "do-not-log-this-password"
	const cause = "pcap: some internal failure detail"
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	server := &Server{
		daemon: &preflightDaemon{startErr: NewScrubbedError(
			errors.New(cause+" with password "+secret), cause+" with password [REDACTED]",
		)},
		logger: slog.Default(),
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/simulation", strings.NewReader(`{
  "interface":"eth0",
  "configData":"devices: []"
}`))
	rec := httptest.NewRecorder()

	admitted(server.handleSimulationStart)(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if !strings.Contains(logs.String(), cause) ||
		!strings.Contains(logs.String(), "request_id="+decodeAPIError(t, rec).RequestID) {
		t.Fatalf("log lacks the cause or the request ID: %s", logs.String())
	}
	if strings.Contains(logs.String(), secret) {
		t.Fatalf("log contains sensitive error text: %s", logs.String())
	}
	if strings.Contains(rec.Body.String(), cause) || strings.Contains(rec.Body.String(), secret) {
		t.Fatalf("response carries the internal cause: %s", rec.Body.String())
	}
	if !strings.Contains(
		rec.Body.String(),
		"report the request ID shown with this error; the "+daemonLog()+" records the cause",
	) {
		t.Fatalf("response does not point at the log entry: %s", rec.Body.String())
	}
}

func TestHandleSimulationPreflight(t *testing.T) {
	daemon := &preflightDaemon{report: fabric.Report{Safe: true}}
	server := &Server{daemon: daemon}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/preflight", strings.NewReader(`{
  "interface":"eth0",
  "configData":"devices: []",
  "attachment":"tester",
  "attachmentMode":"access",
  "accessVlan":2
}`))
	rec := httptest.NewRecorder()

	admitted(server.handleSimulationPreflight)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if daemon.request.AccessVLAN != 2 {
		t.Fatalf("access VLAN = %d, want 2", daemon.request.AccessVLAN)
	}
	var report fabric.Report
	if err := json.NewDecoder(rec.Body).Decode(&report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if !report.Safe {
		t.Fatal("safe = false, want true")
	}
}

func TestHandleSimulationPreflightRejectsUnknownField(t *testing.T) {
	server := &Server{daemon: &preflightDaemon{}}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/preflight", strings.NewReader(`{
  "interface":"eth0",
  "configData":"devices: []",
  "unknown":true
}`))
	rec := httptest.NewRecorder()

	admitted(server.handleSimulationPreflight)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandleSimulationPreflightRejectsForgedPolicyApproval(t *testing.T) {
	server := &Server{daemon: &preflightDaemon{}}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/preflight", strings.NewReader(`{
  "interface":"eth0",
  "configData":"devices: []",
  "dedicated":true
}`))
	rec := httptest.NewRecorder()

	admitted(server.handleSimulationPreflight)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandleSimulationPreflightAllowsFlatConfigWithoutAttachment(t *testing.T) {
	daemon := &preflightDaemon{report: fabric.Report{Safe: true}}
	server := &Server{daemon: daemon}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/simulation/preflight", strings.NewReader(`{
  "interface":"eth0",
  "configData":"devices:\n  - name: edge\n    type: router\n    mac: 02:00:00:00:00:01\n    ip: 192.0.2.1"
}`))
	rec := httptest.NewRecorder()

	admitted(server.handleSimulationPreflight)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}
