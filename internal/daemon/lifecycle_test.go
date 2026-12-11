// SPDX-License-Identifier: BUSL-1.1

package daemon

import "testing"

func TestRequestRestartIsOneRequestUntilTaken(t *testing.T) {
	d, err := NewDaemon(Config{})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-d.RestartRequested():
		t.Fatal("a new daemon has no restart pending")
	default:
	}
	// A second click while the first is pending must neither block the
	// handler nor queue a second restart.
	d.RequestRestart()
	d.RequestRestart()
	<-d.RestartRequested()
	select {
	case <-d.RestartRequested():
		t.Fatal("two requests made two restarts")
	default:
	}
}
