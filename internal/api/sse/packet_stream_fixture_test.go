package sse

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"flag"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
)

// The browser E2E suite replays ui/e2e/fixtures/packet-stream.json as the SSE
// packet stream, so what the Packets page renders is pinned to what this
// dissector really emits: change a field name or an offset here and the golden
// file diff shows exactly what the UI will see. Regenerate with
//
//	go test ./internal/api/sse -run TestPacketStreamFixture -update
func TestMain(m *testing.M) {
	flag.Bool("update", false, "rewrite the packet stream fixture the browser E2E suite replays")
	os.Exit(m.Run())
}

const (
	fixtureStart = "2026-11-30T12:00:00Z"
	fixtureStep  = 250 * time.Millisecond
	minFrameLen  = 60
	fixturePath  = "../../../ui/e2e/fixtures/packet-stream.json"
)

func macAddr(t *testing.T, s string) net.HardwareAddr {
	t.Helper()
	mac, err := net.ParseMAC(s)
	if err != nil {
		t.Fatal(err)
	}

	return mac
}

func serializeLayers(t *testing.T, ls ...gopacket.SerializableLayer) []byte {
	t.Helper()
	buf := gopacket.NewSerializeBuffer()
	opts := gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}
	if err := gopacket.SerializeLayers(buf, opts, ls...); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

// ipv4Frame wraps a transport layer the way every IP frame in the fixture is
// built, so only the layer under test varies.
func ipv4Frame(t *testing.T, src, dst net.IP, srcMAC, dstMAC string, proto layers.IPProtocol,
	transport gopacket.SerializableLayer, tags []gopacket.SerializableLayer, payload []byte,
) []byte {
	t.Helper()
	ip := &layers.IPv4{Version: 4, IHL: 5, TTL: 64, Protocol: proto, SrcIP: src, DstIP: dst}
	switch l := transport.(type) {
	case *layers.UDP:
		if err := l.SetNetworkLayerForChecksum(ip); err != nil {
			t.Fatal(err)
		}
	case *layers.TCP:
		if err := l.SetNetworkLayerForChecksum(ip); err != nil {
			t.Fatal(err)
		}
	}
	eth := &layers.Ethernet{
		SrcMAC:       macAddr(t, srcMAC),
		DstMAC:       macAddr(t, dstMAC),
		EthernetType: layers.EthernetTypeIPv4,
	}
	if len(tags) > 0 {
		eth.EthernetType = layers.EthernetTypeDot1Q
	}
	stack := append([]gopacket.SerializableLayer{eth}, tags...)
	stack = append(stack, ip, transport, gopacket.Payload(payload))

	return serializeLayers(t, stack...)
}

func tlv(tag byte, content ...[]byte) []byte {
	body := bytes.Join(content, nil)
	out := []byte{tag}
	if len(body) < 0x80 {
		out = append(out, byte(len(body)))
	} else {
		out = append(out, 0x81, byte(len(body)))
	}

	return append(out, body...)
}

func berInt(v byte) []byte { return tlv(0x02, []byte{v}) }

// snmpMessage is an SNMPv2c message carrying one varbind on sysDescr.0.
func snmpMessage(pduTag byte, requestID []byte, value []byte) []byte {
	sysDescr := tlv(0x06, []byte{0x2b, 0x06, 0x01, 0x02, 0x01, 0x01, 0x01, 0x00})
	varbind := tlv(0x30, sysDescr, value)

	return tlv(0x30,
		berInt(1),
		tlv(0x04, []byte("public")),
		tlv(pduTag, tlv(0x02, requestID), berInt(0), berInt(0), tlv(0x30, varbind)),
	)
}

// llcFrame builds an 802.3 frame: the type field is a length, and the payload
// is padded to the Ethernet minimum like a real station's.
func llcFrame(t *testing.T, dst, src string, payload []byte) []byte {
	t.Helper()
	frame := append(macAddr(t, dst), macAddr(t, src)...)
	frame = binary.BigEndian.AppendUint16(frame, uint16(len(payload)))
	frame = append(frame, payload...)
	for len(frame) < minFrameLen {
		frame = append(frame, 0)
	}

	return frame
}

// checksum16 is the RFC 1071 internet checksum, which CDP uses over its PDU.
func checksum16(b []byte) uint16 {
	var sum uint32
	for i := 0; i < len(b); i += 2 {
		w := uint32(b[i]) << 8
		if i+1 < len(b) {
			w |= uint32(b[i+1])
		}
		sum += w
	}
	for sum>>16 != 0 {
		sum = sum&0xffff + sum>>16
	}

	return ^uint16(sum)
}

