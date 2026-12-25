package daemon

import (
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/signon"
)

// faultingTransport idles until armed, then panics on every read.
type faultingTransport struct{ armed atomic.Bool }

func (f *faultingTransport) ReadPacket([]byte) ([]byte, error) {
	if f.armed.Load() {
		panic("malformed frame")
	}
	time.Sleep(time.Millisecond)
	return nil, nil
}

// deadLinkTransport fails every read once broken, the way a capture handle
// does when the interface it was opened on goes away.
type deadLinkTransport struct{ broken atomic.Bool }

func (f *deadLinkTransport) ReadPacket([]byte) ([]byte, error) {
	time.Sleep(time.Millisecond)
	if f.broken.Load() {
		return nil, errors.New("failed to read packet data on en10: device not configured")
	}
	return nil, nil
}
func (*deadLinkTransport) SendPacket([]byte) error { return nil }
func (*deadLinkTransport) SetFilter(string) error  { return nil }
func (*deadLinkTransport) Filter() string          { return "" }

// A session whose host interface stops carrying frames is degraded with the
// reason, not reported as healthy while every frame is lost.
func TestSessionWithAFailingHostInterfaceIsDegraded(t *testing.T) {
	transport := &deadLinkTransport{}
	stack := protocols.NewStackWithTransport(transport, &config.Config{}, logging.NewDebugConfig(0))
	if err := stack.Start(); err != nil {
		t.Fatalf("Start() = %v", err)
	}
	defer stack.Stop()
	d := &Daemon{}
	sim := &Simulation{SessionID: "s1", stack: stack, cfg: &config.Config{}, StartedAt: time.Now()}

	if status := d.simulationStatusLocked(sim, true); status.Degraded {
		t.Fatalf("healthy session reported degraded: %q", status.DegradedReason)
	}
	transport.broken.Store(true)
	deadline := time.Now().Add(5 * time.Second)
	for stack.TransportFailure() == "" {
		if time.Now().After(deadline) {
			t.Fatal("the failing reads were never reported")
		}
		time.Sleep(5 * time.Millisecond)
	}
	status := d.simulationStatusLocked(sim, true)
	if !status.Degraded || !strings.Contains(status.DegradedReason, "device not configured") {
		t.Errorf("status = degraded %v reason %q, want degraded with the read failure",
			status.Degraded, status.DegradedReason)
	}
}

// A session with an access point that is on the air and answers nobody is
// degraded and says which one.
func TestSessionWithADeafAccessPointIsDegraded(t *testing.T) {
	stack := protocols.NewStackWithTransport(&deadLinkTransport{}, &config.Config{}, logging.NewDebugConfig(0))
	d := &Daemon{}
	sim := &Simulation{SessionID: "s1", stack: stack, cfg: &config.Config{}, StartedAt: time.Now()}
	closed := []string{}
	sim.radios.desk = signon.Open(stack, nil, []signon.Post{
		{Device: "ap-7", Interface: "Dot11Radio0", Radio: fakeRadio{host: "wlan0", closed: &closed}},
	})
	defer sim.radios.stop()

	var status api.SimulationStatus
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if status = d.simulationStatusLocked(sim, true); status.Degraded {
			break
		}
	}
	if !status.Degraded || !strings.Contains(status.DegradedReason, "ap-7") {
		t.Errorf("status = degraded %v reason %q, want degraded naming ap-7", status.Degraded, status.DegradedReason)
	}
}

func (*faultingTransport) SendPacket([]byte) error { return nil }
func (*faultingTransport) SetFilter(string) error  { return nil }
func (*faultingTransport) Filter() string          { return "" }

func TestSessionWithFailedStackWorkersIsDegraded(t *testing.T) {
	cfg := &config.Config{Devices: []config.Device{{
		Name: "sw1", Type: "switch",
		MACAddress:  net.HardwareAddr{0x00, 0x11, 0x22, 0x33, 0x44, 0x55},
		IPAddresses: []net.IP{net.ParseIP("10.0.0.1")},
	}}}
	transport := &faultingTransport{}
	stack := protocols.NewStackWithTransport(transport, cfg, logging.NewDebugConfig(0))
	if err := stack.Start(); err != nil {
		t.Fatalf("Start() = %v", err)
	}
	defer stack.Stop()
	d := &Daemon{}
	sim := &Simulation{SessionID: "s1", stack: stack, cfg: cfg, StartedAt: time.Now()}

	if status := d.simulationStatusLocked(sim, true); status.Degraded {
		t.Fatalf("healthy session reported degraded: %q", status.DegradedReason)
	}

	// Armed after Start returns: roots v0.7.4 does not survive a worker
	// failing while the supervisor is still launching (roots#164).
	transport.armed.Store(true)
	deadline := time.Now().Add(5 * time.Second)
	for stack.WorkerFailure() == "" {
		if time.Now().After(deadline) {
			t.Fatal("stack workers never failed")
		}
		time.Sleep(5 * time.Millisecond)
	}

	status := d.simulationStatusLocked(sim, true)
	if !status.Degraded || !strings.Contains(status.DegradedReason, "stack-receive") {
		t.Errorf("status = degraded %v reason %q, want degraded naming the receive worker",
			status.Degraded, status.DegradedReason)
	}
	if !status.Running {
		t.Error("status.Running = false, want the session still listed as running")
	}
}
