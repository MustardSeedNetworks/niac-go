// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

func runLockDaemon(t *testing.T) (*Daemon, string) {
	t.Helper()
	t.Setenv(e2eDryRunEnv, "true")
	t.Setenv("NIAC_CONFIGS_DIR", t.TempDir())
	dataDir := t.TempDir()
	d, err := NewDaemon(Config{DataDir: dataDir, AttachmentPolicies: []fabric.PhysicalAttachmentPolicy{{
		Interface: "eth0", Mode: fabric.ModeTrunk, AllowedVLANs: []uint16{200, 201},
	}}})
	if err != nil {
		t.Fatalf("NewDaemon(): %v", err)
	}
	return d, dataDir
}

// updateCanRun reports whether `niac update` could take the run lock now, as
// the verb does: another holder on the same file, never waiting.
func updateCanRun(t *testing.T, dataDir string) bool {
	t.Helper()
	release, err := update.NewRunGuard(dataDir).Acquire()
	if errors.Is(err, update.ErrRunLockHeld) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	release()
	return true
}

// TestSimulationsHoldTheRunLock: while any simulation runs the update waits,
// and it may go once the last one stops (ADR 0012).
func TestSimulationsHoldTheRunLock(t *testing.T) {
	d, dataDir := runLockDaemon(t)
	if !updateCanRun(t, dataDir) {
		t.Fatal("an idle daemon must not hold the run lock")
	}
	if err := d.StartSimulation(trunkSessionRequest("hospital", 200)); err != nil {
		t.Fatal(err)
	}
	if err := d.StartSimulation(trunkSessionRequest("warehouse", 201)); err != nil {
		t.Fatal(err)
	}
	if updateCanRun(t, dataDir) {
		t.Fatal("a running simulation must hold the run lock")
	}
	if err := d.StopSimulation("hospital"); err != nil {
		t.Fatal(err)
	}
	if updateCanRun(t, dataDir) {
		t.Fatal("the run lock must be held while one simulation still runs")
	}
	if err := d.StopSimulation("warehouse"); err != nil {
		t.Fatal(err)
	}
	if !updateCanRun(t, dataDir) {
		t.Fatal("stopping the last simulation must release the run lock")
	}
}

// TestNoSimulationStartsDuringAnUpdate: the update verb holds the lock while
// it replaces the binary, and a start is refused rather than run on it.
func TestNoSimulationStartsDuringAnUpdate(t *testing.T) {
	d, dataDir := runLockDaemon(t)
	release, err := update.NewRunGuard(dataDir).Acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	err = d.StartSimulation(trunkSessionRequest("hospital", 200))
	if refusal, ok := errors.AsType[*apierr.Error](err); !ok || refusal.Message != errUpdateInstalling.Message {
		t.Fatalf("start during an update: %v, want the update-installing refusal", err)
	}
	if d.sessions.len() != 0 {
		t.Fatal("a refused start must leave no session")
	}
}

// starter is the updater's starter on the host, and why it takes no request.
type starter struct{ down error }

func (s starter) Check(context.Context) error { return s.down }

func (starter) Start(context.Context) error { return nil }

// askDuringARun leaves request in dataDir and then starts and stops a simulation.
func askDuringARun(t *testing.T, request update.Request, down error) string {
	t.Helper()
	d, dataDir := runLockDaemon(t)
	d.updateStarter = starter{down}
	if err := update.SaveRequest(dataDir, request); err != nil {
		t.Fatal(err)
	}
	if err := d.StartSimulation(trunkSessionRequest("hospital", 200)); err != nil {
		t.Fatal(err)
	}
	if err := d.StopSimulation("hospital"); err != nil {
		t.Fatal(err)
	}
	return dataDir
}

// TestStoppingTheLastSimulationRaisesAnInstall: an install asked for while a
// simulation ran is left queued by the verb; the daemon rewrites it when the last
// simulation stops, which fires the trigger watching the file.
func TestStoppingTheLastSimulationRaisesAnInstall(t *testing.T) {
	asked := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	dataDir := askDuringARun(t, update.Request{
		Action: update.ActionInstall, Trigger: update.TriggerRequest, RequestedAt: asked, By: "admin",
	}, nil)
	req, waits, err := update.PendingRequest(dataDir)
	raised := req.Action == update.ActionInstall && req.By == "admin" && req.RequestedAt.After(asked)
	if err != nil || !waits || !raised {
		t.Fatalf("request after the stop = %+v %v %v, want the install raised again", req, waits, err)
	}
}

