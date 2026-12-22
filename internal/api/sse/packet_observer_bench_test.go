package sse

import (
	"testing"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/packetdecode"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

// BenchmarkPacketToWire measures the per-frame cost the live stream adds to
// the stack's send and receive paths, for an SNMP response: the frame NIAC
// sends most.
func BenchmarkPacketToWire(b *testing.B) {
	eth := &layers.Ethernet{
		SrcMAC: []byte{2, 0, 0, 0, 0, 10}, DstMAC: []byte{2, 0, 0, 0, 0, 1},
		EthernetType: layers.EthernetTypeIPv4,
	}
	ip := &layers.IPv4{
		Version: 4, IHL: 5, TTL: 64, Protocol: layers.IPProtocolUDP,
		SrcIP: []byte{192, 0, 2, 10}, DstIP: []byte{192, 0, 2, 1},
	}
	udp := &layers.UDP{SrcPort: 161, DstPort: 50000}
	if err := udp.SetNetworkLayerForChecksum(ip); err != nil {
		b.Fatal(err)
	}
	snmp := []byte{
		0x30, 0x2b, 0x02, 0x01, 0x01, 0x04, 0x06, 'p', 'u', 'b', 'l', 'i', 'c',
		0xa2, 0x1e, 0x02, 0x02, 0x04, 0xd2, 0x02, 0x01, 0x00, 0x02, 0x01, 0x00,
		0x30, 0x12, 0x30, 0x10, 0x06, 0x08, 0x2b, 0x06, 0x01, 0x02, 0x01, 0x01, 0x01, 0x00,
		0x04, 0x04, 'N', 'I', 'A', 'C',
	}
	buf := gopacket.NewSerializeBuffer()
	opts := gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}
	if err := gopacket.SerializeLayers(buf, opts, eth, ip, udp, gopacket.Payload(snmp)); err != nil {
		b.Fatal(err)
	}
	pkt := &protocols.Packet{Buffer: buf.Bytes(), Length: len(buf.Bytes()), VLAN: -1}
	b.Run("dissect", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			packetToWire("tx", pkt, pkt.Buffer)
		}
	})
	// What the stack pays per packet while one browser watches, and while a
	// read-only client does, which also gets a masked copy.
	for name, readOnly := range map[string]bool{"one viewer": false, "one read-only viewer": true} {
		b.Run(name, func(b *testing.B) {
			hub := NewHub(Config{})
			hub.running.Store(true)
			hub.SetMask(Mask{Frame: func(frame []byte, link layers.LinkType) []byte {
				return packetdecode.MaskFrame(frame, link, []string{"public", "another", "third"})
			}})
			hub.clients[StreamPackets][&Client{hub: hub, stream: StreamPackets, readOnly: readOnly}] = true
			observer := NewPacketObserver(hub)
			b.ReportAllocs()
			for b.Loop() {
				observer.OnPacket("tx", pkt)
			}
		})
	}
}
