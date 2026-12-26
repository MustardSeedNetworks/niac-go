// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"context"
	"errors"
	"fmt"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// ErrStillStopping reports a shutdown whose time ran out while a session was
// still starting or stopping. That work goes on, so nothing in this process may
// open the same data directory again.
var ErrStillStopping = errors.New("a simulation did not stop in time")

// errStopping refuses a start in a daemon that is shutting down.
var errStopping = apierr.New(apierr.Unavailable,
	"NIAC is stopping, so nothing new can start.",
	"Try again once NIAC is running again.")

// Shutdown shuts the daemon down and returns by the end of ctx, however long the
// disk takes to save the sessions.
func (d *Daemon) Shutdown(ctx context.Context) error {
	// Before waiting for d.changes: a start that waits for it as well must be
	// refused, whichever of the two gets it first.
	d.stopping.Store(true)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		d.stopAllSimulations()
	}()
	var stopErr error
	select {
	case <-stopped:
	case <-ctx.Done():
		stopErr = fmt.Errorf("%w: %w", ErrStillStopping, ctx.Err())
	}

	// Stop standalone capture if running. StopCapture is idempotent so
	// the no-capture case is a fast nil return.
	if captureErr := d.StopCapture(); captureErr != nil {
		logging.Errorf("Error stopping standalone capture: %v", captureErr)
	}

	d.stopAttachmentPolicyWatch(ctx)

	// A request that outlives ctx is reported, but must not keep the storage
	// below from closing.
	shutdownErr := stopErr
	if d.apiServer != nil {
		if err := d.apiServer.Shutdown(ctx); err != nil {
			shutdownErr = errors.Join(stopErr, fmt.Errorf("shutdown API server: %w", err))
		}
	}

	if stopErr != nil {
		// The session that is still stopping has a run to add to the history.
		go func() {
			<-stopped
			d.closeStorage()
		}()
		return shutdownErr
	}
	d.closeStorage()
	return shutdownErr
}

// stopAllSimulations stops every session and keeps them saved, so they come
// back after a restart of the process or the host.
func (d *Daemon) stopAllSimulations() {
	d.changes.Lock()
	defer d.changes.Unlock()
	for sim := d.sessions.first(); sim != nil; sim = d.sessions.first() {
		if err := d.stopSimulationLocked(sim, false); err != nil {
			logging.Errorf("Error stopping simulation: %v", err)
			return
		}
	}
}

func (d *Daemon) closeStorage() {
	if d.storage == nil {
		return
	}
	if err := d.storage.Close(); err != nil {
		logging.Errorf("Error closing storage: %v", err)
	}
}

// RequestRestart asks the process that runs this daemon to restart it: shut
// down gracefully (running simulations are saved and come back after the
// start), then start again. On macOS and Linux the process re-executes itself
// in place, so the service manager sees no restart; the Windows service runs
// the daemon again inside the service. A second request while one is pending
// is the same request.
func (d *Daemon) RequestRestart() {
	select {
	case d.restart <- struct{}{}:
	default:
	}
}

// RestartRequested delivers a value when an administrator asked for a
// restart; the process loop that started the daemon waits on it.
func (d *Daemon) RestartRequested() <-chan struct{} { return d.restart }

// ServeFailed delivers the error that stopped the API listener while the
// daemon ran. The process loop waits on it beside its stop signals, so a daemon
// that can no longer be reached ends and its service manager starts it again.
func (d *Daemon) ServeFailed() <-chan error {
	if d.apiServer == nil {
		return nil
	}
	return d.apiServer.ServeFailed()
}
