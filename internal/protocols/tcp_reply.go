package protocols

import (
	"net"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// tcpFlow is the pair of addresses of a segment that arrived, over IPv4 or
// IPv6.
type tcpFlow struct{ client, server net.IP }

// tcpReplyHeader is the IP header of a segment that device sends from source to
// destination.
func tcpReplyHeader(
	device *config.Device, source, destination net.IP,
) (serializableNetworkLayer, layers.EthernetType) {
	if destination.To4() == nil {
		return &layers.IPv6{
			Version: tcpIPv6Version, HopLimit: tcpIPv6HopLimit, NextHeader: layers.IPProtocolTCP,
			SrcIP: source, DstIP: destination,
		}, layers.EthernetTypeIPv6
	}

	return &layers.IPv4{
		Version: tcpIPv4Version, IHL: tcpIPv4IHL, TTL: device.IPv4TTL(), Protocol: layers.IPProtocolTCP,
		SrcIP: source, DstIP: destination,
	}, layers.EthernetTypeIPv4
}

// tcpFrame is the whole frame of a segment that device sends.
func tcpFrame(
	device *config.Device, identity replyEthernetIdentity, source, destination net.IP,
	tcp *layers.TCP, payload []byte,
) ([]byte, error) {
	ip, etherType := tcpReplyHeader(device, source, destination)
	if err := tcp.SetNetworkLayerForChecksum(ip); err != nil {
		return nil, err
	}
	buffer := gopacket.NewSerializeBuffer()
	err := gopacket.SerializeLayers(
		buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true},
		&layers.Ethernet{SrcMAC: identity.source, DstMAC: identity.destination, EthernetType: etherType},
		ip, tcp, gopacket.Payload(payload),
	)

	return buffer.Bytes(), err
}

// sendTCPFrame puts a frame that device made on its wire. The device is the
// host behind it, so a wrong netmask sends the frame the wrong way too.
func (s *Stack) sendTCPFrame(device *config.Device, vlan int, frame []byte) {
	s.mu.Lock()
	s.serialNumber++
	serial := s.serialNumber
	s.mu.Unlock()
	s.Send(&Packet{
		Buffer: frame, Length: len(frame), SerialNumber: serial, Device: device, VLAN: vlan, generatedHost: device,
	})
}

// resetFor is what a host answers a segment that belongs to no connection
// (RFC 9293 section 3.10.7.1), and nil for a reset, which gets no answer.
func resetFor(tcp *layers.TCP) *layers.TCP {
	if tcp.RST {
		return nil
	}
	reset := &layers.TCP{SrcPort: tcp.DstPort, DstPort: tcp.SrcPort, RST: true}
	if tcp.ACK {
		reset.Seq = tcp.Ack
		return reset
	}
	reset.ACK = true
	reset.Ack = tcp.Seq + safeconv.Uint32(len(tcp.Payload))
	if tcp.SYN {
		reset.Ack++
	}
	if tcp.FIN {
		reset.Ack++
	}

	return reset
}

// reset refuses a segment to a closed port of device, or one that belongs to no
// connection.
func (s *Stack) reset(pkt *Packet, flow tcpFlow, tcp *layers.TCP, device *config.Device) {
	reset := resetFor(tcp)
	if reset == nil || device == nil {
		return
	}
	identity, ok := s.replyEthernet(pkt, device)
	if !ok {
		return
	}
	frame, err := tcpFrame(device, identity, flow.server, flow.client, reset, nil)
	if err != nil {
		if s.GetDebugLevel() >= DebugLevelInfo {
			logging.Debugf("TCP reset from %s failed sn=%d err=%v", device.Name, pkt.SerialNumber, err)
		}
		return
	}
	s.sendTCPFrame(device, identity.vlan, frame)
}
