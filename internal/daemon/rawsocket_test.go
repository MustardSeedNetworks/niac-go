//go:build rawsocket

// Sessions on a real interface. The CI job "Raw-socket boundary (Linux)" gives
// the test binary the rights this needs, so nothing here skips itself.

package daemon

import (
	"context"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/capture"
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

// TestRealInterfaceWithoutLinkRefusesAStartOnly: an interface that is up with no
// link refuses an operator's start, but a saved session on it is still
// restored at daemon start, so it works once the cable is plugged in.
func TestRealInterfaceWithoutLinkRefusesAStartOnly(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "")
	name := upInterfaceWithoutLink(t)

	refusal, ok := apierr.As(hostInterfaceRefusal(hostInterfaceNames, name, false, true))
	if !ok || refusal.Code != apierr.InterfaceDown {
		t.Fatalf("start on %s = %v, want interface_down", name, refusal)
	}
	if err := hostInterfaceRefusal(hostInterfaceNames, name, false, false); err != nil {
		t.Fatalf("recovery on %s = %v, want no refusal", name, err)
	}
}

func upInterfaceWithoutLink(t *testing.T) string {
	t.Helper()

	devices, err := capture.GetAllInterfaces()
	if err != nil {
		t.Fatalf("list the interfaces: %v", err)
	}
	for _, device := range devices {
		iface, lookupErr := net.InterfaceByName(device.Name)
		if lookupErr == nil && iface.Flags&net.FlagUp != 0 && iface.Flags&net.FlagRunning == 0 {
			return device.Name
		}
	}
	t.Fatal("this host has no interface that is up without a link")

	return ""
}
