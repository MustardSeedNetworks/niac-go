package packetdecode

import (
	"encoding/binary"
	"strconv"

	"github.com/gopacket/gopacket/layers"
)

// Address families a BSD loopback header carries. IPv6 has three values
// because each BSD picked its own; Wireshark accepts all three.
const (
	afINET         = 2
	afINET6BSD     = 24
	afINET6FreeBSD = 28
	afINET6Darwin  = 30

	// nullFamilyLow is the half of the 4-byte family that holds the value in
	// the capturing host's byte order: a non-zero high half means the value was
	// written little-endian (DLT_NULL is host order; DLT_LOOP is network order).
	nullFamilyLow = 0xffff
	nullHeaderLen = 4
)

// Linux cooked capture (SLL) header layout.
const (
	arphrdEther = 1

	// Packet types, as linux/if_packet.h numbers them.
	sllHost      = 0
	sllBroadcast = 1
	sllMulticast = 2
	sllOtherHost = 3
	sllOutgoing  = 4

	sllAddrLen     = 8
	sllHalenEther  = 6
	ipVersionShift = 4
	ipVersion4     = 4
	ipVersion6     = 6
)

// dissectLink walks the frame from its link layer, which the capture's link
// type names. A capture is not always Ethernet: macOS loopback is DLT_NULL,
// Linux's "any" interface is cooked capture, and some tools write bare IP.
// Assuming Ethernet made those frames read as garbage MACs.
func (d *dissection) dissectLink(link layers.LinkType) {
	// A lookup rather than a switch: the link types worth naming are a handful
	// of the hundreds a capture may declare, and every other one is data.
	readers := map[layers.LinkType]func(){
		layers.LinkTypeEthernet:  d.ethernet,
		layers.LinkTypeNull:      func() { d.loopback(false) },
		layers.LinkTypeLoop:      func() { d.loopback(true) },
		layers.LinkTypeLinuxSLL:  d.sll,
		layers.LinkTypeLinuxSLL2: d.sll2,
		layers.LinkTypeRaw:       d.rawIP,
		layers.LinkTypeIPv4:      d.rawIP,
		layers.LinkTypeIPv6:      d.rawIP,
	}
	if read, ok := readers[link]; ok {
		read()

		return
	}
	d.data(0, len(d.buf))
}

// loopback is BSD's 4-byte address-family header (Wireshark's Null/Loopback).
func (d *dissection) loopback(networkOrder bool) {
	r := newReader(d.buf, 0, len(d.buf))
	fam := r.take(nullHeaderLen)
	if r.short {
		d.malformed(0)

		return
	}
	v := fam.num()
	if !networkOrder && v&nullFamilyLow == 0 {
		v = uint64(binary.LittleEndian.Uint32(fam.b))
	}
	value := strconv.FormatUint(v, decimal)
	d.add(group("Null/Loopback", "null", 0, r.pos,
		fam.node("null.family", "Family: "+named(nullFamilyName(v), value), value)))
	switch v {
	case afINET:
		d.ipv4(r.pos, len(d.buf))
	case afINET6BSD, afINET6FreeBSD, afINET6Darwin:
		d.ipv6(r.pos, len(d.buf))
	default:
		d.data(r.pos, len(d.buf))
	}
}

func nullFamilyName(v uint64) string {
	switch v {
	case afINET:
		return "IP"
	case afINET6BSD, afINET6FreeBSD, afINET6Darwin:
		return "IPv6"
	default:
		return ""
	}
}

// sll is Linux cooked capture v1, what "tcpdump -i any" writes.
func (d *dissection) sll() {
	r := newReader(d.buf, 0, len(d.buf))
	pkt, hatype, halen := r.u16(), r.u16(), r.u16()
	addr, proto := r.take(sllAddrLen), r.u16()
	if r.short {
		d.malformed(0)

		return
	}
	kids := []Node{
		sllPacketTypeNode(pkt),
		sllHatypeNode(hatype),
		numNode(halen, "sll.halen", "Link-layer address length"),
	}
	kids = append(kids, sllAddressNodes(addr, hatype.num(), halen.num())...)
	kids = append(kids, typeNode(proto, "sll.etype", "Protocol"))
	d.add(group("Linux cooked capture v1", "sll", 0, r.pos, kids...))
	d.byEtherType(proto.num(), r.pos, len(d.buf))
}

// sll2 is Linux cooked capture v2: the protocol first, and the interface index.
func (d *dissection) sll2() {
	r := newReader(d.buf, 0, len(d.buf))
	proto, reserved, ifindex := r.u16(), r.u16(), r.u32()
	hatype, pkt, halen := r.u16(), r.u8(), r.u8()
	addr := r.take(sllAddrLen)
	if r.short {
		d.malformed(0)

		return
	}
	kids := []Node{
		typeNode(proto, "sll.etype", "Protocol"),
		reserved.node("sll.reserved", "Reserved: "+hexDigits(reserved.num(), u16Len*hexPerByte),
			hexDigits(reserved.num(), u16Len*hexPerByte)),
		numNode(ifindex, "sll.ifindex", "Interface index"),
		sllHatypeNode(hatype),
		sllPacketTypeNode(pkt),
		numNode(halen, "sll.halen", "Link-layer address length"),
	}
	kids = append(kids, sllAddressNodes(addr, hatype.num(), halen.num())...)
	d.add(group("Linux cooked capture v2", "sll", 0, r.pos, kids...))
	d.byEtherType(proto.num(), r.pos, len(d.buf))
}

// sllAddressNodes splits the 8-byte address slot into the sender's address
// and the unused tail, as Wireshark does for an Ethernet sender.
func sllAddressNodes(addr span, hatype, halen uint64) []Node {
	if hatype != arphrdEther || halen != sllHalenEther {
		return []Node{addr.node("sll.src.other", "Source: "+hexDigits(addr.num(), sllAddrLen*hexPerByte),
			hexDigits(addr.num(), sllAddrLen*hexPerByte))}
	}
	src, unused := addr.first(sllHalenEther), addr.last(sllAddrLen-sllHalenEther)
	text := hexDigits(unused.num(), len(unused.b)*hexPerByte)

	return []Node{
		macNode(src, "sll.src.eth", "Source"),
		unused.node("sll.unused", "Unused: "+text, text),
	}
}

func sllPacketTypeNode(s span) Node {
	v := s.dec()

	return s.node("sll.pkttype", "Packet type: "+named(sllPacketTypeName(s.num()), v), v)
}

func sllPacketTypeName(v uint64) string {
	switch v {
	case sllHost:
		return "Unicast to us"
	case sllBroadcast:
		return "Broadcast"
	case sllMulticast:
		return "Multicast"
	case sllOtherHost:
		return "Unicast to another host"
	case sllOutgoing:
		return "Sent by us"
	default:
		return ""
	}
}

func sllHatypeNode(s span) Node {
	v := s.dec()
	name := ""
	if s.num() == arphrdEther {
		name = "Ethernet"
	}

	return s.node("sll.hatype", "Link-layer address type: "+named(name, v), v)
}

// rawIP is a frame that starts at the IP header; the version nibble says which.
func (d *dissection) rawIP() {
	if len(d.buf) == 0 {
		return
	}
	d.add(group("Raw packet data", "raw", 0, len(d.buf)))
	switch d.buf[0] >> ipVersionShift {
	case ipVersion4:
		d.ipv4(0, len(d.buf))
	case ipVersion6:
		d.ipv6(0, len(d.buf))
	default:
		d.data(0, len(d.buf))
	}
}
