// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// reraisedBy names the daemon in an install request it raises again once the
// simulation that held the update back has stopped.
const reraisedBy = "niac (after the simulation stopped)"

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

// reraiseUpdateRequest rewrites a request that waited for the last
// simulation to stop, so the root-owned trigger that watches the file runs
// it now. The verb leaves a request in place while a simulation runs; the
// rewrite keeps its action, so a waiting rollback stays a rollback.
func (d *Daemon) reraiseUpdateRequest() {
	if d.runLock == nil {
		return
	}
	req, pending, err := update.PendingRequest(d.cfg.DataDir)
	if err != nil {
		logging.Warningf("read the waiting update request: %v", err)
		return
	}
	if !pending {
		return
	}
	req.RequestedAt, req.By = time.Now().UTC(), reraisedBy
	if err = update.SaveRequest(d.cfg.DataDir, req); err != nil {
		logging.Warningf("raise the waiting update request again: %v", err)
		return
	}
	slog.Info("the simulation stopped; the waiting update request runs now",
		"event", "update.requested", "user", reraisedBy, "action", string(req.Action))
	if err = updatepolicy.StartTrigger(context.Background()); err != nil {
		logging.Warningf("start the update trigger; its daily run takes the request: %v", err)
	}
}
