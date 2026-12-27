package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// A start that arrives while the saved sessions are coming back is refused like
// one that arrives afterwards. It used to take the place of a saved session,
// whose record and faults were lost.
func TestStartDuringRecoveryDoesNotReplaceASavedSession(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	t.Setenv("NIAC_CONFIGS_DIR", t.TempDir())
	recoveryPath := filepath.Join(t.TempDir(), activeSimulationFileName)
	first := recoveryTestDaemon(t, recoveryPath)
	for id, host := range map[string]string{"a": "recovery0", "b": "recovery1", "c": "en16"} {
		request := api.SimulationRequest{SessionID: id, Interface: host, ConfigData: validRecoveryConfig}
		if err := first.StartSimulation(request); err != nil {
			t.Fatal(err)
		}
	}
	first.stopAllSimulations()

	second, err := NewDaemon(Config{
		ListenAddr: "127.0.0.1:0", DataDir: t.TempDir(), CertDir: t.TempDir(), Token: "test-token-123",
		StoragePath: "disabled", RecoveryPath: recoveryPath,
		AttachmentPolicies: directPolicies("recovery0", "recovery1", "en16"),
	})
	if err != nil {
		t.Fatal(err)
	}
	refusal := make(chan error, 1)
	start := second.startSimulation
	second.startSimulation = func(
		host string, cfg *config.Config, topology *fabric.Topology, dryRun bool, debugLevel int,
		restore restoreRuntimeState,
	) (simulationResources, error) {
		if host == "recovery0" {
			if recovery := second.GetStatus().Recovery; recovery == nil || recovery.State != api.RecoveryStarting {
				t.Errorf("status while the first session starts = %+v, want %q", recovery, api.RecoveryStarting)
			}
			go func() {
				refusal <- second.StartSimulation(api.SimulationRequest{
					SessionID: "c", Interface: "en16", ConfigData: validRecoveryConfig,
				})
			}()
			time.Sleep(20 * time.Millisecond) // let it reach the lock
		}
		return start(host, cfg, topology, dryRun, debugLevel, restore)
	}
	if err = second.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.Shutdown(context.WithoutCancel(t.Context())) })

	if err = <-refusal; !errors.Is(err, api.ErrSimulationSessionConflict) {
		t.Errorf("start during recovery = %v, want ErrSimulationSessionConflict", err)
	}
	status := second.GetStatus()
	if status.Recovery == nil || status.Recovery.State != recoveryStateRecovered || len(status.Sessions) != 3 {
		t.Errorf("status after recovery = %+v, want the three saved sessions", status.Recovery)
	}
}

// A shutdown that arrives while the saved sessions are coming back starts no
// further one and loses none: the next start brings all of them back.
func TestShutdownDuringRecoveryKeepsTheSavedSessions(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "true")
	t.Setenv("NIAC_CONFIGS_DIR", t.TempDir())
	recoveryPath := filepath.Join(t.TempDir(), activeSimulationFileName)
	first := recoveryTestDaemon(t, recoveryPath)
	hosts := map[string]string{"a": "recovery0", "b": "recovery1", "c": "en16"}
	for id, host := range hosts {
		request := api.SimulationRequest{SessionID: id, Interface: host, ConfigData: validRecoveryConfig}
		if err := first.StartSimulation(request); err != nil {
			t.Fatal(err)
		}
	}
	first.stopAllSimulations()

	second := recoveryTestDaemon(t, recoveryPath)
	shutdown := make(chan error, 1)
	started := 0
	start := second.startSimulation
	second.startSimulation = func(
		host string, cfg *config.Config, topology *fabric.Topology, dryRun bool, debugLevel int,
		restore restoreRuntimeState,
	) (simulationResources, error) {
		started++
		go func() { shutdown <- second.Shutdown(context.WithoutCancel(t.Context())) }()
		for !second.stopping.Load() {
			time.Sleep(time.Millisecond)
		}
		return start(host, cfg, topology, dryRun, debugLevel, restore)
	}
	second.recoverActiveSimulation()
	if err := <-shutdown; err != nil {
		t.Fatal(err)
	}
	if started != 1 {
		t.Errorf("%d sessions were started, want 1", started)
	}
	if running := second.GetStatus().Sessions; len(running) != 0 {
		t.Errorf("sessions after the shutdown = %+v, want none", running)
	}

	third := recoveryTestDaemon(t, recoveryPath)
	third.recoverActiveSimulation()
	t.Cleanup(third.stopAllSimulations)
	for id := range hosts {
		if third.sessions.get(id) == nil {
			t.Errorf("session %q did not come back at the next start", id)
		}
	}
}
