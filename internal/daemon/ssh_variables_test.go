package daemon

import (
	"fmt"
	"path/filepath"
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

// An upgraded data directory holds scenarios that name their SSH variable as
// earlier releases allowed. The daemon says what to change and runs the rest.
func TestUpgradedScenariosWithAnOldSSHVariable(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	t.Setenv("NIAC_SSH_NEW_PASSWORD", "test-password")
	t.Setenv("NIAC_EDGE_PASSWORD", "test-password")
	configDir := t.TempDir()
	t.Setenv("NIAC_CONFIGS_DIR", configDir)
	libraryRoot := t.TempDir()
	t.Setenv("NIAC_LIBRARY_ROOT", libraryRoot)
	networks := filepath.Join(libraryRoot, "networks")
	for path, content := range map[string]string{
		filepath.Join(networks, "library-old.yaml"): sshScenario("lib-sw", "NIAC_EDGE_PASSWORD"),
		filepath.Join(networks, "library-new.yaml"): sshScenario("lib-sw", "NIAC_SSH_NEW_PASSWORD"),
		filepath.Join(configDir, "old.yaml"):        sshScenario("old-sw", "NIAC_EDGE_PASSWORD"),
		filepath.Join(configDir, "new.yaml"):        sshScenario("new-sw", "NIAC_SSH_NEW_PASSWORD"),
	} {
		writeScenario(t, path, content)
	}
	const rename = "a new variable, such as NIAC_SSH_EDGE_PASSWORD,"
	for root, want := range map[string]string{libraryRoot: "library-old.yaml", configDir: "old.yaml"} {
		findings := sshVariableFindings(root)
		if len(findings) != 1 {
			t.Errorf("findings under %s = %v, want one", root, findings)
		}
		for path, finding := range findings {
			if filepath.Base(path) != want || !strings.Contains(finding, rename) ||
				!strings.Contains(finding, "NIAC_EDGE_PASSWORD") {
				t.Errorf("finding %s: %s", path, finding)
			}
		}
	}

	recoveryPath := filepath.Join(t.TempDir(), activeSimulationFileName)
	oldPath := filepath.Join(configDir, "old.yaml")
	writeScenario(t, oldPath, sshScenario("old-sw", "NIAC_SSH_NEW_PASSWORD"))
	before := recoveryTestDaemon(t, recoveryPath)
	for i, name := range []string{"old", "new"} {
		if err := before.StartSimulation(api.SimulationRequest{
			SessionID: name, Interface: fmt.Sprintf("recovery%d", i), AttachmentMode: "direct",
			ConfigPath: filepath.Join(configDir, name+".yaml"),
		}); err != nil {
			t.Fatal(err)
		}
	}
	// What the earlier release accepted.
	writeScenario(t, oldPath, sshScenario("old-sw", "NIAC_EDGE_PASSWORD"))
	daemon := recoveryTestDaemon(t, recoveryPath)

	daemon.recoverActiveSimulation()

	status := daemon.GetStatus()
	if status.Recovery == nil || len(status.Recovery.Failed) != 1 ||
		status.Recovery.Failed[0].SessionID != "old" ||
		!strings.Contains(status.Recovery.Failed[0].Reason, rename) ||
		!strings.Contains(status.Recovery.Failed[0].Reason, "old-sw") {
		t.Errorf("recovery = %+v, want only the old session refused, with the new name", status.Recovery)
	}
	if len(status.Sessions) != 1 || status.Sessions[0].SessionID != "new" {
		t.Errorf("sessions = %+v, want the other one running", status.Sessions)
	}
}
