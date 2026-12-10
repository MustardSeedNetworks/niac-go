//go:build (linux || darwin) && integration

package wiretest_test

import (
	"bytes"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/gopacket/gopacket/pcap"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

const (
	reflectorWireAddr     = "10.254.200.60"
	reflectorWireClient   = "10.254.200.50"
	reflectorWireSrcPort  = 49152
	reflectorWireDstPort  = 5001
	reflectorWireTOS      = 0xB8
	reflectorWireDeadline = 2 * time.Second
)

// A device with a reflector: block bounces every probe family it knows back to
// the sender. The NetAlly signatures sit 5 bytes into the payload and are
// reflected with the ports unswapped and the ToS wiggled; each Stem test-master
// signature sits at offset 0 and is reflected as Stem's own reflector does it,
// ports swapped and ToS untouched, so a Stem tester can be pointed at a pack's
// reflector.
func TestReflectorBouncesEveryProbeSignatureOnTheWire(t *testing.T) {
	handle, packets := startReflectorWire(t, &config.ReflectorConfig{})
	client := clientMAC(t)

	stemSignatures := []string{"RFC254", "Y.1564 ", "Y.1731 ", "MEF48 ", "802Qbv", "CUSTOM "}
	for _, sig := range stemSignatures {
		t.Run("stem "+sig, func(t *testing.T) {
			payload := reflectorWirePayload(0, sig)
			reply := reflectorRoundTrip(t, handle, packets, client, payload)
			assertReflectedFrame(t, reply, client, payload, reflectorWireTOS, true)
		})
	}
	for _, sig := range []string{"PROBEOT\x00", "DATA:OT\x00"} {
		t.Run("netally "+sig, func(t *testing.T) {
			payload := reflectorWirePayload(5, sig)
			reply := reflectorRoundTrip(t, handle, packets, client, payload)
			assertReflectedFrame(t, reply, client, payload, reflectorWireTOS^0x01, false)
		})
	}
}

// startReflectorWire serves one reflector device on the simulated end and
// returns a capture of what it sends from the test end.
func startReflectorWire(t *testing.T, cfg *config.ReflectorConfig) (*pcap.Handle, chan gopacket.Packet) {
	t.Helper()
	requireWire(t)
	handle, err := pcap.OpenLive(testIface, 65536, true, 20*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(handle.Close)
	if err = handle.SetBPFFilter("udp and ether src " + reflectorMAC().String()); err != nil {
		t.Fatal(err)
	}
	startActionWireStack(t, &config.Config{Devices: []config.Device{{
		Name: "reflector", MACAddress: reflectorMAC(),
		IPAddresses:     []net.IP{net.ParseIP(reflectorWireAddr)},
		ReflectorConfig: cfg,
	}}}, nil)

	return handle, gopacket.NewPacketSource(handle, handle.LinkType()).Packets()
}

// The authored delay is a floor: a reply must never leave before it, however
// loaded the host. How far past the floor it lands is reported, not asserted,
// because a wall-clock band on a shared runner is a flake; the scheduling
// decision itself is gated by the replyQueue unit tests. The probe time is
// taken before the frame is written, so a reply cannot look later than it was.
func TestReflectorDelayIsNeverEarlyOnTheWire(t *testing.T) {
	const (
		probes    = 50
		clockSkew = 100 * time.Microsecond
	)
	for _, tc := range []struct {
		name string
		cfg  config.ReflectorConfig
		min  time.Duration
	}{
		{"fixed", config.ReflectorConfig{LatencyMs: 10}, 10 * time.Millisecond},
		{"jittered", config.ReflectorConfig{LatencyMs: 10, JitterMs: 2}, 8 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handle, packets := startReflectorWire(t, &tc.cfg)
			client := clientMAC(t)
			late := make([]time.Duration, 0, probes)
			for range probes {
				payload := reflectorWirePayload(5, "PROBEOT\x00")
				sent := time.Now()
				reply := reflectorRoundTrip(t, handle, packets, client, payload)
				elapsed := reply.Metadata().Timestamp.Sub(sent)
				if elapsed < tc.min-clockSkew {
					t.Fatalf("reply left %s after the probe, before the authored minimum %s", elapsed, tc.min)
				}
				late = append(late, elapsed-tc.min)
			}
			slices.Sort(late)
			t.Logf("%d probes, delay %s: reply past the floor p50 %s p99 %s max %s",
				probes, tc.min, late[probes/2], late[probes*99/100], late[probes-1])
		})
	}
}

func reflectorMAC() net.HardwareAddr {
	return net.HardwareAddr{2, 0, 0, 0, 0x5e, 0x01}
}

func reflectorWirePayload(offset int, sig string) []byte {
	payload := make([]byte, 32)
	copy(payload[offset:], sig)

	return payload
}

// reflectorRoundTrip sends one probe at the reflector and returns what comes
// back. A probe the reflector ignores fails here by timing out.
func reflectorRoundTrip(
	t *testing.T,
	handle *pcap.Handle,
	packets chan gopacket.Packet,
	client net.HardwareAddr,
	payload []byte,
) gopacket.Packet {
	t.Helper()
	ipv4 := &layers.IPv4{
		Version: 4, TTL: 64, TOS: reflectorWireTOS, Protocol: layers.IPProtocolUDP,
		SrcIP: net.ParseIP(reflectorWireClient), DstIP: net.ParseIP(reflectorWireAddr),
	}
	udp := &layers.UDP{SrcPort: reflectorWireSrcPort, DstPort: reflectorWireDstPort}
	if err := udp.SetNetworkLayerForChecksum(ipv4); err != nil {
		t.Fatal(err)
	}
	probe := serialize(t,
		&layers.Ethernet{SrcMAC: client, DstMAC: reflectorMAC(), EthernetType: layers.EthernetTypeIPv4},
		ipv4, udp, gopacket.Payload(payload),
	)
	if err := handle.WritePacketData(probe); err != nil {
		t.Fatalf("writing the probe: %v", err)
	}
	select {
	case reply := <-packets:
		return reply
	case <-time.After(reflectorWireDeadline):
		t.Fatalf("the reflector sent nothing back within %s for payload %q", reflectorWireDeadline, payload[:8])
	}

	return nil
}

func assertReflectedFrame(
	t *testing.T,
	reply gopacket.Packet,
	client net.HardwareAddr,
	payload []byte,
	wantTOS uint8,
	swapPorts bool,
) {
	t.Helper()
	eth, _ := reply.Layer(layers.LayerTypeEthernet).(*layers.Ethernet)
	ipv4, _ := reply.Layer(layers.LayerTypeIPv4).(*layers.IPv4)
	udp, _ := reply.Layer(layers.LayerTypeUDP).(*layers.UDP)
	if eth == nil || ipv4 == nil || udp == nil {
		t.Fatalf("reflected frame is not Ethernet/IPv4/UDP: %v", reply)
	}
	if !bytes.Equal(eth.SrcMAC, reflectorMAC()) || !bytes.Equal(eth.DstMAC, client) {
		t.Errorf("MACs src=%s dst=%s, want src=%s dst=%s", eth.SrcMAC, eth.DstMAC, reflectorMAC(), client)
	}
	if ipv4.SrcIP.String() != reflectorWireAddr || ipv4.DstIP.String() != reflectorWireClient {
		t.Errorf("IPs src=%s dst=%s, want src=%s dst=%s",
			ipv4.SrcIP, ipv4.DstIP, reflectorWireAddr, reflectorWireClient)
	}
	if ipv4.TOS != wantTOS {
		t.Errorf("ToS = %#x, want %#x", ipv4.TOS, wantTOS)
	}
	wantSrc, wantDst := layers.UDPPort(reflectorWireSrcPort), layers.UDPPort(reflectorWireDstPort)
	if swapPorts {
		wantSrc, wantDst = wantDst, wantSrc
	}
	if udp.SrcPort != wantSrc || udp.DstPort != wantDst {
		t.Errorf("ports src=%d dst=%d, want src=%d dst=%d", udp.SrcPort, udp.DstPort, wantSrc, wantDst)
	}
	if !bytes.Equal(udp.Payload, payload) {
		t.Errorf("payload = %x, want %x", udp.Payload, payload)
	}
}
