package packetdecode

import "strconv"

// 802.1Q tag control information: priority, drop-eligible bit, VLAN id.
const (
	vlanPriorityMask  = 0xe000
	vlanPriorityShift = 13
	vlanDEIMask       = 0x1000
	vlanDEIShift      = 12
	vlanIDMask        = 0x0fff
	bitsPerU16        = 16
)

// LLC SAPs and the SNAP identifiers NIAC's L2 control protocols ride on.
const (
	llcSAPSNAP   = 0xaa
	llcSAPSTP    = 0x42
	llcControlUI = 0x03
	snapOUICisco = 0x00000c
	snapPIDCDP   = 0x2000
	snapOUILen   = 3
)

func (d *dissection) ethernet() {
	r := newReader(d.buf, 0, len(d.buf))
	dst, src, typ := r.mac(), r.mac(), r.u16()
	if r.short {
		d.malformed(0)

		return
	}
	et := typ.num()
	if et < minEtherType {
		// 802.3: the type field is a length, and LLC follows. CDP and STP
		// travel this way.
		d.add(group("IEEE 802.3 Ethernet", "eth", 0, r.pos,
			macNode(dst, "eth.dst", "Destination"),
			macNode(src, "eth.src", "Source"),
			numNode(typ, "eth.len", "Length")))
		d.llc(r.pos, min(r.pos+int(et), len(d.buf)))

		return
	}
	d.add(group("Ethernet II, Src: "+src.mac()+", Dst: "+dst.mac(), "eth", 0, r.pos,
		macNode(dst, "eth.dst", "Destination"),
		macNode(src, "eth.src", "Source"),
		typeNode(typ, "eth.type", "Type")))
	d.byEtherType(et, r.pos, len(d.buf))
}

func (d *dissection) vlan(pos, limit int) {
	r := newReader(d.buf, pos, limit)
	tci, typ := r.u16(), r.u16()
	if r.short {
		d.malformed(pos)

		return
	}
	v := tci.num()
	pri := (v & vlanPriorityMask) >> vlanPriorityShift
	dei := (v & vlanDEIMask) >> vlanDEIShift
	id := v & vlanIDMask
	priText := strconv.FormatUint(pri, decimal)
	deiText := strconv.FormatUint(dei, decimal)
	idText := strconv.FormatUint(id, decimal)

	deiName := "Ineligible"
	if dei != 0 {
		deiName = "Eligible"
	}
	kids := []Node{
		tci.node("vlan.priority",
			bitPattern(v, vlanPriorityMask, bitsPerU16)+" = Priority: "+named(vlanPriorityName(pri), priText), priText),
		tci.node("vlan.dei", bitPattern(v, vlanDEIMask, bitsPerU16)+" = DEI: "+deiName, deiText),
		tci.node("vlan.id", bitPattern(v, vlanIDMask, bitsPerU16)+" = ID: "+idText, idText),
	}
	inner := typ.num()
	if inner < minEtherType {
		kids = append(kids, numNode(typ, "vlan.len", "Length"))
	} else {
		kids = append(kids, typeNode(typ, "vlan.etype", "Type"))
	}
	d.add(group("802.1Q Virtual LAN, PRI: "+priText+", DEI: "+deiText+", ID: "+idText, "vlan", pos, r.pos, kids...))

	if inner < minEtherType {
		d.llc(r.pos, min(r.pos+int(inner), limit))

		return
	}
	d.byEtherType(inner, r.pos, limit)
}

// vlanPriorityName is IEEE 802.1Q's traffic-class naming for the PCP bits.
func vlanPriorityName(pcp uint64) string {
	names := [...]string{
		"Best Effort (default)", "Background", "Excellent Effort", "Critical Applications",
		"Video, < 100 ms latency and jitter", "Voice, < 10 ms latency and jitter",
		"Internetwork Control", "Network Control",
	}
	if pcp < uint64(len(names)) {
		return names[pcp]
	}

	return ""
}

// llc dissects the LLC header and hands the payload to the protocol its SAPs
// or SNAP id name. Every LLC user NIAC sends is unnumbered, so the control
// field is one byte; that is also why a tagged frame needs no special case
// here, unlike in gopacket.
func (d *dissection) llc(pos, limit int) {
	r := newReader(d.buf, pos, limit)
	dsap, ssap, ctrl := r.u8(), r.u8(), r.u8()
	if r.short {
		d.malformed(pos)

		return
	}
	kids := []Node{
		sapNode(dsap, "llc.dsap", "DSAP"),
		sapNode(ssap, "llc.ssap", "SSAP"),
		ctrl.node("llc.control", "Control field: "+llcControlName(ctrl.num())+"("+ctrl.hex()+")", ctrl.hex()),
	}
	snap := dsap.num() == llcSAPSNAP && ssap.num() == llcSAPSNAP
	var oui, pid span
	if snap {
		oui, pid = r.take(snapOUILen), r.u16()
		if r.short {
			d.malformed(pos)

			return
		}
		kids = append(kids, hexNode(oui, "llc.oui", "Organization Code"), snapPIDNode(oui, pid))
	}
	d.add(group("Logical-Link Control", "llc", pos, r.pos, kids...))

	switch {
	case snap && oui.num() == snapOUICisco && pid.num() == snapPIDCDP:
		d.cdp(r.pos, limit)
	case !snap && dsap.num() == llcSAPSTP && ssap.num() == llcSAPSTP:
		d.stp(r.pos, limit)
	default:
		d.data(r.pos, limit)
	}
}

