package daemon

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// A start under the ID of a running session is refused, not turned into a
// replacement: the running session keeps running, untouched.
func TestStartUnderARunningSessionIDIsRefused(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	t.Setenv("NIAC_CONFIGS_DIR", t.TempDir())
	daemon := routedTestDaemon(t)
	if err := daemon.StartSimulation(routedTestRequest("active-router")); err != nil {
		t.Fatalf("StartSimulation(first) error = %v", err)
	}
	active := daemon.simulation
	activeYAML, err := os.ReadFile(active.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	stopped := false
	active.cancel = func() { stopped = true }

	err = daemon.StartSimulation(routedTestRequest("second-router"))

	refusal, ok := apierr.As(err)
	if !ok {
		t.Fatalf("StartSimulation(second) = %v, want an operator refusal", err)
	}
	if refusal.Code != apierr.SessionConflict || refusal.Code.HTTPStatus() != http.StatusConflict {
		t.Fatalf("refusal = %s, want 409 %s", refusal.Code, apierr.SessionConflict)
	}
	if want := `Scenario "default" is already running.`; refusal.Message != want {
		t.Errorf("message = %q, want %q", refusal.Message, want)
	}
	if !strings.Contains(refusal.Hint, "niac simulation stop default") ||
		!strings.Contains(refusal.Hint, "Stop on the Simulation page") {
		t.Errorf("hint = %q, want both ways to stop the running scenario", refusal.Hint)
	}
	if stopped || daemon.simulation != active || daemon.sessions.len() != 1 {
		t.Fatal("the refused start touched the running session")
	}
	persisted, err := os.ReadFile(active.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(persisted) != string(activeYAML) {
		t.Fatal("the refused start rewrote the running session's configuration")
	}
}

const flatTestConfig = `devices:
  - name: flat-router
    type: router
    mac: "02:00:00:00:00:01"
    ips: ["192.0.2.10"]
`

// Every start needs a binding the operator approved, a flat scenario's too.
// Start and preflight say the same thing, with the command that approves it.
func TestFlatScenarioNeedsAnApprovedBinding(t *testing.T) {
	policies := []fabric.PhysicalAttachmentPolicy{
		{Interface: "flat-direct0", Mode: fabric.ModeDirect},
		{Interface: "flat-access0", Mode: fabric.ModeAccess, AccessVLAN: 200},
		{Interface: "flat-two0", Mode: fabric.ModeDirect},
		{Interface: "flat-two0", Mode: fabric.ModeAccess, AccessVLAN: 200},
	}
	tests := []struct {
		name     string
		req      api.SimulationRequest
		wantCode fabric.DiagnosticCode
		wantHint string
	}{
		{
			name: "approved direct, mode from the policy",
			req:  api.SimulationRequest{Interface: "flat-direct0"},
		},
		{
			name: "approved access",
			req:  api.SimulationRequest{Interface: "flat-access0", AttachmentMode: fabric.ModeAccess, AccessVLAN: 200},
		},
		{
			name:     "no policy for the interface",
			req:      api.SimulationRequest{Interface: "lo0", AttachmentMode: fabric.ModeDirect},
			wantCode: fabric.CodeAttachmentPolicyDenied,
			wantHint: "niac attachment-policy add lo0=direct`",
		},
		{
			name: "approved for another VLAN",
			req: api.SimulationRequest{
				Interface: "flat-access0", AttachmentMode: fabric.ModeAccess, AccessVLAN: 210,
			},
			wantCode: fabric.CodeAttachmentPolicyDenied,
			wantHint: "niac attachment-policy add flat-access0=access:210`",
		},
		{
			name:     "unset mode with no policy",
			req:      api.SimulationRequest{Interface: "lo0"},
			wantCode: fabric.CodeInvalidAttachmentMode,
		},
		{
			name:     "unset mode with two policies",
			req:      api.SimulationRequest{Interface: "flat-two0"},
			wantCode: fabric.CodeInvalidAttachmentMode,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(e2eDryRunEnv, "true")
			t.Setenv("NIAC_CONFIGS_DIR", t.TempDir())
			daemon, err := NewDaemon(Config{StoragePath: "disabled", AttachmentPolicies: policies})
			if err != nil {
				t.Fatal(err)
			}
			daemon.apiServer = api.NewServer(api.ServerConfig{})
			t.Cleanup(func() { _ = daemon.StopSimulation("") })
			req := tt.req
			req.ConfigData = flatTestConfig

			report, err := daemon.PreflightSimulation(req)
			if err != nil {
				t.Fatalf("PreflightSimulation() error = %v", err)
			}
			startErr := daemon.StartSimulation(req)

			if tt.wantCode == "" {
				if !report.Safe || startErr != nil {
					t.Fatalf("preflight safe = %v %#v, start = %v; want both to pass",
						report.Safe, report.Diagnostics, startErr)
				}
				return
			}
			assertStartRefused(t, report, startErr, tt.wantCode, tt.wantHint)
			if daemon.GetStatus().Running {
				t.Fatal("a refused start left a session running")
			}
		})
	}
}

// assertStartRefused checks that preflight and start refuse with the same one
// diagnostic, and that its hint carries the fix.
func assertStartRefused(
	t *testing.T, report fabric.Report, startErr error, code fabric.DiagnosticCode, hint string,
) {
	t.Helper()
	if report.Safe || len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != code {
		t.Fatalf("preflight diagnostics = %#v, want one %s", report.Diagnostics, code)
	}
	if !strings.Contains(report.Diagnostics[0].Hint, hint) {
		t.Errorf("preflight hint = %q, want %q", report.Diagnostics[0].Hint, hint)
	}
	unsafe, ok := errors.AsType[*fabric.UnsafeTopologyError](startErr)
	if !ok || len(unsafe.Diagnostics) != 1 || unsafe.Diagnostics[0] != report.Diagnostics[0] {
		t.Fatalf("StartSimulation() = %v, want the preflight's diagnostic", startErr)
	}
}

// Recovery starts a saved session the way a start does, so a flat session on
// an interface the operator no longer approves fails recovery, and the card
// says how to approve it.
func TestRecoveryRefusesAFlatSessionOnAnUnapprovedInterface(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	configDir := t.TempDir()
	t.Setenv("NIAC_CONFIGS_DIR", configDir)
	configPath := filepath.Join(configDir, "flat.yaml")
	if err := os.WriteFile(configPath, []byte(flatTestConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	recoveryPath := filepath.Join(t.TempDir(), activeSimulationFileName)
	writeActiveSimulationFixture(t, recoveryPath, activeSimulationState{
		SchemaVersion: activeSimulationSchemaVersion,
		Sessions: []activeSimulationEntry{{Request: api.SimulationRequest{
			SessionID: "lab", Interface: "unapproved0", AttachmentMode: fabric.ModeDirect, ConfigPath: configPath,
		}, Generation: "00000000000000000000000000000001"}},
		SavedAt: time.Now().UTC(),
	})

	daemon := recoveryTestDaemon(t, recoveryPath)
	daemon.recoverActiveSimulation()

	status := daemon.GetStatus()
	if status.Running || status.Recovery == nil || len(status.Recovery.Failed) != 1 {
		t.Fatalf("status = %#v, want one failed saved session", status)
	}
	reason := status.Recovery.Failed[0].Reason
	for _, want := range []string{
		`interface "unapproved0" is not approved for a direct binding`,
		"niac attachment-policy add unapproved0=direct`",
	} {
		if !strings.Contains(reason, want) {
			t.Errorf("reason = %q, want it to contain %q", reason, want)
		}
	}
}

func routedTestDaemon(t *testing.T) *Daemon {
	t.Helper()
	daemon, err := NewDaemon(Config{
		StoragePath: "disabled",
		AttachmentPolicies: []fabric.PhysicalAttachmentPolicy{{
			Interface: "routed0", Mode: fabric.ModeAccess, AccessVLAN: 200,
		}},
	})
	if err != nil {
		t.Fatalf("NewDaemon() error = %v", err)
	}
	daemon.apiServer = api.NewServer(api.ServerConfig{})
	t.Cleanup(func() {
		if daemon.simulation != nil {
			_ = daemon.StopSimulation("")
		}
	})
	return daemon
}

func routedTestRequest(name string) api.SimulationRequest {
	return api.SimulationRequest{
		Interface:      "routed0",
		Attachment:     "tester",
		AttachmentMode: fabric.ModeAccess,
		AccessVLAN:     200,
		ConfigData: "networks:\n" +
			"  - name: lab-access\n" +
			"    subnet: 192.0.2.0/24\n" +
			"attachments:\n" +
			"  - name: tester\n" +
			"    connect: lab-access\n" +
			"devices:\n" +
			"  - name: " + name + "\n" +
			"    type: router\n" +
			"    mac: \"02:00:00:00:00:01\"\n" +
			"    interfaces:\n" +
			"      - name: outside\n" +
			"        network: lab-access\n" +
			"        address: 192.0.2.10/24\n",
	}
}
