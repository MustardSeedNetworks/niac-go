package packetdecode

import (
	"strconv"
	"strings"
)

// LLDP TLV header: 7 bits of type over 9 bits of length (IEEE 802.1AB).
const (
	lldpTypeShift = 9
	lldpLenMask   = 0x1ff
	lldpTypeMask  = 0xfe00

	lldpEnd         = 0
	lldpChassisID   = 1
	lldpPortID      = 2
	lldpTTL         = 3
	lldpPortDesc    = 4
	lldpSysName     = 5
	lldpSysDesc     = 6
	lldpSysCap      = 7
	lldpMgmtAddr    = 8
	lldpOrgSpecific = 127

	lldpChassisMAC     = 4
	lldpChassisNetAddr = 5
	lldpPortMAC        = 3
	lldpPortNetAddr    = 4
	lldpAddrFamilyIPv4 = 1
	lldpAddrFamilyIPv6 = 2
	lldpOUILen         = 3
)

func lldpTLVName(t uint64) string {
	switch t {
	case lldpEnd:
		return "End of LLDPDU"
	case lldpChassisID:
		return "Chassis Id"
	case lldpPortID:
		return "Port Id"
	case lldpTTL:
		return "Time to Live"
	case lldpPortDesc:
		return "Port Description"
	case lldpSysName:
		return "System Name"
	case lldpSysDesc:
		return "System Description"
	case lldpSysCap:
		return "System Capabilities"
	case lldpMgmtAddr:
		return "Management Address"
	case lldpOrgSpecific:
		return "Organization Specific"
	default:
		return ""
	}
}

// lldpSubtypeName names a chassis or port id subtype, and abbrev is the short
// code Wireshark's Info column uses for it.
func lldpSubtypeName(chassis bool, st uint64) (string, string) {
	chassisNames := [...][2]string{
		{},
		{"Chassis component", "CC"},
		{"Interface alias", "IA"},
		{"Port component", "PC"},
		{"MAC address", "MA"},
		{"Network address", "NA"},
		{"Interface name", "IN"},
		{"Locally assigned", "LA"},
	}
	portNames := [...][2]string{
		{},
		{"Interface alias", "IA"},
		{"Port component", "PC"},
		{"MAC address", "MA"},
		{"Network address", "NA"},
		{"Interface name", "IN"},
		{"Agent circuit ID", "AC"},
		{"Locally assigned", "LA"},
	}
	table := portNames[:]
	if chassis {
		table = chassisNames[:]
	}
	if st < uint64(len(table)) {
		return table[st][0], table[st][1]
	}

	return "", ""
}

// lldpSummary collects what the Info column prints.
type lldpSummary struct {
	chassis, port, ttl, sysName, sysDesc string
}

func (s lldpSummary) String() string {
	parts := []string{s.chassis, s.port, s.ttl}
	if s.sysName != "" {
		parts = append(parts, "SysN="+s.sysName)
	}
	if s.sysDesc != "" {
		parts = append(parts, "SysD="+s.sysDesc)
	}

	// Wireshark ends every field, the last included, with a space.
	return strings.Join(parts, " ") + " "
}

func (d *dissection) lldp(pos, limit int) {
	r := newReader(d.buf, pos, limit)
	var tlvs []Node
	var sum lldpSummary
	fail := -1
	for r.left() > 0 {
		if len(tlvs) >= maxTLVs {
			d.truncated = true

			break
		}
		at := r.pos
		hdr := r.u16()
		typ := hdr.num() >> lldpTypeShift
		val := r.take(int(hdr.num() & lldpLenMask))
		if r.short {
			fail = at

			break
		}
		tlvs = append(tlvs, d.lldpTLV(hdr, typ, val, &sum))
		if typ == lldpEnd {
			break
		}
	}
	end := r.pos
	if fail >= 0 {
		end = fail
	}
	d.add(group("Link Layer Discovery Protocol", "lldp", pos, end, tlvs...))
	d.info = sum.String()
	if fail >= 0 {
		d.malformed(fail)
	}
}

