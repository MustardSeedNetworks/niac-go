package packetdecode

import (
	"strconv"
	"strings"
)

// IP protocol numbers the dissector follows or names.
const (
	ipProtoICMP   = 1
	ipProtoIGMP   = 2
	ipProtoTCP    = 6
	ipProtoUDP    = 17
	ipProtoIPv6   = 41
	ipProtoRouter = 43
	ipProtoFrag   = 44
	ipProtoGRE    = 47
	ipProtoESP    = 50
	ipProtoAH     = 51
	ipProtoICMPv6 = 58
	ipProtoDstOpt = 60
	ipProtoOSPF   = 89
	ipProtoVRRP   = 112
	ipProtoHopOpt = 0
)

// IPv4 header geometry and flag bits.
const (
	ipv4Version    = 4
	ipv4MinHeader  = 20
	ipv4WordBytes  = 4
	ipv4IHLMask    = 0x0f
	ipv4FlagsShift = 13
	ipv4FragMask   = 0x1fff
	// The three flag bits sit at the top of their byte; Wireshark shows them there.
	ipv4FlagsInByte   = 5
	ipv4FlagsByteMask = 0xe0
	ipv4FlagDF        = 0x2
	ipv4FlagMF        = 0x1
	ipv4FragUnit      = 8
	ipv4IDHexDigits   = 4
)

// IPv6 header geometry.
const (
	ipv6Version      = 6
	ipv6HeaderLen    = 40
	ipv6VersionShift = 28
	ipv6ClassShift   = 20
	ipv6ClassMask    = 0xff
	ipv6FlowMask     = 0xfffff
	ipv6ClassDigits  = 2
	ipv6FlowDigits   = 5
	ipv6ExtUnit      = 8
	ipv6FragOffShift = 3
)

func ipProtoName(p uint64) string {
	switch p {
	case ipProtoICMP:
		return "ICMP"
	case ipProtoIGMP:
		return "IGMP"
	case ipProtoTCP:
		return "TCP"
	case ipProtoUDP:
		return "UDP"
	case ipProtoIPv6:
		return "IPv6"
	case ipProtoGRE:
		return "GRE"
	case ipProtoESP:
		return "ESP"
	case ipProtoAH:
		return "AH"
	case ipProtoICMPv6:
		return "ICMPv6"
	case ipProtoOSPF:
		return "OSPF"
	case ipProtoVRRP:
		return "VRRP"
	case ipProtoHopOpt:
		return "IPv6 Hop-by-Hop Option"
	case ipProtoRouter:
		return "Routing Header for IPv6"
	case ipProtoFrag:
		return "Fragment Header for IPv6"
	case ipProtoDstOpt:
		return "Destination Options for IPv6"
	default:
		return ""
	}
}

func (d *dissection) byIPProto(p uint64, pos, limit int) {
	switch p {
	case ipProtoICMP:
		d.icmp(pos, limit)
	case ipProtoICMPv6:
		d.icmpv6(pos, limit)
	case ipProtoTCP:
		d.tcp(pos, limit)
	case ipProtoUDP:
		d.udp(pos, limit)
	default:
		d.data(pos, limit)
	}
}

func ipv4FlagsText(flags uint64) string {
	text := "Flags: 0x" + strconv.FormatUint(flags, hexBase)
	if flags&ipv4FlagDF != 0 {
		text += ", Don't fragment"
	}
	if flags&ipv4FlagMF != 0 {
		text += ", More fragments"
	}

	return text
}