func cdpFrame(t *testing.T) []byte {
	t.Helper()
	tlvs := func(typ uint16, value string) []byte {
		out := binary.BigEndian.AppendUint16(nil, typ)
		out = binary.BigEndian.AppendUint16(out, uint16(len(value)+4))

		return append(out, value...)
	}
	pdu := []byte{0x02, 0xb4, 0, 0}
	pdu = append(pdu, tlvs(0x0001, "sim-router-01")...)
	pdu = append(pdu, tlvs(0x0003, "GigabitEthernet0/1")...)
	pdu = append(pdu, tlvs(0x0006, "NIAC")...)
	binary.BigEndian.PutUint16(pdu[2:], checksum16(pdu))

	return llcFrame(t, "01:00:0c:cc:cc:cc", "02:00:00:00:00:0a",
		append([]byte{0xaa, 0xaa, 0x03, 0x00, 0x00, 0x0c, 0x20, 0x00}, pdu...))
}

func stpFrame(t *testing.T) []byte {
	t.Helper()
	bridge := []byte{0x80, 0x00, 0x02, 0x00, 0x00, 0x00, 0x00, 0x02}
	bpdu := []byte{0x00, 0x00, 0x00, 0x00, 0x00}
	bpdu = append(bpdu, bridge...)
	bpdu = append(bpdu, 0, 0, 0, 0)
	bpdu = append(bpdu, bridge...)
	bpdu = append(bpdu, 0x80, 0x01, 0x00, 0x00, 0x14, 0x00, 0x02, 0x00, 0x0f, 0x00)

	return llcFrame(t, "01:80:c2:00:00:00", "02:00:00:00:00:02", append([]byte{0x42, 0x42, 0x03}, bpdu...))
}

func lldpFrame(t *testing.T) []byte {
	t.Helper()
	value := func(typ uint16, v []byte) []byte {
		out := binary.BigEndian.AppendUint16(nil, typ<<9|uint16(len(v)))

		return append(out, v...)
	}
	var pdu []byte
	pdu = append(pdu, value(1, append([]byte{4}, macAddr(t, "02:00:00:00:00:02")...))...)
	pdu = append(pdu, value(2, append([]byte{5}, "Gi0/1"...))...)
	pdu = append(pdu, value(3, []byte{0, 120})...)
	pdu = append(pdu, value(5, []byte("sim-switch-01"))...)
	pdu = append(pdu, value(6, []byte("NIAC simulated switch"))...)
	pdu = append(pdu, 0, 0)

	frame := append(macAddr(t, "01:80:c2:00:00:0e"), macAddr(t, "02:00:00:00:00:02")...)
	frame = binary.BigEndian.AppendUint16(frame, uint16(layers.EthernetTypeLinkLayerDiscovery))

	return append(frame, pdu...)
}