// lldpTLV builds one TLV's subtree: the two header fields, then the content
// the type defines.
func (d *dissection) lldpTLV(hdr span, typ uint64, val span, sum *lldpSummary) Node {
	typText := strconv.FormatUint(typ, decimal)
	kids := []Node{
		hdr.node(
			"lldp.tlv.type",
			bitPattern(hdr.num(), lldpTypeMask, bitsPerU16)+" = TLV Type: "+named(orUnknown(lldpTLVName(typ)), typText),
			typText,
		),
		hdr.node(
			"lldp.tlv.len",
			bitPattern(hdr.num(), lldpLenMask, bitsPerU16)+" = TLV Length: "+strconv.Itoa(len(val.b)),
			strconv.Itoa(len(val.b)),
		),
	}
	label := orUnknown(lldpTLVName(typ))
	vr := newReader(d.buf, val.start, val.end)
	switch typ {
	case lldpChassisID:
		label = d.lldpID(vr, &kids, sum, true, label)
	case lldpPortID:
		label = d.lldpID(vr, &kids, sum, false, label)
	case lldpTTL:
		if secs := vr.u16(); !vr.short {
			kids = append(kids, numNode(secs, "lldp.time_to_live", "Seconds"))
			label = "Time To Live = " + secs.dec() + " sec"
			sum.ttl = secs.dec()
		}
	case lldpPortDesc:
		kids = append(kids, textNode(val, "lldp.port.desc", "Port Description"))
		label = "Port Description = " + clip(val.b)
	case lldpSysName:
		kids = append(kids, textNode(val, "lldp.tlv.system.name", "System Name"))
		label = "System Name = " + clip(val.b)
		sum.sysName = clip(val.b)
	case lldpSysDesc:
		kids = append(kids, textNode(val, "lldp.tlv.system.desc", "System Description"))
		label = "System Description = " + clip(val.b)
		sum.sysDesc = clip(val.b)
	case lldpSysCap:
		if caps, enabled := vr.u16(), vr.u16(); !vr.short {
			kids = append(kids,
				hexNode(caps, "lldp.tlv.system_cap", "Capabilities"),
				hexNode(enabled, "lldp.tlv.enable_system_cap", "Enabled Capabilities"))
		}
	case lldpMgmtAddr:
		kids = append(kids, lldpMgmtNodes(vr)...)
	case lldpOrgSpecific:
		if oui := vr.take(lldpOUILen); !vr.short {
			kids = append(kids, hexNode(oui, "lldp.orgtlv.oui", "Organization Unique Code"))
			label = "Organization Specific - " + hexDigits(oui.num(), lldpOUILen*hexPerByte)
		}
	}

	return group(label, "", hdr.start, val.end, kids...)
}

func orUnknown(name string) string {
	if name == "" {
		return "Unknown"
	}

	return name
}

// lldpID dissects a chassis or port id TLV, which share a subtype + id shape.
func (d *dissection) lldpID(vr *reader, kids *[]Node, sum *lldpSummary, chassis bool, label string) string {
	subtype, id := vr.u8(), vr.rest()
	if vr.short {
		return label
	}
	name, abbrev := lldpSubtypeName(chassis, subtype.num())
	macSubtype, netSubtype := uint64(lldpPortMAC), uint64(lldpPortNetAddr)
	prefix, subField, idField, title := "Port", "lldp.port.subtype", "lldp.port.id", "Port Id"
	if chassis {
		macSubtype, netSubtype = lldpChassisMAC, lldpChassisNetAddr
		prefix, subField, idField, title = "Chassis", "lldp.chassis.subtype", "lldp.chassis.id", "Chassis Id"
	}
	text := octetText(id.b)
	var idNode Node
	switch {
	case subtype.num() == macSubtype && len(id.b) == macLen:
		idNode = macNode(id, idField+".mac", title)
		text = id.mac()
	case subtype.num() == netSubtype && len(id.b) == 1+ipv4Len && id.b[0] == lldpAddrFamilyIPv4:
		text = span{b: id.b[1:]}.ip4()
		idNode = id.node(idField, title+": "+text, text)
	default:
		idNode = id.node(idField, title+": "+text, text)
	}
	*kids = append(*kids,
		subtype.node(subField, title+" Subtype: "+named(name, subtype.dec()), subtype.dec()),
		idNode)

	summary := abbrev + "/" + text
	if chassis {
		sum.chassis = summary
	} else {
		sum.port = summary
	}

	return prefix + " Subtype = " + orUnknown(name) + ", Id: " + text
}

// lldpMgmtNodes decodes a management address TLV's address, leaving the
// interface number and OID unshown.
func lldpMgmtNodes(vr *reader) []Node {
	length, family := vr.u8(), vr.u8()
	if vr.short || length.num() < 1 {
		return nil
	}
	addr := vr.take(length.size() - 1)
	if vr.short {
		return nil
	}
	switch {
	case family.num() == lldpAddrFamilyIPv4 && len(addr.b) == ipv4Len:
		return []Node{ip4Node(addr, "lldp.mgn.addr.ip4", "Management Address")}
	case family.num() == lldpAddrFamilyIPv6 && len(addr.b) == ipv6Len:
		return []Node{ip6Node(addr, "lldp.mgn.addr.ip6", "Management Address")}
	default:
		return nil
	}
}

