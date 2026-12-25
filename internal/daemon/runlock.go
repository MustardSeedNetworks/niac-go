// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// errUpdateInstalling refuses a start while `niac update` holds the run lock:
// the binary under the simulation is being replaced.
var errUpdateInstalling = apierr.New(apierr.Conflict,
	"An update of NIAC is installing, so no simulation can start.",
	"Start the simulation once the update finishes; Settings > About shows its outcome.")

// holdRunLock takes one hold on the run lock for a starting simulation. The
// update verb refuses while any hold is out, so an update never replaces the
// binary under a running simulation (ADR 0012).
func (d *Daemon) holdRunLock() (func(), error) {
	if d.runLock == nil {
		return func() {}, nil
	}
	release, err := d.runLock.Acquire()
	if errors.Is(err, update.ErrRunLockHeld) {
		return nil, errUpdateInstalling
	}
	if err != nil {
		return nil, fmt.Errorf("take the run lock: %w", err)
	}
	return release, nil
}

// reraiseUpdateRequest raises an install that waited for the last simulation to
// stop, so the root-owned trigger that watches the file runs it now. The verb
// leaves it in place while a simulation runs. A rollback never waits: roots drops
// it and records that for Settings.
func (d *Daemon) reraiseUpdateRequest() {
	if d.runLock == nil {
		return
	}
	req, raised, err := update.RaiseRequest(d.cfg.DataDir, d.cfg.Version)
	if errors.Is(err, update.ErrRollbackRefused) {
		slog.Warn("a rollback was refused, and does not wait", "event", "update.rollback_refused", "reason", err)
		return
	}
	if err != nil {
		logging.Warningf("raise the waiting update request again: %v", err)
		return
	}
	if !raised {
		return
	}
	slog.Info("the simulation stopped; the waiting update request runs now",
		"event", "update.requested", "user", req.By, "action", string(req.Action))
	if err = updatepolicy.StartTrigger(context.Background()); err != nil {
		logging.Warningf("start the update trigger; its daily run takes the request: %v", err)
	}
}