func (d *dissection) ipv4(pos, limit int) {
	r := newReader(d.buf, pos, limit)
	vihl, tos, tlen := r.u8(), r.u8(), r.u16()
	id, ffo := r.u16(), r.u16()
	ttl, proto, sum := r.u8(), r.u8(), r.u16()
	src, dst := r.ip4(), r.ip4()
	hdrLen := int(vihl.num()&ipv4IHLMask) * ipv4WordBytes
	if r.short || vihl.num()>>nibbleBits != ipv4Version || hdrLen < ipv4MinHeader {
		d.malformed(pos)

		return
	}
	options := r.take(hdrLen - ipv4MinHeader)
	if r.short {
		d.malformed(pos)

		return
	}
	d.ttl = ttl.dec()

	flags := ffo.num() >> ipv4FlagsShift
	frag := (ffo.num() & ipv4FragMask) * ipv4FragUnit
	idHex := "0x" + hexDigits(id.num(), ipv4IDHexDigits)
	kids := []Node{
		vihl.node(
			"ip.version",
			bitPattern(vihl.num(), highNibble, byteBits)+" = Version: "+strconv.Itoa(ipv4Version),
			strconv.Itoa(ipv4Version),
		),
		vihl.node(
			"ip.hdr_len",
			bitPattern(vihl.num(), lowNibble, byteBits)+" = Header Length: "+strconv.Itoa(hdrLen)+
				" bytes ("+strconv.Itoa(hdrLen/ipv4WordBytes)+")",
			strconv.Itoa(hdrLen),
		),
		hexNode(tos, "ip.dsfield", "Differentiated Services Field"),
		numNode(tlen, "ip.len", "Total Length"),
		id.node("ip.id", "Identification: "+idHex+" ("+id.dec()+")", id.dec()),
		ffo.first(1).
			node("ip.flags", bitPattern(flags<<ipv4FlagsInByte, ipv4FlagsByteMask, byteBits)+" = "+ipv4FlagsText(flags), "0x"+strconv.FormatUint(flags, hexBase)),
		ffo.node(
			"ip.frag_offset",
			bitPattern(ffo.num(), ipv4FragMask, bitsPerU16)+" = Fragment Offset: "+strconv.FormatUint(frag, decimal),
			strconv.FormatUint(frag, decimal),
		),
		numNode(ttl, "ip.ttl", "Time to Live"),
		proto.node("ip.proto", "Protocol: "+named(ipProtoName(proto.num()), proto.dec()), proto.dec()),
		hexNode(sum, "ip.checksum", "Header Checksum"),
		ip4Node(src, "ip.src", "Source Address"),
		ip4Node(dst, "ip.dst", "Destination Address"),
	}
	if len(options.b) > 0 {
		kids = append(kids, options.node("ip.options", "Options: ("+strconv.Itoa(len(options.b))+" bytes)", ""))
	}
	d.add(group("Internet Protocol Version 4, Src: "+src.ip4()+", Dst: "+dst.ip4(), "ip", pos, r.pos, kids...))

	// Total Length bounds the datagram; anything after it is Ethernet padding.
	end := limit
	if total := tlen.size(); total >= hdrLen && pos+total < limit {
		end = pos + total
	}
	if frag != 0 {
		d.data(r.pos, end)

		return
	}
	d.byIPProto(proto.num(), r.pos, end)
}

func (d *dissection) ipv6(pos, limit int) {
	r := newReader(d.buf, pos, limit)
	b0, b1, b23 := r.u8(), r.u8(), r.u16()
	plen, nxt, hlim := r.u16(), r.u8(), r.u8()
	src, dst := r.ip6(), r.ip6()
	vtc := join(join(b0, b1), b23)
	if r.short || vtc.num()>>ipv6VersionShift != ipv6Version {
		d.malformed(pos)

		return
	}
	d.ttl = hlim.dec()

	flow := join(b1, b23)
	classVal := (vtc.num() >> ipv6ClassShift) & ipv6ClassMask
	flowVal := vtc.num() & ipv6FlowMask
	kids := []Node{
		b0.node(
			"ipv6.version",
			bitPattern(b0.num(), highNibble, byteBits)+" = Version: "+strconv.Itoa(ipv6Version),
			strconv.Itoa(ipv6Version),
		),
		vtc.node(
			"ipv6.tclass",
			bitPattern(
				vtc.num(),
				ipv6ClassMask<<ipv6ClassShift,
				bitsPerU32,
			)+" = Traffic Class: 0x"+hexDigits(
				classVal,
				ipv6ClassDigits,
			),
			"0x"+hexDigits(classVal, ipv6ClassDigits),
		),
		flow.node(
			"ipv6.flow",
			bitPattern(
				flow.num(),
				ipv6FlowMask,
				len(flow.b)*byteBits,
			)+" = Flow Label: 0x"+hexDigits(
				flowVal,
				ipv6FlowDigits,
			),
			"0x"+hexDigits(flowVal, ipv6FlowDigits),
		),
		numNode(plen, "ipv6.plen", "Payload Length"),
		nxt.node("ipv6.nxt", "Next Header: "+named(ipProtoName(nxt.num()), nxt.dec()), nxt.dec()),
		numNode(hlim, "ipv6.hlim", "Hop Limit"),
		ip6Node(src, "ipv6.src", "Source Address"),
		ip6Node(dst, "ipv6.dst", "Destination Address"),
	}
	d.add(group("Internet Protocol Version 6, Src: "+src.ip6()+", Dst: "+dst.ip6(), "ipv6", pos, r.pos, kids...))

	end := limit
	if payload := plen.size(); payload > 0 && r.pos+payload < limit {
		end = r.pos + payload
	}
	if next, at, ok := d.ipv6Extensions(nxt.num(), r.pos, end); ok {
		d.byIPProto(next, at, end)
	}
}

