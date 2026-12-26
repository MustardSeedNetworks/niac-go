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
	if err = d.startUpdater(); err != nil {
		d.withdrawUpdate(err)
	}
}

func (d *Daemon) startUpdater() error {
	if err := d.updateStarter.Check(context.Background()); err != nil {
		return err
	}
	return d.updateStarter.Start(context.Background())
}

// withdrawUpdate takes back a request whose updater does not start: it would
// install by surprise once the updater is back. Nobody waits for an answer here,
// so Settings shows it as the last attempt.
func (d *Daemon) withdrawUpdate(cause error) {
	_, withdrawn, err := update.TakeRequest(d.cfg.DataDir)
	if err == nil && !withdrawn {
		slog.Warn("the start of the updater failed, but it has the request",
			"event", "update.start_unclear", "error", cause)
		return
	}
	// The cause can hold what the system printed, which is for the log.
	reason := "The updater does not start. The service log says why."
	if down, ok := errors.AsType[*update.StarterError](cause); ok {
		reason = fmt.Sprintf("The updater does not start: %s is %s.", down.Name, down.State)
	}
	message := "the updater did not start; the request is withdrawn"
	if err != nil {
		message = "the updater did not start, and the request could not be withdrawn"
		reason += " The request could not be withdrawn, so the updater's daily run may still take it."
	}
	slog.Error(message, "event", "update.trigger_failed", "error", errors.Join(cause, err))
	status := update.Status{
		At: time.Now().UTC(), Outcome: update.OutcomeFailed, From: d.cfg.Version, Error: reason,
	}
	if err = update.SaveStatus(d.cfg.DataDir, status); err != nil {
		logging.Warningf("save the failed update attempt: %v", err)
	}
}
