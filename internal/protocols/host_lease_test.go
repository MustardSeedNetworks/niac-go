package protocols

import (
	"net"
	"testing"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
)

// The NIAC host's DHCP client runs on the bound NIC too, and BPF hands NIAC
// its frames like a tester's. On the owner's Mac (en10, hospital pack) the
// site DHCP server answered every request from en10's own MAC within a few
// milliseconds (niac-go#3355). A lease there would put a simulated address on
// a kernel interface, so the host gets none, and the refusal is counted.
func TestDHCPDoesNotLeaseToTheHostsOwnNIC(t *testing.T) {
	stack, _ := relayedDHCPStack(t)
	host, tester := net.HardwareAddr{2, 0, 0, 0, 0xee, 1}, net.HardwareAddr{2, 0, 0, 0, 2, 1}
	stack.fabric.hostMAC = host

	sendIsolationDHCP(t, stack, dhcpDiscover(host))
	if replies := isolationReplies(stack); len(replies) != 0 {
		t.Fatalf("DISCOVER from the host NIC produced %d replies, want none", len(replies))
	}
	sendIsolationDHCP(t, stack, dhcpRequest(host, net.ParseIP("10.10.200.100"), 0))
	if replies := isolationReplies(stack); len(replies) != 0 {
		t.Fatalf("REQUEST from the host NIC produced %d replies, want none", len(replies))
	}

	sendIsolationDHCP(t, stack, dhcpDiscover(tester))
	replies := isolationReplies(stack)
	if len(replies) != 1 || dhcpMsgType(dhcpOf(t, replies[0])) != DHCPOffer {
		t.Fatalf("DISCOVER from the tester produced %d replies, want one offer", len(replies))
	}

	stats := stack.GetStats()
	if got := stats.FabricDropReasons[fabricRejectionHostLease]; got != 2 {
		t.Errorf("FabricDropReasons[%s] = %d, want 2 (one per host request)", fabricRejectionHostLease, got)
	}
	if stats.DHCPRequests != 1 {
		t.Errorf("DHCPRequests = %d, want 1: only the tester's request is served", stats.DHCPRequests)
	}
	if stats.DHCPOffers != 1 || stats.DHCPAcks != 0 {
		t.Errorf("counted %d offers and %d acks, want the tester's one offer", stats.DHCPOffers, stats.DHCPAcks)
	}
}

// Only leasing is refused. seed running on the NIAC host probes the
// simulation through the same NIC, and its pings must still be answered.
func TestTheHostsOwnNICIsStillAnswered(t *testing.T) {
	stack, routerMAC := relayedDHCPStack(t)
	echo := routedEchoRequestTo(t, routerMAC, "10.10.200.1")
	stack.fabric.hostMAC = echo.GetSourceMAC()

	stack.decodePacket(echo)

	replies := isolationReplies(stack)
	if len(replies) != 1 {
		t.Fatalf("echo from the host NIC produced %d replies, want one", len(replies))
	}
	frame := gopacket.NewPacket(replies[0].Buffer, layers.LayerTypeEthernet, gopacket.Default)
	icmp, _ := frame.Layer(layers.LayerTypeICMPv4).(*layers.ICMPv4)
	if icmp == nil || icmp.TypeCode.Type() != layers.ICMPv4TypeEchoReply {
		t.Fatalf("reply to the host NIC = %v, want an echo reply", frame)
	}
	if got := stack.GetStats().FabricDropReasons[fabricRejectionHostLease]; got != 0 {
		t.Errorf("FabricDropReasons[%s] = %d, want 0 for a ping", fabricRejectionHostLease, got)
	}
}

// DHCPv6 leases an address the same way, so the host's Solicit is refused too.
func TestDHCPv6DoesNotAnswerTheHostsOwnNIC(t *testing.T) {
	stack := dualStackPlacementStack(t)
	host := placementClient(0xee)
	stack.fabric.hostMAC = host

	stack.decodePacket(dhcpv6Frame(t, host, layers.DHCPv6MsgTypeSolicit, clientOption(host), associationOption(1)))

	if replies := isolationReplies(stack); len(replies) != 0 {
		t.Fatalf("Solicit from the host NIC produced %d replies, want none", len(replies))
	}
	stats := stack.GetStats()
	if got := stats.FabricDropReasons[fabricRejectionHostLease]; got != 1 {
		t.Errorf("FabricDropReasons[%s] = %d, want 1", fabricRejectionHostLease, got)
	}
	if stats.DHCPRequests != 0 {
		t.Errorf("DHCPRequests = %d, want 0", stats.DHCPRequests)
	}
}
