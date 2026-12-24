// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"errors"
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

// TestStoppingTheLastSimulationRaisesAWaitingRequest: a request made while a
// simulation ran is left queued by the verb; the daemon rewrites it when the
// last simulation stops, which fires the trigger watching the file. The
// rewrite keeps the action: a waiting rollback must not become an install.
func TestStoppingTheLastSimulationRaisesAWaitingRequest(t *testing.T) {
	for _, action := range []update.Action{update.ActionInstall, update.ActionRollback} {
		t.Run(string(action), func(t *testing.T) {
			d, dataDir := runLockDaemon(t)
			if err := d.StartSimulation(trunkSessionRequest("hospital", 200)); err != nil {
				t.Fatal(err)
			}
			asked := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
			if err := update.SaveRequest(
				dataDir,
				update.Request{
					Action:      action,
					Version:     "0.1.0",
					Trigger:     update.TriggerRequest,
					RequestedAt: asked,
					By:          "admin",
				},
			); err != nil {
				t.Fatal(err)
			}
			if err := d.StopSimulation("hospital"); err != nil {
				t.Fatal(err)
			}
			req, ok, err := update.TakeRequest(dataDir)
			if err != nil || !ok || !req.RequestedAt.After(asked) || req.By != reraisedBy || req.Action != action ||
				req.Version != "0.1.0" {
				t.Fatalf("request after the stop = %+v %v %v, want a fresh %s from the daemon", req, ok, err, action)
			}
		})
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
	d.mu.Lock()
	err := d.stopSimulationLocked(false)
	d.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	req, _, err := update.TakeRequest(dataDir)
	if err != nil || !req.RequestedAt.Equal(asked) {
		t.Fatalf("request = %+v (%v), want the original left alone", req, err)
	}
}
