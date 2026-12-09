// SPDX-License-Identifier: BUSL-1.1

package daemon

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
