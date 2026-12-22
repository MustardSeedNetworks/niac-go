// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"context"
	"fmt"

	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// Shutdown gracefully shuts down the daemon.
func (d *Daemon) Shutdown(ctx context.Context) error {
	// Preserve active launch intent across process and host restarts.
	d.mu.Lock()
	if d.sessions != nil {
		for d.sessions.len() > 0 {
			d.simulation = d.sessions.first()
			if stopErr := d.stopSimulationLocked(false); stopErr != nil {
				logging.Errorf("Error stopping simulation: %v", stopErr)
				break
			}
		}
	}
	d.mu.Unlock()

	// Stop standalone capture if running. StopCapture is idempotent so
	// the no-capture case is a fast nil return.
	if captureErr := d.StopCapture(); captureErr != nil {
		logging.Errorf("Error stopping standalone capture: %v", captureErr)
	}

	d.stopAttachmentPolicyWatch(ctx)

	// A request that outlives ctx is reported, but must not keep the storage
	// below from closing.
	var shutdownErr error
	if d.apiServer != nil {
		if err := d.apiServer.Shutdown(ctx); err != nil {
			shutdownErr = fmt.Errorf("shutdown API server: %w", err)
		}
	}

	// Close storage
	if d.storage != nil {
		closeErr := d.storage.Close()
		if closeErr != nil {
			logging.Errorf("Error closing storage: %v", closeErr)
		}
	}

	return shutdownErr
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