func fixtureFrames(t *testing.T) [][]byte {
	t.Helper()
	host1, host10 := net.IPv4(192, 0, 2, 1).To4(), net.IPv4(192, 0, 2, 10).To4()
	const (
		mac1  = "02:00:00:00:00:01"
		mac10 = "02:00:00:00:00:0a"
	)
	echo := bytes.Repeat([]byte("niac-ping-data!!"), 2)
	udp := func(src, dst layers.UDPPort) *layers.UDP { return &layers.UDP{SrcPort: src, DstPort: dst} }

	dns := &layers.DNS{
		ID: 0x1234, RD: true, QDCount: 1,
		Questions: []layers.DNSQuestion{{Name: []byte("example.com"), Type: layers.DNSTypeA, Class: layers.DNSClassIN}},
	}
	dnsBytes := serializeLayers(t, dns)

	ip6 := &layers.IPv6{
		Version: 6, HopLimit: 64, NextHeader: layers.IPProtocolUDP,
		SrcIP: net.ParseIP("2001:db8::1"), DstIP: net.ParseIP("2001:db8::a"),
	}
	udp6 := udp(50003, 40000)
	if err := udp6.SetNetworkLayerForChecksum(ip6); err != nil {
		t.Fatal(err)
	}

	return [][]byte{
		serializeLayers(t,
			&layers.Ethernet{
				SrcMAC: macAddr(t, mac1), DstMAC: macAddr(t, "ff:ff:ff:ff:ff:ff"),
				EthernetType: layers.EthernetTypeARP,
			},
			&layers.ARP{
				AddrType: layers.LinkTypeEthernet, Protocol: layers.EthernetTypeIPv4, HwAddressSize: 6,
				ProtAddressSize: 4, Operation: layers.ARPRequest, SourceHwAddress: macAddr(t, mac1),
				SourceProtAddress: host1, DstHwAddress: macAddr(t, "00:00:00:00:00:00"), DstProtAddress: host10,
			}),
		serializeLayers(t,
			&layers.Ethernet{SrcMAC: macAddr(t, mac10), DstMAC: macAddr(t, mac1), EthernetType: layers.EthernetTypeARP},
			&layers.ARP{
				AddrType: layers.LinkTypeEthernet, Protocol: layers.EthernetTypeIPv4, HwAddressSize: 6,
				ProtAddressSize: 4, Operation: layers.ARPReply, SourceHwAddress: macAddr(t, mac10),
				SourceProtAddress: host10, DstHwAddress: macAddr(t, mac1), DstProtAddress: host1,
			}),
		ipv4Frame(t, host1, host10, mac1, mac10, layers.IPProtocolICMPv4,
			&layers.ICMPv4{TypeCode: layers.CreateICMPv4TypeCode(layers.ICMPv4TypeEchoRequest, 0), Id: 1, Seq: 1},
			nil, echo),
		ipv4Frame(t, host10, host1, mac10, mac1, layers.IPProtocolICMPv4,
			&layers.ICMPv4{TypeCode: layers.CreateICMPv4TypeCode(layers.ICMPv4TypeEchoReply, 0), Id: 1, Seq: 1},
			nil, echo),
		ipv4Frame(t, host1, host10, mac1, mac10, layers.IPProtocolUDP, udp(50000, 161), nil,
			snmpMessage(0xa0, []byte{0x04, 0xd2}, tlv(0x05))),
		ipv4Frame(t, host10, host1, mac10, mac1, layers.IPProtocolUDP, udp(161, 50000), nil,
			snmpMessage(0xa2, []byte{0x04, 0xd2}, tlv(0x04, []byte("NIAC simulated router")))),
		lldpFrame(t),
		cdpFrame(t),
		ipv4Frame(t, host1, host10, mac1, mac10, layers.IPProtocolTCP,
			&layers.TCP{SrcPort: 50001, DstPort: 80, Seq: 1000, SYN: true, Window: 64240},
			[]gopacket.SerializableLayer{&layers.Dot1Q{VLANIdentifier: 200, Type: layers.EthernetTypeIPv4}}, nil),
		ipv4Frame(t, host1, net.IPv4(192, 0, 2, 53).To4(), mac1, mac10, layers.IPProtocolUDP, udp(50002, 53), nil,
			dnsBytes),
		serializeLayers(
			t,
			&layers.Ethernet{
				SrcMAC:       macAddr(t, mac1),
				DstMAC:       macAddr(t, mac10),
				EthernetType: layers.EthernetTypeIPv6,
			},
			ip6,
			udp6,
			gopacket.Payload([]byte("niac6!!!")),
		),
		stpFrame(t),
	}
}

// wireEnvelope reproduces what Hub.BroadcastPacket sends: the PacketEvent
// envelope around the GopacketToWire map.
func wireEnvelope(t *testing.T, frames [][]byte) []byte {
	t.Helper()
	start, err := time.Parse(time.RFC3339, fixtureStart)
	if err != nil {
		t.Fatal(err)
	}
	events := make([]PacketEvent, 0, len(frames))
	for i, frame := range frames {
		if len(frame) >= maxRawPacketBytes {
			t.Fatalf("frame %d is %d bytes; the fixture keeps raw_data untruncated", i+1, len(frame))
		}
		ts := start.Add(time.Duration(i) * fixtureStep)
		pkt := gopacket.NewPacket(frame, layers.LayerTypeEthernet, gopacket.Default)
		pkt.Metadata().CaptureInfo = gopacket.CaptureInfo{
			Timestamp: ts, CaptureLength: len(frame), Length: len(frame),
		}
		events = append(
			events,
			PacketEvent{Type: "packet", Data: GopacketToWire(pkt, layers.LinkTypeEthernet), Timestamp: ts},
		)
	}
	out, err := json.MarshalIndent(events, "", "  ")
	if err != nil {
		t.Fatal(err)
	}

	return append(out, '\n')
}

func TestPacketStreamFixture(t *testing.T) {
	got := wireEnvelope(t, fixtureFrames(t))
	path := filepath.FromSlash(fixturePath)

	if update, _ := flag.Lookup("update").Value.(flag.Getter).Get().(bool); update {
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}

		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture (regenerate with -update): %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is stale; run go test ./internal/api/sse -run TestPacketStreamFixture -update", fixturePath)
	}
}
