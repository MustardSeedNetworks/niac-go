package packetdecode

import "strconv"

// EtherTypes the dissector follows, as the wire spells them.
const (
	etherTypeIPv4 = 0x0800
	etherTypeARP  = 0x0806
	etherTypeVLAN = 0x8100
	etherTypeIPv6 = 0x86dd
	etherTypeLLDP = 0x88cc
	etherTypeQinQ = 0x88a8
)

// Protocol labels the dissector assigns to the application layer.
const (
	protoSNMP = "SNMP"
	protoDNS  = "DNS"
)

const malformedField = "_ws.malformed"

// dissection is the result of walking one frame: the Wireshark-style tree, the
// Info-column text of the innermost layer that has any, and the application
// protocol the walk recognised.
//
// It reads the frame bytes itself rather than gopacket's layer objects because
// the tree needs the offset of every field, which gopacket does not keep, and
// because gopacket cannot chain Dot1Q into LLC (see decodeTaggedLLC) -- a walk
// that owns the cursor has no such seam.
type dissection struct {
	buf   []byte
	tree  []Node
	info  string
	proto string
	// ttl is the IPv4 TTL or IPv6 hop limit, which Wireshark repeats in the
	// ICMP echo Info line.
	ttl string
}

func dissect(buf []byte) dissection {
	d := dissection{buf: buf}
	d.ethernet()

	return d
}

func (d *dissection) add(n Node) { d.tree = append(d.tree, n) }

// malformed marks everything from start to the end of the frame as bytes the
// dissector could not make sense of, the way Wireshark's expert item does.
func (d *dissection) malformed(start int) {
	d.add(Node{Label: "[Malformed Packet]", Field: malformedField, Start: start, End: len(d.buf)})
}

// data covers undissected payload.
func (d *dissection) data(pos, limit int) {
	limit = min(limit, len(d.buf))
	if limit <= pos {
		return
	}
	d.add(Node{
		Label: "Data (" + strconv.Itoa(limit-pos) + " bytes)",
		Field: "data",
		Start: pos,
		End:   limit,
	})
}

func etherName(et uint64) string {
	switch et {
	case etherTypeIPv4:
		return "IPv4"
	case etherTypeIPv6:
		return "IPv6"
	case etherTypeARP:
		return "ARP"
	case etherTypeVLAN, etherTypeQinQ:
		return "802.1Q Virtual LAN"
	case etherTypeLLDP:
		return "LLDP"
	default:
		return ""
	}
}

// typeNode shows an EtherType the way Wireshark does: the name, then the
// hex, with the hex alone when the dissector does not know the protocol.
func typeNode(s span, field, name string) Node {
	v := s.hex()

	return s.node(field, name+": "+named(etherName(s.num()), v), v)
}

func (d *dissection) byEtherType(et uint64, pos, limit int) {
	switch et {
	case etherTypeIPv4:
		d.ipv4(pos, limit)
	case etherTypeIPv6:
		d.ipv6(pos, limit)
	case etherTypeARP:
		d.arp(pos, limit)
	case etherTypeVLAN, etherTypeQinQ:
		d.vlan(pos, limit)
	case etherTypeLLDP:
		d.lldp(pos, limit)
	default:
		d.data(pos, limit)
	}
}
