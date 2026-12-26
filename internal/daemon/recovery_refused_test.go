package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
)

func sshScenario(device, variable string) string {
	return fmt.Sprintf(`devices:
  - name: %s
    type: switch
    mac: "02:00:00:00:00:01"
    ips: ["192.0.2.10"]
    ssh: {enabled: true, username: admin, password_env: %s}
`, device, variable)
}

// A saved session whose scenario is refused does not keep the others from coming
// back, and its reason says what to change.
func TestARefusedScenarioLeavesTheOthersRunning(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	t.Setenv("NIAC_SSH_NEW_PASSWORD", "test-password")
	configDir := t.TempDir()
	t.Setenv("NIAC_CONFIGS_DIR", configDir)
	t.Setenv("NIAC_LIBRARY_ROOT", t.TempDir())
	writeScenario(t, filepath.Join(configDir, "new.yaml"), sshScenario("new-sw", "NIAC_SSH_NEW_PASSWORD"))

	recoveryPath := filepath.Join(t.TempDir(), activeSimulationFileName)
	oldPath := filepath.Join(configDir, "old.yaml")
	writeScenario(t, oldPath, sshScenario("old-sw", "NIAC_SSH_NEW_PASSWORD"))
	startSessions(t, recoveryTestDaemon(t, recoveryPath),
		api.SimulationRequest{SessionID: "old", ConfigPath: oldPath},
		api.SimulationRequest{SessionID: "new", ConfigPath: filepath.Join(configDir, "new.yaml")})
	writeScenario(t, oldPath, sshScenario("old-sw", "NIAC_EDGE_PASSWORD"))
	daemon := recoveryTestDaemon(t, recoveryPath)

	daemon.recoverActiveSimulation()

	status := daemon.GetStatus()
	if status.Recovery == nil || len(status.Recovery.Failed) != 1 ||
		status.Recovery.Failed[0].SessionID != "old" ||
		!strings.Contains(status.Recovery.Failed[0].Reason, "a new variable, such as NIAC_SSH_EDGE_PASSWORD,") ||
		!strings.Contains(status.Recovery.Failed[0].Reason, "old-sw") {
		t.Errorf("recovery = %+v, want only the old session refused, with the new name", status.Recovery)
	}
	if len(status.Sessions) != 1 || status.Sessions[0].SessionID != "new" {
		t.Errorf("sessions = %+v, want the other one running", status.Sessions)
	}
}

func startSessions(t *testing.T, daemon *Daemon, requests ...api.SimulationRequest) {
	t.Helper()
	for i, request := range requests {
		request.Interface, request.AttachmentMode = fmt.Sprintf("recovery%d", i), "direct"
		if err := daemon.StartSimulation(request); err != nil {
			t.Fatal(err)
		}
	}
}

func writeScenario(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A saved session whose scenario now holds a setting NIAC does not know is kept
// over every restart, and the reason names the file, the line and the setting.
func TestASavedSessionWithAnUnknownSettingIsKept(t *testing.T) {
	scenario := sshScenario("sw", "NIAC_SSH_NEW_PASSWORD")
	for _, pasted := range []bool{false, true} {
		t.Run(fmt.Sprintf("pasted=%t", pasted), func(t *testing.T) {
			t.Setenv(e2eDryRunEnv, "true")
			t.Setenv("NIAC_SSH_NEW_PASSWORD", "test-password")
			configDir := t.TempDir()
			t.Setenv("NIAC_CONFIGS_DIR", configDir)
			t.Setenv("NIAC_LIBRARY_ROOT", t.TempDir())
			currentPath := filepath.Join(configDir, "new.yaml")
			writeScenario(t, currentPath, scenario)
			oldPath := filepath.Join(configDir, "old.yaml")
			old := api.SimulationRequest{SessionID: "old", ConfigPath: oldPath}
			if pasted {
				old = api.SimulationRequest{SessionID: "old", ConfigData: scenario}
			} else {
				writeScenario(t, oldPath, scenario)
			}

			recoveryPath := filepath.Join(t.TempDir(), activeSimulationFileName)
			startSessions(t, recoveryTestDaemon(t, recoveryPath),
				old, api.SimulationRequest{SessionID: "new", ConfigPath: currentPath})
			if pasted {
				staged, err := filepath.Glob(filepath.Join(configDir, "_running.old.*.inline.yaml"))
				if err != nil || len(staged) != 1 {
					t.Fatalf("the pasted scenario is in %v (%v), want one file", staged, err)
				}
				oldPath = staged[0]
			}
			writeScenario(t, oldPath, scenario+"    dhcp:\n      domain_name_server: 10.0.0.53\n")

			for range 2 {
				requireOldSessionKept(t, recoveryTestDaemon(t, recoveryPath), filepath.Base(oldPath))
			}
		})
	}
}

func requireOldSessionKept(t *testing.T, daemon *Daemon, file string) {
	t.Helper()
	daemon.recoverActiveSimulation()

	status := daemon.GetStatus()
	if got := failedIDs(status); !slices.Equal(got, []string{"old"}) {
		t.Fatalf("failed sessions = %v, want the old one", got)
	}
	reason := status.Recovery.Failed[0].Reason
	for _, want := range []string{file, "line 8", "domain_name_server"} {
		if !strings.Contains(reason, want) {
			t.Errorf("reason = %q, want it to name %s", reason, want)
		}
	}
	if len(status.Sessions) != 1 || status.Sessions[0].SessionID != "new" {
		t.Errorf("sessions = %+v, want the other one running", status.Sessions)
	}
}