// ARP opcodes and the hardware/protocol sizes of Ethernet-carried IPv4 ARP.
const (
	arpHWEthernet = 1
	arpRequest    = 1
	arpReply      = 2
)

func arpOpName(op uint64) string {
	switch op {
	case arpRequest:
		return "request"
	case arpReply:
		return "reply"
	default:
		return ""
	}
}

func (d *dissection) arp(pos, limit int) {
	r := newReader(d.buf, pos, limit)
	hwType, protoType := r.u16(), r.u16()
	hwSize, protoSize, op := r.u8(), r.u8(), r.u16()
	if r.short {
		d.malformed(pos)

		return
	}
	hwName := ""
	if hwType.num() == arpHWEthernet {
		hwName = "Ethernet"
	}
	opText := op.dec()
	kids := []Node{
		hwType.node("arp.hw.type", "Hardware type: "+named(hwName, hwType.dec()), hwType.dec()),
		typeNode(protoType, "arp.proto.type", "Protocol type"),
		numNode(hwSize, "arp.hw.size", "Hardware size"),
		numNode(protoSize, "arp.proto.size", "Protocol size"),
		op.node("arp.opcode", "Opcode: "+named(arpOpName(op.num()), opText), opText),
	}
	if hwSize.num() != macLen || protoSize.num() != ipv4Len {
		d.add(group("Address Resolution Protocol", "arp", pos, r.pos, kids...))
		d.data(r.pos, limit)

		return
	}
	sha, spa, tha, tpa := r.mac(), r.ip4(), r.mac(), r.ip4()
	if r.short {
		d.malformed(pos)

		return
	}
	kids = append(kids,
		macNode(sha, "arp.src.hw_mac", "Sender MAC address"),
		ip4Node(spa, "arp.src.proto_ipv4", "Sender IP address"),
		macNode(tha, "arp.dst.hw_mac", "Target MAC address"),
		ip4Node(tpa, "arp.dst.proto_ipv4", "Target IP address"),
	)

	kind := arpOpName(op.num())
	announcement := op.num() == arpRequest && spa.ip4() == tpa.ip4()
	switch {
	case announcement:
		kind = "ARP Announcement"
		d.info = "ARP Announcement for " + spa.ip4()
	case op.num() == arpRequest:
		d.info = "Who has " + tpa.ip4() + "? Tell " + spa.ip4()
	case op.num() == arpReply:
		d.info = spa.ip4() + " is at " + sha.mac()
	default:
		d.info = "ARP opcode " + opText
	}
	label := "Address Resolution Protocol"
	if kind != "" {
		label += " (" + kind + ")"
	}
	d.add(group(label, "arp", pos, r.pos, kids...))
}

// snapPIDNode names the SNAP protocol ID the way Wireshark does: under Cisco's
// OUI the field is llc.cisco_pid and CDP is named, elsewhere it is llc.pid.
func snapPIDNode(oui, pid span) Node {
	if oui.num() != snapOUICisco {
		return hexNode(pid, "llc.pid", "PID")
	}
	label := "PID: " + pid.hex()
	if pid.num() == snapPIDCDP {
		label = "PID: CDP (" + pid.hex() + ")"
	}

	return pid.node("llc.cisco_pid", label, pid.hex())
}

// sapNode names the service access points NIAC's LLC frames use, as Wireshark
// labels them: "DSAP: SNAP (0xaa)".
func sapNode(s span, field, name string) Node {
	v := s.hex()
	label := name + ": " + v
	switch s.num() {
	case llcSAPSNAP:
		label = name + ": SNAP (" + v + ")"
	case llcSAPSTP:
		label = name + ": Spanning Tree BPDU (" + v + ")"
	}

	return s.node(field, label, v)
}

// llcControlName prefixes the one control value NIAC sends, unnumbered
// information, with Wireshark's description of it.
func llcControlName(c uint64) string {
	if c == llcControlUI {
		return "U, func=UI "
	}

	return ""
}
