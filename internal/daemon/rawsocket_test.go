//go:build rawsocket

// Sessions on a real interface. The CI job "Raw-socket boundary (Linux)" gives
// the test binary the rights this needs, so nothing here skips itself.

package daemon

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// startDaemonOnLoopback starts a daemon that may use the loopback interface, and
// gives the request for a session on it.
func startDaemonOnLoopback(t *testing.T) (*Daemon, api.SimulationRequest) {
	t.Helper()

	dir := t.TempDir()

	daemon, err := NewDaemon(Config{
		ListenAddr:  "127.0.0.1:0",
		DataDir:     t.TempDir(),
		Token:       "test-token-123",
		StoragePath: filepath.Join(dir, "test.db"),
		Version:     "test",
		AttachmentPolicies: []fabric.PhysicalAttachmentPolicy{{
			Interface: loopbackInterface(), Mode: fabric.ModeDirect,
		}},
		CertDir: filepath.Join(dir, "certs"),
	})
	if err != nil {
		t.Fatalf("create the daemon: %v", err)
	}

	err = daemon.Start()
	if err != nil {
		t.Fatalf("start the daemon: %v", err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		shutdownErr := daemon.Shutdown(ctx)
		if shutdownErr != nil {
			t.Errorf("shut the daemon down: %v", shutdownErr)
		}
	})

	return daemon, api.SimulationRequest{
		Interface: loopbackInterface(),
		ConfigData: `
devices:
  - name: test-router
    ips: [192.168.1.1]
    mac: 00:11:22:33:44:55
    type: router
`,
		AttachmentMode: fabric.ModeDirect,
	}
}

// TestRealInterfaceSessionStartsAndStops starts and stops a session on the same interface
// three times: each stop has to give the interface back.
func TestRealInterfaceSessionStartsAndStops(t *testing.T) {
	daemon, request := startDaemonOnLoopback(t)

	for cycle := range 3 {
		err := daemon.StartSimulation(request)
		if err != nil {
			t.Fatalf("cycle %d: start the session: %v", cycle, err)
		}

		status := daemon.GetStatus()
		if !status.Running || status.Interface != loopbackInterface() {
			t.Errorf("cycle %d: status after the start = %+v, want a session on %s",
				cycle, status, loopbackInterface())
		}

		err = daemon.StopSimulation("")
		if err != nil {
			t.Fatalf("cycle %d: stop the session: %v", cycle, err)
		}

		if daemon.GetStatus().Running {
			t.Errorf("cycle %d: the session still runs after the stop", cycle)
		}
	}
}