// CDP TLV types (Cisco) and the header sizes of the protocol.
const (
	cdpTLVHeader = 4

	cdpDeviceID     = 0x0001
	cdpAddresses    = 0x0002
	cdpPortID       = 0x0003
	cdpCapabilities = 0x0004
	cdpSoftware     = 0x0005
	cdpPlatform     = 0x0006
	cdpVTPDomain    = 0x0009
	cdpNativeVLAN   = 0x000a
	cdpDuplex       = 0x000b

	cdpTypeDigits    = 4
	cdpAddrNLPIDIP   = 0xcc
	cdpAddrProtoType = 1
)

func cdpTLVName(t uint64) string {
	switch t {
	case cdpDeviceID:
		return "Device ID"
	case cdpAddresses:
		return "Addresses"
	case cdpPortID:
		return "Port ID"
	case cdpCapabilities:
		return "Capabilities"
	case cdpSoftware:
		return "Software Version"
	case cdpPlatform:
		return "Platform"
	case cdpVTPDomain:
		return "VTP Management Domain"
	case cdpNativeVLAN:
		return "Native VLAN"
	case cdpDuplex:
		return "Duplex"
	default:
		return ""
	}
}

func (d *dissection) cdp(pos, limit int) {
	r := newReader(d.buf, pos, limit)
	version, ttl, sum := r.u8(), r.u8(), r.u16()
	if r.short {
		d.malformed(pos)

		return
	}
	kids := []Node{
		numNode(version, "cdp.version", "Version"),
		ttl.node("cdp.ttl", "TTL: "+ttl.dec()+" seconds", ttl.dec()),
		hexNode(sum, "cdp.checksum", "Checksum"),
	}
	fail := -1
	var info strings.Builder
	tlvCount := 0
	for r.left() > 0 {
		if tlvCount++; tlvCount > maxTLVs {
			d.truncated = true

			break
		}
		at := r.pos
		typ, ln := r.u16(), r.u16()
		size := ln.size()
		if r.short || size < cdpTLVHeader {
			fail = at

			break
		}
		val := r.take(size - cdpTLVHeader)
		if r.short {
			fail = at

			break
		}
		kids = append(kids, d.cdpTLV(at, typ, ln, val, &info))
	}
	end := r.pos
	if fail >= 0 {
		end = fail
	}
	d.add(group("Cisco Discovery Protocol", "cdp", pos, end, kids...))
	d.info = info.String()
	if fail >= 0 {
		d.malformed(fail)
	}
}

func (d *dissection) cdpTLV(at int, typ, ln, val span, info *strings.Builder) Node {
	t := typ.num()
	name := cdpTLVName(t)
	typeNodeCDP := typ.node("cdp.tlv.type", "Type: "+orUnknown(name)+" ("+typ.hex()+")", typ.hex())
	kids := []Node{typeNodeCDP, numNode(ln, "cdp.tlv.len", "Length")}
	label := orUnknown(name) + " (" + typ.hex() + ")"

	text := func(field, title string) {
		kids = append(kids, textNode(val, field, title))
		label = name + ": " + clip(val.b)
	}
	switch t {
	case cdpDeviceID:
		text("cdp.deviceid", "Device ID")
		info.WriteString("Device ID: " + clip(val.b) + "  ")
	case cdpPortID:
		text("cdp.portid", "Sent through Interface")
		info.WriteString("Port ID: " + clip(val.b) + "  ")
	case cdpPlatform:
		text("cdp.platform", "Platform")
	case cdpSoftware:
		text("cdp.software_version", "Software Version")
	case cdpVTPDomain:
		text("cdp.vtp_management_domain", "VTP Management Domain")
	case cdpCapabilities:
		kids = append(kids, hexNode(val, "cdp.capabilities", "Capabilities"))
		label = name
	case cdpNativeVLAN:
		kids = append(kids, numNode(val, "cdp.native_vlan", "Native VLAN"))
		label = name + ": " + val.dec()
	case cdpDuplex:
		duplex := "Half"
		if val.num() != 0 {
			duplex = "Full"
		}
		kids = append(kids, val.node("cdp.duplex", "Duplex: "+duplex, val.dec()))
		label = name + ": " + duplex
	case cdpAddresses:
		kids = append(kids, d.cdpAddresses(val)...)
		label = name
	}

	return group(label, "", at, val.end, kids...)
}

// cdpAddresses lists the IPv4 addresses of an Addresses TLV: a count, then per
// address a protocol type, protocol, and length-prefixed address.
func (d *dissection) cdpAddresses(val span) []Node {
	r := newReader(d.buf, val.start, val.end)
	count := r.u32()
	var kids []Node
	for range count.num() {
		ptype, plen := r.u8(), r.u8()
		proto := r.take(plen.size())
		alen := r.u16()
		addr := r.take(alen.size())
		if r.short {
			return kids
		}
		isIPv4 := ptype.num() == cdpAddrProtoType && len(proto.b) == 1 && proto.b[0] == cdpAddrNLPIDIP
		if isIPv4 && len(addr.b) == ipv4Len {
			kids = append(kids, ip4Node(addr, "cdp.nrgyz.ip_address", "IP address"))
		}
	}

	return kids
}

