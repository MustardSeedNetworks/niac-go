package packetdecode

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gopacket/gopacket/layers"
)

// Limits on what one frame may cost to dissect and to show. A capture is
// untrusted input: without them a crafted frame (thousands of tiny TLVs, a
// name that points at itself, ten thousand declared records) makes the tree
// and the Info text grow with the attacker's input rather than the frame.
const (
	// maxTreeNodes is the node budget for a whole frame's tree. A busy frame
	// (LLDP with every optional TLV, DNS with answers) is well under 100.
	maxTreeNodes = 512
	// maxInfoBytes caps the Info column, as Wireshark truncates its own.
	maxInfoBytes = 256
	// maxDisplayBytes caps a string copied from the wire into a label or value.
	maxDisplayBytes = 256
	// maxRecords caps DNS records per section, and SNMP varbinds.
	maxRecords = 64
	// maxTLVs caps LLDP and CDP TLVs per frame.
	maxTLVs = 128

	ellipsis = "\u2026"
)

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
	// truncated records that a limit cut the dissection short.
	truncated bool
}

func dissect(buf []byte, link layers.LinkType) dissection {
	d := dissection{buf: buf}
	d.dissectLink(link)
	d.enforceBudget()
	d.info = capText(d.info, maxInfoBytes)

	return d
}

// enforceBudget is the one place the node budget is applied, so no dissector
// can forget it: whatever the walk built, the tree that leaves has at most
// maxTreeNodes nodes, and a marker says when it was cut.
func (d *dissection) enforceBudget() {
	left := maxTreeNodes - 1 // reserve room for the marker
	var cut bool
	d.tree = trimNodes(d.tree, &left, &cut)
	if cut || d.truncated {
		d.tree = append(d.tree, Node{
			Label: "[Dissection truncated: node budget reached]",
			Field: "_ws.expert",
			Start: len(d.buf),
			End:   len(d.buf),
		})
	}
}

// trimNodes copies nodes depth first until the budget runs out.
func trimNodes(nodes []Node, left *int, cut *bool) []Node {
	out := make([]Node, 0, len(nodes))
	for _, n := range nodes {
		if *left <= 0 {
			*cut = true

			break
		}
		*left--
		n.Children = trimNodes(n.Children, left, cut)
		out = append(out, n)
	}

	return out
}

// capText limits s to max bytes, cutting on a rune boundary and marking the cut.
func capText(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}

	return s[:cut] + ellipsis
}

// clip is capText for wire bytes.
func clip(b []byte) string {
	if len(b) <= maxDisplayBytes {
		return string(b)
	}

	return capText(string(b[:min(len(b), maxDisplayBytes+utf8.UTFMax)]), maxDisplayBytes)
}

// infoBuilder accumulates Info text without growing past the cap, so a loop
// over attacker-controlled records costs a bounded amount.
type infoBuilder struct{ sb strings.Builder }

func (b *infoBuilder) add(s string) {
	if b.sb.Len() < maxInfoBytes {
		b.sb.WriteString(s)
	}
}

func (b *infoBuilder) String() string { return capText(b.sb.String(), maxInfoBytes) }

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
		return "802.1 Link Layer Discovery Protocol (LLDP)"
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
