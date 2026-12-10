package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

// v0143Scenario is a scenario as v0.143 saved it: one DNS server, as a scalar.
const v0143Scenario = `devices:
  - name: recovery-router
    type: router
    mac: "02:00:00:00:00:01"
    ips: ["192.0.2.10"]
    dhcp:
      router: 192.0.2.10
      domain_name_server: 192.0.2.53
`

// An upgrade must leave the operator's saved scenarios startable: the library
// copy, the configs directory and the running session the recovery record
// restarts from its inline scenario file (#3422). v0.144 renamed domain_name_server and every one of them
// stopped loading.
func TestSavedV0143ScenariosStartAfterUpgrade(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	libraryRoot, configsDir, dataDir := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("NIAC_LIBRARY_ROOT", libraryRoot)
	t.Setenv("NIAC_CONFIGS_DIR", configsDir)
	recoveryPath := filepath.Join(t.TempDir(), activeSimulationFileName)

	current := strings.Replace(v0143Scenario, "domain_name_server: 192.0.2.53", "domain_name_servers: [192.0.2.53]", 1)
	first := recoveryTestDaemon(t, recoveryPath)
	if err := first.StartSimulation(api.SimulationRequest{Interface: "recovery0", ConfigData: current}); err != nil {
		t.Fatalf("StartSimulation() error = %v", err)
	}
	first.mu.Lock()
	if err := first.stopSimulationLocked(false); err != nil {
		first.mu.Unlock()
		t.Fatal(err)
	}
	first.mu.Unlock()

	// Put every saved file back the way v0.143 wrote it, the running
	// session's own inline scenario included.
	inline, err := filepath.Glob(filepath.Join(configsDir, "*.yaml"))
	if err != nil || len(inline) != 1 {
		t.Fatalf("inline scenario files = %v, %v; want the running session's one", inline, err)
	}
	networkPath := filepath.Join(libraryRoot, string(library.KindNetworks), "clinic.yaml")
	configPath := filepath.Join(configsDir, "clinic.yaml")
	for _, path := range []string{inline[0], networkPath, configPath} {
		writeScenario(t, path, v0143Scenario)
	}

	second := recoveryTestDaemon(t, recoveryPath)
	second.cfg.DataDir = dataDir
	second.migrateSavedScenarios()
	second.recoverActiveSimulation()
	if status := second.GetStatus(); !status.Running || status.Recovery == nil ||
		status.Recovery.State != recoveryStateRecovered {
		t.Fatalf("the saved running session did not restart: %#v", status)
	}
	if err = second.StopSimulation(""); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{networkPath, configPath} {
		if err = second.StartSimulation(api.SimulationRequest{Interface: "recovery1", ConfigPath: path}); err != nil {
			t.Fatalf("saved scenario %s does not start: %v", path, err)
		}
		if err = second.StopSimulation(""); err != nil {
			t.Fatal(err)
		}
	}

	assertOneMigrationBackup(t, dataDir, networkPath, configPath, inline[0])

	// A second start finds nothing left to migrate and backs up nothing.
	second.migrateSavedScenarios()
	if again, _ := filepath.Glob(filepath.Join(dataDir, "migration-backup", "*")); len(again) != 1 {
		t.Fatalf("a second migration wrote another backup: %v", again)
	}
}

func assertOneMigrationBackup(t *testing.T, dataDir string, paths ...string) {
	t.Helper()
	backups, err := filepath.Glob(filepath.Join(dataDir, "migration-backup", "*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups = %v, %v; want one migration run", backups, err)
	}
	for _, path := range paths {
		if _, statErr := os.Stat(filepath.Join(backups[0], path)); statErr != nil {
			t.Errorf("no backup of %s: %v", path, statErr)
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

// A saved running session whose scenario the migration cannot rewrite still
// fails to restart, and the card says why and what to do: the file is the
// earlier release's, and the operator has to bring it to the schema.
func TestUnmigratableSavedSessionExplainsItself(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	configsDir := t.TempDir()
	t.Setenv("NIAC_LIBRARY_ROOT", t.TempDir())
	t.Setenv("NIAC_CONFIGS_DIR", configsDir)
	recoveryPath := filepath.Join(t.TempDir(), activeSimulationFileName)

	first := recoveryTestDaemon(t, recoveryPath)
	if err := first.StartSimulation(
		api.SimulationRequest{Interface: "recovery0", ConfigData: validRecoveryConfig},
	); err != nil {
		t.Fatal(err)
	}
	first.mu.Lock()
	if err := first.stopSimulationLocked(false); err != nil {
		first.mu.Unlock()
		t.Fatal(err)
	}
	first.mu.Unlock()
	inline, err := filepath.Glob(filepath.Join(configsDir, "*.yaml"))
	if err != nil || len(inline) != 1 {
		t.Fatalf("inline scenario files = %v, %v", inline, err)
	}
	writeScenario(t, inline[0], validRecoveryConfig+"    dhcp:\n      domain_name_server:\n        nested: map\n")

	second := recoveryTestDaemon(t, recoveryPath)
	second.cfg.DataDir = t.TempDir()
	second.migrateSavedScenarios()
	second.recoverActiveSimulation()
	status := second.GetStatus()
	if status.Recovery == nil || len(status.Recovery.Failed) != 1 ||
		!strings.Contains(status.Recovery.Failed[0].Reason, "could not migrate this saved scenario") {
		t.Fatalf("recovery = %+v; want the session failed with the migration hint", status.Recovery)
	}
}