// ipv6Extensions steps over the extension headers between the fixed header and
// the transport, giving each a node, and reports where the transport starts.
// It returns false when there is no transport to dissect: a non-first fragment
// (its bytes are shown as data) or a truncated header.
func (d *dissection) ipv6Extensions(next uint64, at, end int) (uint64, int, bool) {
	for {
		var field string
		switch next {
		case ipProtoHopOpt:
			field = "ipv6.hopopts"
		case ipProtoRouter:
			field = "ipv6.routing"
		case ipProtoFrag:
			field = "ipv6.fraghdr"
		case ipProtoDstOpt:
			field = "ipv6.dstopts"
		default:
			return next, at, true
		}
		r := newReader(d.buf, at, end)
		nh, lenByte := r.u8(), r.u8()
		size := (lenByte.size() + 1) * ipv6ExtUnit
		fragOffset := uint64(0)
		if next == ipProtoFrag {
			size = ipv6ExtUnit
			fragOffset = join(r.u8(), r.u8()).num() >> ipv6FragOffShift
		}
		if r.short || at+size > end {
			d.malformed(at)

			return 0, at, false
		}
		d.add(group(ipProtoName(next), field, at, at+size))
		at += size
		next = nh.num()
		if fragOffset != 0 {
			d.data(at, end)

			return 0, at, false
		}
	}
}

// ICMP echo and the codes of the types a tester meets daily.
const (
	icmpEchoReply       = 0
	icmpUnreachable     = 3
	icmpSourceQuench    = 4
	icmpRedirect        = 5
	icmpEchoRequest     = 8
	icmpTimeExceeded    = 11
	icmpParamProblem    = 12
	icmpEchoIDHexDigits = 4
	icmpv6EchoRequest   = 128
	icmpv6EchoReply     = 129
	icmpv6RouterSol     = 133
	icmpv6RouterAdv     = 134
	icmpv6NeighborSol   = 135
	icmpv6NeighborAdv   = 136
	icmpv6Unreachable   = 1
	icmpv6TimeExceeded  = 3
	byteSwapShift       = 8
	byteMask            = 0xff
)

func icmpTypeName(t uint64) string {
	switch t {
	case icmpEchoReply:
		return "Echo (ping) reply"
	case icmpUnreachable:
		return "Destination unreachable"
	case icmpSourceQuench:
		return "Source quench (flow control)"
	case icmpRedirect:
		return "Redirect"
	case icmpEchoRequest:
		return "Echo (ping) request"
	case icmpTimeExceeded:
		return "Time-to-live exceeded"
	case icmpParamProblem:
		return "Parameter problem"
	default:
		return ""
	}
}

func icmpCodeName(t, c uint64) string {
	switch t {
	case icmpUnreachable:
		names := [...]string{
			"Network unreachable", "Host unreachable", "Protocol unreachable", "Port unreachable",
			"Fragmentation needed", "Source route failed",
		}
		if c < uint64(len(names)) {
			return names[c]
		}
	case icmpTimeExceeded:
		if c == 0 {
			return "Time to live exceeded in transit"
		}
		if c == 1 {
			return "Fragment reassembly time exceeded"
		}
	}

	return ""
}

func icmpv6TypeName(t uint64) string {
	switch t {
	case icmpv6EchoRequest:
		return "Echo (ping) request"
	case icmpv6EchoReply:
		return "Echo (ping) reply"
	case icmpv6RouterSol:
		return "Router Solicitation"
	case icmpv6RouterAdv:
		return "Router Advertisement"
	case icmpv6NeighborSol:
		return "Neighbor Solicitation"
	case icmpv6NeighborAdv:
		return "Neighbor Advertisement"
	case icmpv6Unreachable:
		return "Destination Unreachable"
	case icmpv6TimeExceeded:
		return "Time Exceeded"
	default:
		return ""
	}
}

