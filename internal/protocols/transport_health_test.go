package protocols

import (
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

var errLinkGone = errors.New("failed to read packet data on en10: device not configured")

// flakyTransport fails every read and write while broken is set, and idles
// like a quiet link otherwise.
type flakyTransport struct{ broken atomic.Bool }

func (f *flakyTransport) ReadPacket([]byte) ([]byte, error) {
	time.Sleep(time.Millisecond)
	if f.broken.Load() {
		return nil, errLinkGone
	}
	return nil, nil
}

func (f *flakyTransport) SendPacket([]byte) error {
	if f.broken.Load() {
		return errLinkGone
	}
	return nil
}
func (*flakyTransport) SetFilter(string) error { return nil }
func (*flakyTransport) Filter() string         { return "" }

// A host interface that stops carrying frames is reported, not just counted:
// the 2026-12-09 en10 session sat at 29 frames received while the Simulation
// page called it running and the log said nothing.
func TestTransportFailureIsReportedAndClearsOnRecovery(t *testing.T) {
	transport := &flakyTransport{}
	stack := NewStackWithTransport(transport, &config.Config{}, logging.NewDebugConfig(0))
	buffer := make([]byte, stackReceiveBufferSize)

	stack.receiveAndQueuePacket(buffer)
	if got := stack.TransportFailure(); got != "" {
		t.Fatalf("a quiet link reported %q", got)
	}

	transport.broken.Store(true)
	stack.receiveAndQueuePacket(buffer)
	got := stack.TransportFailure()
	if !strings.Contains(got, "packet receive is failing") || !strings.Contains(got, "device not configured") {
		t.Fatalf("TransportFailure() = %q, want the receive failure and its cause", got)
	}

	// A quiet link is not proof of recovery; only a delivered frame is.
	transport.broken.Store(false)
	stack.receiveAndQueuePacket(buffer)
	if stack.TransportFailure() == "" {
		t.Fatal("a read timeout cleared the failure")
	}
	stack.capture = &frameTransport{frame: arpRequestFrame(clientMAC()).Buffer}
	stack.receiveAndQueuePacket(buffer)
	if after := stack.TransportFailure(); after != "" {
		t.Errorf("TransportFailure() after a frame arrived = %q, want none", after)
	}
}

// frameTransport delivers one frame on every read.
type frameTransport struct{ frame []byte }

func (f *frameTransport) ReadPacket([]byte) ([]byte, error) { return f.frame, nil }
func (*frameTransport) SendPacket([]byte) error             { return nil }
func (*frameTransport) SetFilter(string) error              { return nil }
func (*frameTransport) Filter() string                      { return "" }

// Every fabric drop is counted under the reason it was traced with, so the
// Drops total on the Simulation page can be read.
func TestFabricDropsAreCountedByReason(t *testing.T) {
	stats := &Statistics{}
	stats.mu.Lock()
	stats.fabricDropLocked(fabricRejectionDiscoveryScope)
	stats.fabricDropLocked(fabricRejectionDiscoveryScope)
	stats.fabricDropLocked(fabricRejectionEgress)
	stats.mu.Unlock()

	if stats.FabricDrops != 3 {
		t.Errorf("FabricDrops = %d, want 3", stats.FabricDrops)
	}
	want := map[string]uint64{fabricRejectionDiscoveryScope: 2, fabricRejectionEgress: 1}
	for reason, count := range want {
		if got := stats.FabricDropReasons[reason]; got != count {
			t.Errorf("FabricDropReasons[%s] = %d, want %d", reason, got, count)
		}
	}
	if len(stats.FabricDropReasons) != len(want) {
		t.Errorf("FabricDropReasons = %v, want only %v", stats.FabricDropReasons, want)
	}
}

// The send side reports a failing write the same way, and a later successful
// write clears it.
func TestTransmitFailureIsReported(t *testing.T) {
	transport := &flakyTransport{}
	transport.broken.Store(true)
	cfg := &config.Config{Devices: []config.Device{{
		Name: "sw1", Type: "switch", MACAddress: deviceMAC(),
		IPAddresses: []net.IP{net.ParseIP(testGatewayI)},
	}}}
	stack := NewStackWithTransport(transport, cfg, logging.NewDebugConfig(0))
	pkt := arpRequestFrame(clientMAC())

	stack.sendPacket(pkt)
	if got := stack.TransportFailure(); !strings.Contains(got, "packet transmit is failing") {
		t.Fatalf("TransportFailure() = %q, want the transmit failure", got)
	}
	transport.broken.Store(false)
	stack.sendPacket(arpRequestFrame(clientMAC()))
	if got := stack.TransportFailure(); got != "" {
		t.Errorf("TransportFailure() after a successful send = %q, want none", got)
	}
}
