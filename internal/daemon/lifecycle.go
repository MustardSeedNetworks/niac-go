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

	// Shutdown API server
	if d.apiServer != nil {
		shutdownErr := d.apiServer.Shutdown(ctx)
		if shutdownErr != nil {
			return fmt.Errorf("shutdown API server: %w", shutdownErr)
		}
	}

	// Close storage
	if d.storage != nil {
		closeErr := d.storage.Close()
		if closeErr != nil {
			logging.Errorf("Error closing storage: %v", closeErr)
		}
	}

	return nil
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
