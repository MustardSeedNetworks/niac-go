package protocols

import (
	"encoding/binary"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// The observed-client table answers "who is attached to this scenario right
// now". Learning used to happen only on a DHCP ACK or an inbound discovery
// frame, so a tester with a static address that never advertises LLDP/CDP was
// invisible (AP-1b, niac attachment-pool plan D4). These tests drive real
// frames through decodePacket, which is the one funnel every received frame
// passes, rather than poking the table directly.

const (
	testClientIP = "192.0.2.50"
	testGatewayI = "192.0.2.1"
)

func clientMAC() net.HardwareAddr { return net.HardwareAddr{0x02, 0x00, 0x00, 0x00, 0x00, 0x11} }
func deviceMAC() net.HardwareAddr { return net.HardwareAddr{0x00, 0x11, 0x22, 0x33, 0x44, 0x55} }

func observedClientStack(t *testing.T) *Stack {
	t.Helper()
	cfg := &config.Config{
		Devices: []config.Device{{
			Name:        "sw1",
			Type:        "switch",
			MACAddress:  deviceMAC(),
			IPAddresses: []net.IP{net.ParseIP(testGatewayI)},
		}},
	}
	return NewStack(nil, cfg, logging.NewDebugConfig(0))
}

func arpRequestFrame(src net.HardwareAddr) *Packet {
	frame := make([]byte, etherHeaderSize+28)
	copy(frame[0:6], net.HardwareAddr{0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
	copy(frame[6:12], src)
	frame[12], frame[13] = 0x08, 0x06 // ARP
	arp := frame[etherHeaderSize:]
	arp[0], arp[1] = 0x00, 0x01 // Ethernet
	arp[2], arp[3] = 0x08, 0x00 // IPv4
	arp[4], arp[5] = arpHWAddressSize, arpProtAddressSize
	arp[6], arp[7] = 0x00, 0x01 // request
	copy(arp[8:14], src)
	copy(arp[14:18], net.ParseIP(testClientIP).To4())
	copy(arp[24:28], net.ParseIP(testGatewayI).To4())

	pkt, _ := ParsePacket(frame, 1)
	return pkt
}

func ipv4Frame(src, dst net.HardwareAddr, srcIP, dstIP string) *Packet {
	frame := make([]byte, etherHeaderSize+20)
	copy(frame[0:6], dst)
	copy(frame[6:12], src)
	frame[12], frame[13] = 0x08, 0x00 // IPv4
	ip := frame[etherHeaderSize:]
	ip[0] = 0x45
	ip[9] = 1 // ICMP
	copy(ip[12:16], net.ParseIP(srcIP).To4())
	copy(ip[16:20], net.ParseIP(dstIP).To4())

	pkt, _ := ParsePacket(frame, 2)
	return pkt
}

func TestObservedClientsRecordAnARPOnlyClient(t *testing.T) {
	stack := observedClientStack(t)
	stack.decodePacket(arpRequestFrame(clientMAC()))

	clients := stack.GetObservedClients()
	if len(clients) != 1 {
		t.Fatalf("GetObservedClients() = %d entries, want 1", len(clients))
	}
	if clients[0].MAC != clientMAC().String() {
		t.Errorf("MAC = %q, want %q", clients[0].MAC, clientMAC().String())
	}
	if clients[0].IP != testClientIP {
		t.Errorf("IP = %q, want %q", clients[0].IP, testClientIP)
	}
	if clients[0].Frames != 1 {
		t.Errorf("Frames = %d, want 1", clients[0].Frames)
	}
}

func TestObservedClientsRecordAStaticIPClientThatNeverDHCPs(t *testing.T) {
	stack := observedClientStack(t)
	stack.decodePacket(ipv4Frame(clientMAC(), deviceMAC(), testClientIP, testGatewayI))

	clients := stack.GetObservedClients()
	if len(clients) != 1 {
		t.Fatalf("GetObservedClients() = %d entries, want 1", len(clients))
	}
	if clients[0].IP != testClientIP {
		t.Errorf("IP = %q, want %q", clients[0].IP, testClientIP)
	}
}

func TestObservedClientsIgnoreTheSimulationsOwnDevices(t *testing.T) {
	stack := observedClientStack(t)
	// libpcap on Linux reports the sim's own outbound frames on the same
	// handle, so without this filter the table fills with the scenario itself.
	stack.decodePacket(ipv4Frame(deviceMAC(), clientMAC(), testGatewayI, testClientIP))

	if clients := stack.GetObservedClients(); len(clients) != 0 {
		t.Fatalf("GetObservedClients() = %+v, want no entries", clients)
	}
}

func TestObservedClientsIgnoreGroupAndZeroSourceMACs(t *testing.T) {
	stack := observedClientStack(t)
	multicast := net.HardwareAddr{0x01, 0x00, 0x5e, 0x00, 0x00, 0x01}
	stack.decodePacket(ipv4Frame(multicast, deviceMAC(), testClientIP, testGatewayI))
	stack.decodePacket(ipv4Frame(net.HardwareAddr{0, 0, 0, 0, 0, 0}, deviceMAC(), testClientIP, testGatewayI))

	if clients := stack.GetObservedClients(); len(clients) != 0 {
		t.Fatalf("GetObservedClients() = %+v, want no entries", clients)
	}
}

func TestObservedClientsLeaveTheIPEmptyUntilTheClientClaimsOne(t *testing.T) {
	stack := observedClientStack(t)
	// A DHCP DISCOVER sources 0.0.0.0: the client is attached but has no
	// address yet, and recording 0.0.0.0 would read as one.
	stack.decodePacket(ipv4Frame(clientMAC(), deviceMAC(), "0.0.0.0", "255.255.255.255"))

	clients := stack.GetObservedClients()
	if len(clients) != 1 {
		t.Fatalf("GetObservedClients() = %d entries, want 1", len(clients))
	}
	if clients[0].IP != "" {
		t.Errorf("IP = %q, want empty", clients[0].IP)
	}

	stack.decodePacket(arpRequestFrame(clientMAC()))
	clients = stack.GetObservedClients()
	if len(clients) != 1 {
		t.Fatalf("after the lease, GetObservedClients() = %d entries, want 1", len(clients))
	}
	if clients[0].IP != testClientIP {
		t.Errorf("IP = %q, want %q", clients[0].IP, testClientIP)
	}
	if clients[0].Frames != 2 {
		t.Errorf("Frames = %d, want 2", clients[0].Frames)
	}
}

func TestObservedClientsAgeOut(t *testing.T) {
	stack := observedClientStack(t)
	base := time.Date(2026, 9, 17, 12, 0, 0, 0, time.UTC)
	now := base
	stack.observedClients.now = func() time.Time { return now }

	stack.decodePacket(arpRequestFrame(clientMAC()))

	now = base.Add(observedClientTTL - time.Second)
	stack.observedClients.cleanupExpired()
	if len(stack.GetObservedClients()) != 1 {
		t.Fatal("entry aged out before its TTL elapsed")
	}

	now = base.Add(observedClientTTL + time.Second)
	stack.observedClients.cleanupExpired()
	if clients := stack.GetObservedClients(); len(clients) != 0 {
		t.Fatalf("GetObservedClients() = %+v after the TTL elapsed, want no entries", clients)
	}
}

// idleTransport stands in for the capture handle a running session owns. It
// reads nothing -- each read times out, as a quiet link's does -- so the
// receive thread makes no progress and Stop is the only thing that ends it.
type idleTransport struct{}

func (idleTransport) ReadPacket([]byte) ([]byte, error) {
	time.Sleep(time.Millisecond)
	return nil, nil
}
func (idleTransport) SendPacket([]byte) error { return nil }
func (idleTransport) SetFilter(string) error  { return nil }
func (idleTransport) Filter() string          { return "" }

func TestObservedClientsAreClearedWhenTheSessionStops(t *testing.T) {
	cfg := &config.Config{Devices: []config.Device{{
		Name: "sw1", Type: "switch", MACAddress: deviceMAC(),
		IPAddresses: []net.IP{net.ParseIP(testGatewayI)},
	}}}
	stack := NewStackWithTransport(idleTransport{}, cfg, logging.NewDebugConfig(0))
	if err := stack.Start(); err != nil {
		t.Fatalf("Start() = %v", err)
	}
	stack.decodePacket(arpRequestFrame(clientMAC()))
	if len(stack.GetObservedClients()) != 1 {
		t.Fatal("client was not recorded while the session ran")
	}

	stack.Stop()

	if clients := stack.GetObservedClients(); len(clients) != 0 {
		t.Fatalf("GetObservedClients() = %+v after Stop, want no entries", clients)
	}
}

// taggedARPFrame wraps the ARP request in an 802.1Q tag, which shifts every
// layer-3 offset by the tag's length — the production path for an access-VLAN
// attachment.
func taggedARPFrame(src net.HardwareAddr, vlan int) *Packet {
	inner := arpRequestFrame(src)
	frame := make([]byte, 0, inner.Length+dot1qTagLen)
	frame = append(frame, inner.Buffer[:SizeOfMac*ethTypeOffsetMult]...)
	frame = append(frame, 0x81, 0x00, byte(vlan>>8), byte(vlan&0xff))
	frame = append(frame, inner.Buffer[SizeOfMac*ethTypeOffsetMult:inner.Length]...)

	pkt, _ := ParsePacket(frame, 3)
	return pkt
}

func TestObservedClientsReadATaggedFrameAtTheRightOffsets(t *testing.T) {
	stack := observedClientStack(t)
	stack.decodePacket(taggedARPFrame(clientMAC(), 200))

	clients := stack.GetObservedClients()
	if len(clients) != 1 {
		t.Fatalf("GetObservedClients() = %d entries, want 1", len(clients))
	}
	if clients[0].IP != testClientIP {
		t.Errorf("IP = %q, want %q — the 802.1Q tag shifts the sender address", clients[0].IP, testClientIP)
	}
	if clients[0].VLAN != 200 {
		t.Errorf("VLAN = %d, want 200", clients[0].VLAN)
	}
}

func TestObservedClientsReportNoVLANForAnUntaggedFrame(t *testing.T) {
	// Packet.VLAN is -1 for an untagged frame — a parser sentinel, not a VLAN.
	// Letting it reach the API would tell a consumer the client is on VLAN -1.
	stack := observedClientStack(t)
	stack.decodePacket(arpRequestFrame(clientMAC()))

	clients := stack.GetObservedClients()
	if len(clients) != 1 {
		t.Fatalf("GetObservedClients() = %d entries, want 1", len(clients))
	}
	if clients[0].VLAN != 0 {
		t.Errorf("VLAN = %d, want 0 for a frame that carried no tag", clients[0].VLAN)
	}
}

func ipv6Frame(src, dst net.HardwareAddr, srcIP, dstIP string) *Packet {
	frame := make([]byte, etherHeaderSize+40)
	copy(frame[0:6], dst)
	copy(frame[6:12], src)
	frame[12], frame[13] = 0x86, 0xdd // IPv6
	ip := frame[etherHeaderSize:]
	ip[0] = 0x60
	ip[6] = 58 // ICMPv6
	ip[7] = 255
	copy(ip[8:24], net.ParseIP(srcIP).To16())
	copy(ip[24:40], net.ParseIP(dstIP).To16())

	pkt, _ := ParsePacket(frame, 4)
	return pkt
}

// A dual-stack tester keeps sourcing neighbour discovery from its link-local
// address after it has a lease. On CT304 every client read fe80::… while the
// testers held 10.51.210.x leases from the pack (#2651).
func TestObservedClientsPreferTheLeaseOverAnIPv6Address(t *testing.T) {
	const (
		linkLocal = "fe80::200:ff:fe00:11"
		global    = "2001:db8:51:210::11"
	)
	allNodes := net.HardwareAddr{0x33, 0x33, 0x00, 0x00, 0x00, 0x01}
	ipv4 := func(s *Stack) { s.decodePacket(arpRequestFrame(clientMAC())) }
	v6 := func(addr string) func(*Stack) {
		return func(s *Stack) { s.decodePacket(ipv6Frame(clientMAC(), allNodes, addr, "ff02::1")) }
	}

	tests := []struct {
		name   string
		frames []func(*Stack)
		want   string
	}{
		{"link-local after the lease", []func(*Stack){ipv4, v6(linkLocal)}, testClientIP},
		{"link-local before the lease", []func(*Stack){v6(linkLocal), ipv4}, testClientIP},
		{"global after the lease", []func(*Stack){ipv4, v6(global)}, testClientIP},
		{"global after link-local", []func(*Stack){v6(linkLocal), v6(global)}, global},
		{"link-local after global", []func(*Stack){v6(global), v6(linkLocal)}, global},
		{"link-local only", []func(*Stack){v6(linkLocal)}, linkLocal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stack := observedClientStack(t)
			for _, frame := range tt.frames {
				frame(stack)
			}

			clients := stack.GetObservedClients()
			if len(clients) != 1 {
				t.Fatalf("GetObservedClients() = %d entries, want 1", len(clients))
			}
			if clients[0].IP != tt.want {
				t.Errorf("IP = %q, want %q", clients[0].IP, tt.want)
			}
		})
	}
}

func TestIsLinkControlDestination(t *testing.T) {
	tests := []struct {
		dst  string
		want bool
	}{
		{"01:80:c2:00:00:00", true},  // STP
		{"01:80:c2:00:00:02", true},  // LACP
		{"01:80:c2:00:00:03", true},  // 802.1X
		{"01:80:c2:00:00:0e", true},  // LLDP
		{"01:00:0c:cc:cc:cc", true},  // CDP
		{"01:00:0c:cc:cc:cd", true},  // PVST+
		{"00:e0:2b:00:00:00", true},  // EDP
		{"01:e0:52:cc:cc:cc", true},  // FDP
		{"01:80:c2:00:00:10", false}, // all bridges, relayed
		{"01:80:c2:00:00:21", false}, // GVRP, relayed by a bridge that does not run it
		{"ff:ff:ff:ff:ff:ff", false},
		{"33:33:00:00:00:02", false},
		{"00:11:22:33:44:55", false},
	}
	for _, tt := range tests {
		dst, err := net.ParseMAC(tt.dst)
		if err != nil {
			t.Fatalf("ParseMAC(%q) = %v", tt.dst, err)
		}
		if got := isLinkControlDestination(dst); got != tt.want {
			t.Errorf("isLinkControlDestination(%s) = %v, want %v", tt.dst, got, tt.want)
		}
	}
}

// strangerFrame is a frame from the nth of any number of further clients.
func strangerFrame(n int) *Packet {
	mac := binary.BigEndian.AppendUint32([]byte{0x02, 0x99}, safeconv.Uint32(n))
	return ipv4Frame(mac, deviceMAC(), "10.51.210.101", "10.51.210.2")
}

func TestTheListOfClientsStopsGrowingAtItsLimit(t *testing.T) {
	const beyond = 10
	stack := observedClientStack(t)
	stack.decodePacket(arpRequestFrame(clientMAC()))
	for n := range maxObservedClients + beyond - 1 {
		stack.decodePacket(strangerFrame(n))
	}
	stack.decodePacket(arpRequestFrame(clientMAC()))

	clients := stack.GetObservedClients()
	if len(clients) != maxObservedClients {
		t.Errorf("%d clients are listed, want %d", len(clients), maxObservedClients)
	}
	known := slices.IndexFunc(clients, func(c ObservedClient) bool { return c.MAC == clientMAC().String() })
	if known < 0 || clients[known].Frames != 2 {
		t.Error("a client known before the list was full is no longer followed")
	}
	if got := stack.GetStats().UnlistedClientFrames; got != beyond {
		t.Errorf("%d frames counted from clients that are not listed, want %d", got, beyond)
	}
}

func TestAClientWithAPortIsListedWhateverTheListHolds(t *testing.T) {
	pinned := placementClient(9)
	stack := placementStack(t, config.AttachmentPin{
		MAC: pinned.String(), Device: placementAccess, Interface: placementPinnedPort,
	})
	for n := range maxObservedClients + 1 {
		stack.decodePacket(strangerFrame(n))
	}
	sendFrom(stack, pinned, "10.51.210.101")

	listed := slices.ContainsFunc(stack.GetObservedClients(), func(c ObservedClient) bool {
		return c.MAC == pinned.String() && c.Interface == placementPinnedPort
	})
	if !listed {
		t.Error("the client on the pinned port is not listed")
	}
}