// STP geometry (IEEE 802.1D / 802.1w). Timers are in units of 1/256 second.
const (
	stpVersionSTP  = 0
	stpVersionRSTP = 2
	stpVersionMST  = 3
	stpTypeConfig  = 0x00
	stpTypeRST     = 0x02
	stpTypeTCN     = 0x80
	stpTimerUnit   = 256
	stpPrioMask    = 0xf000
	stpSysIDMask   = 0x0fff
	stpHexDigits   = 4
)

func stpVersionName(v uint64) string {
	switch v {
	case stpVersionSTP:
		return "Spanning Tree"
	case stpVersionRSTP:
		return "Rapid Spanning Tree"
	case stpVersionMST:
		return "Multiple Spanning Tree"
	default:
		return ""
	}
}

func stpTypeName(t uint64) string {
	switch t {
	case stpTypeConfig:
		return "Configuration"
	case stpTypeRST:
		return "Rapid/Multiple Spanning Tree"
	case stpTypeTCN:
		return "Topology Change Notification"
	default:
		return ""
	}
}

// stpBridgeID splits a bridge identifier into the priority, the system id
// extension and the MAC, rendered as Wireshark's "32768 / 0 / mac".
func stpBridgeID(prio, mac span) (string, string) {
	p := prio.num() & stpPrioMask
	ext := prio.num() & stpSysIDMask
	ps := strconv.FormatUint(p, decimal)
	es := strconv.FormatUint(ext, decimal)

	return ps + " / " + es + " / " + mac.mac(), ps + "/" + es + "/" + mac.mac()
}

// stpTimer shows a timer in seconds, dropping the fraction when there is none.
func stpTimer(s span) string {
	return strconv.FormatFloat(float64(s.num())/stpTimerUnit, 'f', -1, 64)
}

func (d *dissection) stp(pos, limit int) {
	r := newReader(d.buf, pos, limit)
	proto, version, typ := r.u16(), r.u8(), r.u8()
	if r.short {
		d.malformed(pos)

		return
	}
	kids := []Node{
		proto.node("stp.protocol", "Protocol Identifier: "+named("Spanning Tree Protocol", proto.hex()), proto.hex()),
		version.node("stp.version", "Protocol Version Identifier: "+named(stpVersionName(version.num()), version.dec()),
			version.dec()),
		typ.node("stp.type", "BPDU Type: "+named(stpTypeName(typ.num()), typ.hex()), typ.hex()),
	}
	if typ.num() == stpTypeTCN {
		d.info = "Topology Change Notification"
		d.add(group("Spanning Tree Protocol", "stp", pos, r.pos, kids...))

		return
	}

	flags := r.u8()
	rootPrio, rootMAC, cost := r.u16(), r.mac(), r.u32()
	brPrio, brMAC, port := r.u16(), r.mac(), r.u16()
	age, maxAge, hello, fwd := r.u16(), r.u16(), r.u16(), r.u16()
	if r.short {
		d.add(group("Spanning Tree Protocol", "stp", pos, r.pos, kids...))
		d.malformed(r.pos)

		return
	}
	rootShown, rootCompact := stpBridgeID(rootPrio, rootMAC)
	brShown, _ := stpBridgeID(brPrio, brMAC)
	kids = append(kids,
		hexNode(flags, "stp.flags", "BPDU flags"),
		rootMAC.node("stp.root.hw", "Root Identifier: "+rootShown, rootMAC.mac()),
		numNode(cost, "stp.root.cost", "Root Path Cost"),
		brMAC.node("stp.bridge.hw", "Bridge Identifier: "+brShown, brMAC.mac()),
		hexNode(port, "stp.port", "Port identifier"),
		age.node("stp.msg_age", "Message Age: "+stpTimer(age), stpTimer(age)),
		maxAge.node("stp.max_age", "Max Age: "+stpTimer(maxAge), stpTimer(maxAge)),
		hello.node("stp.hello", "Hello Time: "+stpTimer(hello), stpTimer(hello)),
		fwd.node("stp.forward", "Forward Delay: "+stpTimer(fwd), stpTimer(fwd)),
	)
	if v1len := r.u8(); !r.short {
		kids = append(kids, numNode(v1len, "stp.version_1_length", "Version 1 Length"))
	}
	prefix := "Conf."
	if typ.num() == stpTypeRST {
		prefix = "RST."
		if version.num() == stpVersionMST {
			prefix = "MST."
		}
	}
	d.info = prefix + " Root = " + rootCompact + "  Cost = " + cost.dec() + "  Port = " + port.hex()
	d.add(group("Spanning Tree Protocol", "stp", pos, r.pos, kids...))
}
