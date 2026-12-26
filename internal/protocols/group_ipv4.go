package protocols

import (
	"encoding/binary"
	"net"
	"net/netip"
	"time"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
)

const (
	// bareIPv4PrefixBits is the network of an address written without a mask,
	// as the DHCP server assumes too.
	bareIPv4PrefixBits = 24
	// maxBroadcastPrefixBits is the longest prefix that has a broadcast
	// address (RFC 3021).
	maxBroadcastPrefixBits = 30

	groupMACBit     = 0x01
	minUDPHeaderLen = 8
)

// groupService is a UDP service that is asked by asking everyone. A service
// that is asked by broadcast has no group.
type groupService struct {
	group netip.Addr
	port  uint16
}

// ipv4Link is an address a device has on a link that is up.
type ipv4Link struct {
	prefix  netip.Prefix
	network string
}

func mdnsGroup() netip.Addr { return netip.AddrFrom4([4]byte{224, 0, 0, 251}) }

func wsDiscoveryGroup() netip.Addr { return netip.AddrFrom4([4]byte{239, 255, 255, 250}) }

// groupServices are the services device is found by.
func groupServices(device *config.Device) []groupService {
	var services []groupService
	if device.MDNSConfig != nil && device.MDNSConfig.Enabled {
		services = append(services, groupService{mdnsGroup(), MDNSPort})
	}
	if device.ONVIFConfig != nil && device.ONVIFConfig.Enabled {
		services = append(services, groupService{wsDiscoveryGroup(), UDPPortWSDiscovery})
	}
	if device.NetBIOSConfig != nil && device.NetBIOSConfig.Enabled {
		services = append(services, groupService{port: NetBIOSNameServicePort})
	}
	return services
}

func (s *Stack) registerGroupServices(device *config.Device, table *DeviceTable) {
	for _, service := range groupServices(device) {
		if s.groupDevices[table] == nil {
			s.groupDevices[table] = make(map[groupService][]*config.Device)
		}
		s.groupDevices[table][service] = append(s.groupDevices[table][service], device)
	}
}

// groupListeners are the devices on the client's link that serve what a
// multicast or broadcast datagram asks for. Every other host drops such a
// datagram without a word, so there is no answer for one nobody serves.
func (s *Stack) groupListeners(pkt *Packet, ip *layers.IPv4) []*config.Device {
	if pkt.Length == 0 || pkt.Buffer[0]&groupMACBit == 0 || ip.Protocol != layers.IPProtocolUDP ||
		ip.Flags&layers.IPv4MoreFragments != 0 || ip.FragOffset > 0 || len(ip.Payload) < minUDPHeaderLen {
		return nil
	}
	target, ok := netip.AddrFromSlice(ip.DstIP)
	if !ok {
		return nil
	}
	service := groupService{port: binary.BigEndian.Uint16(ip.Payload[2:])}
	if target.IsMulticast() {
		service.group = target
	}
	var listeners []*config.Device
	for _, device := range s.groupDevices[s.devicesFor(pkt.VLAN)][service] {
		if s.groupAddress(device, target).IsValid() {
			listeners = append(listeners, device)
		}
	}
	return listeners
}

// groupAddress is the address device answers a datagram to target from, or
// none when that datagram is not for its link.
func (s *Stack) groupAddress(device *config.Device, target netip.Addr) netip.Addr {
	if s.fabric != nil && !s.fabric.onClientLink(device) {
		return netip.Addr{}
	}
	limited := netip.AddrFrom4([4]byte(net.IPv4bcast.To4()))
	s.stateIPv4Mu.RLock()
	defer s.stateIPv4Mu.RUnlock()
	for _, link := range s.stateDeviceIPv4[device].links {
		if s.fabric != nil && link.network != s.fabric.attachmentNetwork {
			continue
		}
		if target.IsMulticast() || target == limited || broadcastAddress(link.prefix) == target {
			return link.prefix.Addr()
		}
	}
	return netip.Addr{}
}

func ipv4Links(network devicestate.Network) []ipv4Link {
	var links []ipv4Link
	for _, iface := range network.Interfaces {
		if iface.Address.IsValid() && iface.Address.Addr().Unmap().Is4() && iface.AdminUp && iface.OperUp {
			prefix := netip.PrefixFrom(iface.Address.Addr().Unmap(), iface.Address.Bits())
			links = append(links, ipv4Link{prefix: prefix, network: iface.Network})
		}
	}
	return links
}

// broadcastAddress is the last address of prefix, or none when prefix is too
// long to have one.
func broadcastAddress(prefix netip.Prefix) netip.Addr {
	bits := prefix.Bits()
	if bits == prefix.Addr().BitLen() {
		bits = bareIPv4PrefixBits
	}
	if bits < 0 || bits > maxBroadcastPrefixBits {
		return netip.Addr{}
	}
	address := prefix.Addr().As4()
	host := ^uint32(0) >> bits
	binary.BigEndian.PutUint32(address[:], binary.BigEndian.Uint32(address[:])|host)
	return netip.AddrFrom4(address)
}

// sentToEveryone reports whether pkt went to more than one host. Such a
// datagram never causes an ICMP error (RFC 1122 section 3.2.2).
func sentToEveryone(pkt *Packet, ip *layers.IPv4) bool {
	return pkt.group || ip.DstIP.Equal(net.IPv4bcast) || ip.DstIP.IsMulticast()
}

// spreadReplies is a random delay between shortest and longest, so that many
// devices that answer the same question do not do it at once.
func spreadReplies(shortest, longest time.Duration) time.Duration {
	return shortest + time.Duration(getSimRand().Float64()*float64(longest-shortest))
}
