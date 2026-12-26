package sflow

import (
	"math"
	"net/netip"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/flows"
)

const (
	// conversations is among how many a port's unicast packets are divided. The
	// first is the largest and the others fall off behind it.
	conversations = 64

	ethernetHeader = 14
	frameCheck     = 4
	shortestFrame  = 64
	longestFrame   = 1518

	hopLimit    = 64
	ipVersion4  = 4
	ipVersion6  = 6
	ipv4Words   = 5
	tcpWords    = 5
	ipv4Header  = 20
	ipv6Header  = 40
	tcpHeader   = 20
	udpHeader   = 8
	fullWindow  = math.MaxUint16
	streamPort  = 5004
	bootpServer = 67
	bootpClient = 68
)

// packet is one sampled packet: what of it is reported, and where it went.
type packet struct {
	header      []byte
	frameLength int
	output      uint32
	outputVLAN  uint16
	toItself    bool
	unknownWay  bool
}

// pick makes up the packet that was sampled at a port. Broadcast and multicast
// are as likely as their share of the packets.
func (a *Agent) pick(ports []flows.Port, index int, counted *Counted) packet {
	length := a.frameLength(counted)
	at := a.random.below(counted.InPackets)
	if at >= counted.InUnicast {
		return a.groupPacket(ports[index], at-counted.InUnicast < counted.InBroadcast, length)
	}
	flow := flows.Conversation(a.device.Device, ports, index, a.pickConversation())
	result := packet{frameLength: length, output: flow.Output, toItself: flow.Output == 0}
	for _, port := range a.device.Ports {
		if port.Index == flow.Output {
			result.outputVLAN = port.VLAN
		}
	}
	result.header = a.header(flow, a.mac(flow.Source), a.mac(flow.Destination), &result.frameLength)
	return result
}

// frameLength is the average of what the port counted. It is rounded up as
// often as the remainder asks for, so many samples add up to the octets.
func (a *Agent) frameLength(counted *Counted) int {
	average := (counted.InOctets + a.random.below(counted.InPackets)) / counted.InPackets
	return int(min(max(average, shortestFrame), longestFrame))
}

// pickConversation gives conversation n a share in proportion to 1/(n+1).
func (a *Agent) pickConversation() uint64 {
	const scale = 1 << 20
	var total uint64
	for n := range uint64(conversations) {
		total += scale / (n + 1)
	}
	at := a.random.below(total)
	for n := range uint64(conversations) {
		if at < scale/(n+1) {
			return n
		}
		at -= scale / (n + 1)
	}
	return 0
}

// groupPacket is a broadcast or a multicast packet. NIAC does not follow such
// packets through the device, so where it went is not known.
func (a *Agent) groupPacket(port flows.Port, broadcast bool, length int) packet {
	flow := flows.Flow{
		Protocol: uint8(layers.IPProtocolUDP), SourcePort: streamPort, DestinationPort: streamPort,
		Source: netip.AddrFrom4([4]byte{198, 51, 100, 1}), Destination: netip.AddrFrom4([4]byte{239, 255, 0, 1}),
	}
	to := [6]byte{0x01, 0x00, 0x5e, 0x7f, 0x00, 0x01}
	if broadcast {
		flow.SourcePort, flow.DestinationPort = bootpServer, bootpClient
		flow.Destination = netip.AddrFrom4([4]byte{255, 255, 255, 255})
		to = [6]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	}
	for _, host := range port.Hosts {
		if host.Is4() {
			flow.Source = host
			break
		}
	}
	result := packet{frameLength: length, unknownWay: true}
	result.header = a.header(flow, a.mac(flow.Source), to, &result.frameLength)
	return result
}

// mac is an address's hardware address, or a made-up local one.
func (a *Agent) mac(address netip.Addr) [6]byte {
	if known, ok := a.device.MACs[address]; ok {
		return known
	}
	octets := address.As16()
	return [6]byte{0x02, 0x00, octets[12], octets[13], octets[14], octets[15]}
}

// header writes a frame of the length without its frame check sequence and
// returns it up to the payload, which is zeros. A frame too short for the
// headers gets longer.
func (a *Agent) header(flow flows.Flow, from, to [6]byte, length *int) []byte {
	ethernet := &layers.Ethernet{SrcMAC: from[:], DstMAC: to[:], EthernetType: layers.EthernetTypeIPv4}
	var network interface {
		gopacket.NetworkLayer
		gopacket.SerializableLayer
	}
	size := ethernetHeader + ipv4Header
	protocol := layers.IPProtocol(flow.Protocol)
	if flow.Source.Is6() {
		ethernet.EthernetType = layers.EthernetTypeIPv6
		size = ethernetHeader + ipv6Header
		network = &layers.IPv6{
			Version: ipVersion6, NextHeader: protocol, HopLimit: hopLimit,
			SrcIP: flow.Source.AsSlice(), DstIP: flow.Destination.AsSlice(),
		}
	} else {
		network = &layers.IPv4{
			Version: ipVersion4, IHL: ipv4Words, TTL: hopLimit, Protocol: protocol,
			Id: a.random.word16(), SrcIP: flow.Source.AsSlice(), DstIP: flow.Destination.AsSlice(),
		}
	}
	var transport gopacket.SerializableLayer
	if protocol == layers.IPProtocolTCP {
		size += tcpHeader
		segment := &layers.TCP{
			SrcPort: layers.TCPPort(flow.SourcePort),
			DstPort: layers.TCPPort(flow.DestinationPort),
			Seq: low32(
				a.random.next(),
			),
			Ack:        low32(a.random.next()),
			DataOffset: tcpWords,
			ACK:        true,
			Window:     fullWindow,
		}
		_ = segment.SetNetworkLayerForChecksum(network)
		transport = segment
	} else {
		size += udpHeader
		datagram := &layers.UDP{SrcPort: layers.UDPPort(flow.SourcePort), DstPort: layers.UDPPort(flow.DestinationPort)}
		_ = datagram.SetNetworkLayerForChecksum(network)
		transport = datagram
	}
	*length = max(*length, size+frameCheck)
	buffer := gopacket.NewSerializeBuffer()
	// Every layer is complete and of a kind the next one takes, so this cannot fail.
	_ = gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true},
		ethernet, network, transport, gopacket.Payload(make([]byte, *length-frameCheck-size)))
	return buffer.Bytes()[:size]
}