// TestAnInstallNothingTakesIsWithdrawn: the updater was switched off while the
// install waited. It must not run by surprise once it is back; Settings says so.
func TestAnInstallNothingTakesIsWithdrawn(t *testing.T) {
	dataDir := askDuringARun(t, update.Request{
		Action: update.ActionInstall, Trigger: update.TriggerRequest, RequestedAt: time.Now(), By: "admin",
	}, &update.StarterError{State: update.StarterOff, Name: "niac-update.path"})
	if req, waits, err := update.PendingRequest(dataDir); err != nil || waits {
		t.Errorf("request after the stop = %+v %v, want none", req, err)
	}
	status, _, err := update.LoadStatus(dataDir)
	if err != nil || status.Outcome != update.OutcomeFailed || !strings.Contains(status.Error, "niac-update.path") {
		t.Errorf("status = %+v (%v), want a failure that names the starter", status, err)
	}
}

// TestARequestThatCannotBeWithdrawn: Settings must not say that it is gone.
func TestARequestThatCannotBeWithdrawn(t *testing.T) {
	d, dataDir := runLockDaemon(t)
	if err := os.WriteFile(filepath.Join(dataDir, update.RequestName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.withdrawUpdate(&update.StarterError{State: update.StarterOff, Name: "niac-update.path"})
	status, _, err := update.LoadStatus(dataDir)
	if err != nil || !strings.Contains(status.Error, "may still take it") {
		t.Errorf("status = %+v (%v), want the request named as still there", status, err)
	}
}

// TestAnInstallTakenAfterAll: the updater has the request already, so its own
// outcome is the one to show.
func TestAnInstallTakenAfterAll(t *testing.T) {
	d, dataDir := runLockDaemon(t)
	d.withdrawUpdate(context.DeadlineExceeded)
	if status, saved, err := update.LoadStatus(dataDir); err != nil || saved {
		t.Errorf("status = %+v (%v), want none", status, err)
	}
}

// TestARollbackDoesNotOutliveASimulation: it would discard what the simulation
// saved, so it is dropped, and Settings says so.
func TestARollbackDoesNotOutliveASimulation(t *testing.T) {
	dataDir := askDuringARun(t, update.Request{
		Action: update.ActionRollback, Trigger: update.TriggerRequest, RequestedAt: time.Now(),
		By: "admin", Version: "1.2.2",
	}, nil)
	if req, waits, err := update.PendingRequest(dataDir); err != nil || waits {
		t.Fatalf("request after the stop = %+v %v, want none", req, err)
	}
	if status, _, err := update.LoadStatus(dataDir); err != nil || status.Outcome != update.OutcomeRollbackRefused {
		t.Fatalf("status = %+v (%v), want the rollback refused", status, err)
	}
}

// TestShutdownDoesNotRaiseAWaitingInstall: a shutdown keeps its sessions for
// the next start, so an update must not slip in between.
func TestShutdownDoesNotRaiseAWaitingInstall(t *testing.T) {
	d, dataDir := runLockDaemon(t)
	if err := d.StartSimulation(trunkSessionRequest("hospital", 200)); err != nil {
		t.Fatal(err)
	}
	asked := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	if err := update.SaveRequest(
		dataDir,
		update.Request{Action: update.ActionInstall, Trigger: update.TriggerRequest, RequestedAt: asked, By: "admin"},
	); err != nil {
		t.Fatal(err)
	}
	d.changes.Lock()
	err := d.stopSimulationLocked(d.simulation, false)
	d.changes.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	req, _, err := update.TakeRequest(dataDir)
	if err != nil || !req.RequestedAt.Equal(asked) {
		t.Fatalf("request = %+v (%v), want the original left alone", req, err)
	}
}