// icmpEchoInfoWidth is the column Wireshark pads an echo type name to.
const icmpEchoInfoWidth = 21

func swap16(v uint64) uint64 { return (v&byteMask)<<byteSwapShift | v>>byteSwapShift }

// echoNodes are the identifier and sequence fields, which Wireshark shows with
// both the decimal and the on-wire hex.
func echoNodes(id, seq span, idField, seqField string) []Node {
	return []Node{
		id.node(idField, "Identifier (BE): "+id.dec()+" ("+id.hex()+")", id.dec()),
		seq.node(seqField, "Sequence Number (BE): "+seq.dec()+" ("+seq.hex()+")", seq.dec()),
	}
}

func (d *dissection) icmp(pos, limit int) {
	r := newReader(d.buf, pos, limit)
	typ, code, sum := r.u8(), r.u8(), r.u16()
	if r.short {
		d.malformed(pos)

		return
	}
	t, c := typ.num(), code.num()
	typeName, codeName := icmpTypeName(t), icmpCodeName(t, c)
	kids := []Node{
		typ.node("icmp.type", "Type: "+named(typeName, typ.dec()), typ.dec()),
		code.node("icmp.code", "Code: "+code.dec()+nameSuffix(codeName), code.dec()),
		hexNode(sum, "icmp.checksum", "Checksum"),
	}
	d.info = icmpInfo(t, c, typeName, codeName)
	if t == icmpEchoReply || t == icmpEchoRequest {
		id, seq := r.u16(), r.u16()
		if !r.short {
			kids = append(kids, echoNodes(id, seq, "icmp.ident", "icmp.seq")...)
			// Wireshark pads the type name to one width, so request and reply
			// rows line up: "request  id=" and "reply    id=".
			d.info = typeName + strings.Repeat(" ", max(1, icmpEchoInfoWidth-len(typeName))) +
				"id=0x" + hexDigits(id.num(), icmpEchoIDHexDigits) +
				", seq=" + seq.dec() + "/" + strconv.FormatUint(swap16(seq.num()), decimal) + ", ttl=" + d.ttl
		}
	}
	if rest := r.rest(); len(rest.b) > 0 {
		kids = append(kids, rest.node("data", "Data ("+strconv.Itoa(len(rest.b))+" bytes)", ""))
	}
	d.add(group("Internet Control Message Protocol", "icmp", pos, r.pos, kids...))
}

// nameSuffix renders " (name)" or nothing.
func nameSuffix(name string) string {
	if name == "" {
		return ""
	}

	return " (" + name + ")"
}

func icmpInfo(t, c uint64, typeName, codeName string) string {
	switch {
	case typeName == "":
		return "Type=" + strconv.FormatUint(t, decimal) + " Code=" + strconv.FormatUint(c, decimal)
	case codeName == "":
		return typeName
	default:
		return typeName + " (" + codeName + ")"
	}
}

func (d *dissection) icmpv6(pos, limit int) {
	r := newReader(d.buf, pos, limit)
	typ, code, sum := r.u8(), r.u8(), r.u16()
	if r.short {
		d.malformed(pos)

		return
	}
	t := typ.num()
	typeName := icmpv6TypeName(t)
	kids := []Node{
		typ.node("icmpv6.type", "Type: "+named(typeName, typ.dec()), typ.dec()),
		numNode(code, "icmpv6.code", "Code"),
		hexNode(sum, "icmpv6.checksum", "Checksum"),
	}
	d.info = typeName
	if typeName == "" {
		d.info = "Type=" + typ.dec() + " Code=" + code.dec()
	}
	if t == icmpv6EchoRequest || t == icmpv6EchoReply {
		id, seq := r.u16(), r.u16()
		if !r.short {
			kids = append(kids, echoNodes(id, seq, "icmpv6.echo.identifier", "icmpv6.echo.sequence_number")...)
			d.info = typeName + " id=0x" + hexDigits(id.num(), icmpEchoIDHexDigits) +
				", seq=" + seq.dec() + ", hop limit=" + d.ttl
		}
	}
	if rest := r.rest(); len(rest.b) > 0 {
		kids = append(kids, rest.node("data", "Data ("+strconv.Itoa(len(rest.b))+" bytes)", ""))
	}
	d.add(group("Internet Control Message Protocol v6", "icmpv6", pos, r.pos, kids...))
}
