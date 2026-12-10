package protocols

import (
	"bytes"
	"slices"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

func (s *Stack) handleDHCPPacket(pkt *Packet, ip *layers.IPv4, devices []*config.Device) {
	if s.refusesHostLease(pkt) {
		return
	}
	s.IncrementStat("dhcp_requests")
	for _, device := range devices {
		if s.fabric != nil &&
			(!slices.Contains(s.fabric.attachmentDHCP, device) || !s.fabric.dhcpServerReachable(device)) {
			continue
		}
		if handler := s.dhcpHandlers[device]; handler != nil {
			handler.HandlePacket(pkt, ip)
		}
	}
}

// refusesHostLease drops, and counts, a DHCP or DHCPv6 request sent by the
// NIAC host's own NIC. BPF hands NIAC the host's outgoing frames along with the
// tester's, and a lease the host accepted would put a simulated address on a
// kernel interface, which then answers ARP and ICMP for it alongside the
// simulation. Only leasing is refused: a tool on the NIAC host probing the
// simulation through that NIC is still answered.
func (s *Stack) refusesHostLease(pkt *Packet) bool {
	if s.fabric == nil || len(s.fabric.hostMAC) == 0 || !bytes.Equal(pkt.GetSourceMAC(), s.fabric.hostMAC) {
		return false
	}
	s.rejectFabricIngress(pkt, fabricRejectionHostLease)
	return true
}

// configureRelayedDHCP points each relayed attachment DHCP server at the scope
// it serves the attachment network from. A session has one attachment
// network, so a server answers from exactly one scope for its lifetime.
func (s *Stack) configureRelayedDHCP() {
	if s.fabric == nil {
		return
	}
	for server, relay := range s.fabric.dhcpRelays {
		if handler := s.dhcpHandlers[server]; handler != nil {
			handler.serveRelayedScope(relay)
		}
	}
}
