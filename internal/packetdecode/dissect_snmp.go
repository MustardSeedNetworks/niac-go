package packetdecode

import (
	"encoding/hex"
	"strconv"
	"strings"
)

// BER tags (X.690) and the SNMP application types layered on them (RFC 3416).
const (
	berInteger     = 0x02
	berOctetString = 0x04
	berNull        = 0x05
	berOID         = 0x06
	berSequence    = 0x30
	berIPAddress   = 0x40
	berCounter32   = 0x41
	berGauge32     = 0x42
	berTimeTicks   = 0x43
	berOpaque      = 0x44
	berCounter64   = 0x46
	berNoSuchObj   = 0x80
	berNoSuchInst  = 0x81
	berEndOfMIB    = 0x82

	berContextClass = 0xe0
	berPDUBase      = 0xa0
	berLongForm     = 0x80
	berSignBit      = 0x80
	berByteRange    = 256
	berLenMask      = 0x7f
	berMaxLenBytes  = 4
	berSubIDMore    = 0x80
	berSubIDMask    = 0x7f
	berSubIDBits    = 7
	berSubIDMax     = 1 << (berUint64Bits - berSubIDBits)
	berUint64Bits   = 64

	oidFirstArcSpan  = 40
	oidSecondArcBase = 80

	snmpVersion1  = 0
	snmpVersion2c = 1
	snmpVersion2u = 2
	snmpVersion3  = 3

	snmpPDUGetBulk = 5
	snmpPDUTrapV1  = 4

	// maxOIDBytes bounds an encoded OID; RFC 3416 allows 128 sub-identifiers.
	maxOIDBytes = 256

	printableMin = 0x20
	printableMax = 0x7e
)

// berTLV is one decoded BER element. all covers tag, length and value, which is
// what a subtree line (a PDU, a varbind) spans; val is the content alone, which
// is what Wireshark highlights for a leaf field (checked against tshark PDML).
type berTLV struct {
	tag byte
	all span
	val span
}

func (r *reader) tlv() (berTLV, bool) {
	start := r.pos
	tag, first := r.u8(), r.u8()
	if r.short {
		return berTLV{}, false
	}
	n := first.size()
	if n&berLongForm != 0 {
		// Indefinite length (0x80) is not valid in SNMP, and more than four
		// length bytes is a frame this dissector will not trust.
		count := n & berLenMask
		if count == 0 || count > berMaxLenBytes {
			r.short = true

			return berTLV{}, false
		}
		n = r.take(count).size()
	}
	val := r.take(n)
	if r.short {
		return berTLV{}, false
	}

	return berTLV{
		tag: tag.b[0],
		all: span{b: r.buf[start:r.pos], start: start, end: r.pos},
		val: val,
	}, true
}

// berInt reads a two's-complement INTEGER.
func berInt(b []byte) int64 {
	if len(b) == 0 {
		return 0
	}
	v := int64(b[0])
	if b[0]&berSignBit != 0 {
		v -= berByteRange
	}
	for _, c := range b[1:] {
		v = v<<byteBits | int64(c)
	}

	return v
}

func oidString(b []byte) (string, bool) {
	var sb strings.Builder
	var sub uint64
	first := true
	if len(b) > maxOIDBytes {
		return "", false
	}
	for i, c := range b {
		if sub >= berSubIDMax {
			return "", false
		}
		sub = sub<<berSubIDBits | uint64(c&berSubIDMask)
		if c&berSubIDMore != 0 {
			if i == len(b)-1 {
				return "", false
			}

			continue
		}
		if first {
			switch {
			case sub < oidFirstArcSpan:
				sb.WriteString("0." + strconv.FormatUint(sub, decimal))
			case sub < oidSecondArcBase:
				sb.WriteString("1." + strconv.FormatUint(sub-oidFirstArcSpan, decimal))
			default:
				sb.WriteString("2." + strconv.FormatUint(sub-oidSecondArcBase, decimal))
			}
			first = false
		} else {
			sb.WriteString("." + strconv.FormatUint(sub, decimal))
		}
		sub = 0
	}

	return sb.String(), true
}

// octetText shows an OCTET STRING as text when every byte prints, hex when not.
func octetText(b []byte) string {
	if len(b) > maxDisplayBytes {
		return octetText(b[:maxDisplayBytes]) + ellipsis
	}
	if !printableText(b) {
		return hex.EncodeToString(b)
	}

	return string(b)
}

func printableText(b []byte) bool {
	for _, c := range b {
		if c < printableMin || c > printableMax {
			return false
		}
	}

	return true
}

func snmpVersionName(v int64) string {
	switch v {
	case snmpVersion1:
		return "v1"
	case snmpVersion2c:
		return "v2c"
	case snmpVersion2u:
		return "v2u"
	case snmpVersion3:
		return "v3"
	default:
		return ""
	}
}

func snmpPDUName(idx int) string {
	names := [...]string{
		"get-request", "get-next-request", "get-response", "set-request", "trap",
		"getBulkRequest", "informRequest", "snmpV2-trap", "report",
	}
	if idx >= 0 && idx < len(names) {
		return names[idx]
	}

	return "unknown"
}

func snmpErrorName(v int64) string {
	names := [...]string{
		"noError", "tooBig", "noSuchName", "badValue", "readOnly", "genErr", "noAccess", "wrongType",
		"wrongLength", "wrongEncoding", "wrongValue", "noCreation", "inconsistentValue",
		"resourceUnavailable", "commitFailed", "undoFailed", "authorizationError", "notWritable",
		"inconsistentName",
	}
	if v >= 0 && v < int64(len(names)) {
		return names[v]
	}

	return ""
}

func snmpGenericTrapName(v int64) string {
	names := [...]string{
		"coldStart", "warmStart", "linkDown", "linkUp", "authenticationFailure", "egpNeighborLoss",
		"enterpriseSpecific",
	}
	if v >= 0 && v < int64(len(names)) {
		return names[v]
	}

	return ""
}

// snmpParser builds the SNMP subtree. fail is the offset of the element the
// walk could not decode, or -1; what was decoded before it stays in the tree.
type snmpParser struct {
	buf  []byte
	fail int
	pdu  string
	oids []string
	// truncated is set when the varbind cap cut the list short.
	truncated bool
}

// next reads one element from r, recording where it failed.
func (p *snmpParser) next(r *reader) (berTLV, bool) {
	at := r.pos
	t, ok := r.tlv()
	if !ok {
		p.setFail(at)
	}

	return t, ok
}

func (p *snmpParser) setFail(at int) {
	if p.fail < 0 {
		p.fail = at
	}
}

// expect reads an element and requires its tag.
func (p *snmpParser) expect(r *reader, tag byte) (berTLV, bool) {
	at := r.pos
	t, ok := p.next(r)
	if ok && t.tag != tag {
		p.setFail(at)

		return t, false
	}

	return t, ok
}

func (p *snmpParser) body(t berTLV) *reader { return newReader(p.buf, t.val.start, t.val.end) }

func (d *dissection) snmp(pos, limit int) {
	d.proto = protoSNMP
	p := &snmpParser{buf: d.buf, fail: -1}
	r := newReader(d.buf, pos, limit)
	var kids []Node
	end := limit
	if msg, ok := p.expect(r, berSequence); ok {
		kids = p.message(msg)
		end = msg.all.end
	}
	if p.fail >= 0 {
		end = p.fail
	}
	d.truncated = d.truncated || p.truncated
	d.add(group("Simple Network Management Protocol", "snmp", pos, end, kids...))
	switch {
	case p.pdu == "SNMPv3":
		d.info = p.pdu
	case p.pdu != "":
		var info infoBuilder
		info.add(p.pdu)
		for _, oid := range p.oids {
			info.add(" " + oid)
		}
		d.info = info.String()
	}
	if p.fail >= 0 {
		d.malformed(p.fail)
	}
}

func (p *snmpParser) message(msg berTLV) []Node {
	r := p.body(msg)
	ver, ok := p.expect(r, berInteger)
	if !ok {
		return nil
	}
	v := berInt(ver.val.b)
	vText := strconv.FormatInt(v, decimal)
	kids := []Node{ver.val.node("snmp.version", "version: "+named(snmpVersionName(v), vText), vText)}
	if v == snmpVersion3 {
		// Authentication and privacy parameters are not decoded, and with
		// privacy on the scoped PDU is ciphertext, so there is nothing
		// further to walk.
		p.pdu = "SNMPv3"

		return append(kids, Node{
			Label: "msgGlobalData / encrypted or USM payload not dissected",
			Start: r.pos, End: msg.all.end,
		})
	}
	comm, ok := p.expect(r, berOctetString)
	if !ok {
		return kids
	}
	text := octetText(comm.val.b)
	kids = append(kids, comm.val.node(fieldSNMPCommunity, "community: "+text, text))

	pdu, ok := p.next(r)
	if !ok {
		return kids
	}

	if data, found := p.dataNode(pdu); found {
		kids = append(kids, data)
	}

	return kids
}

// dataNode is the PDU: a "data: get-request (0)" choice whose one child is the
// PDU body, as Wireshark nests it.
func (p *snmpParser) dataNode(t berTLV) (Node, bool) {
	if t.tag&berContextClass != berPDUBase {
		p.setFail(t.all.start)

		return Node{}, false
	}
	idx := int(t.tag - berPDUBase)
	name := snmpPDUName(idx)
	idxText := strconv.Itoa(idx)
	p.pdu = name

	var fields []Node
	switch idx {
	case snmpPDUTrapV1:
		fields = p.trapV1(t)
	default:
		fields = p.requestFields(t, idx == snmpPDUGetBulk)
	}

	data := group("data: "+name+" ("+idxText+")", "snmp.data", t.all.start, t.all.end,
		group(name, "", t.all.start, t.all.end, fields...),
	)
	data.Value = idxText

	return data, true
}

// intNode reads an INTEGER field of a PDU.
func (p *snmpParser) intNode(r *reader, field, name string, names func(int64) string) (Node, bool) {
	t, ok := p.expect(r, berInteger)
	if !ok {
		return Node{}, false
	}
	v := berInt(t.val.b)
	text := strconv.FormatInt(v, decimal)

	return t.val.node(field, name+": "+named(names(v), text), text), true
}

func noNames(int64) string { return "" }

// requestFields covers every PDU with the request-id / status / index header:
// the get, set, response, inform and v2 trap family, and getBulk, which reuses
// the two status slots for its repetition counts.
func (p *snmpParser) requestFields(t berTLV, bulk bool) []Node {
	r := p.body(t)
	second, third := "error-status", "error-index"
	secondField, thirdField := "snmp.error_status", "snmp.error_index"
	secondNames := snmpErrorName
	if bulk {
		second, third = "non-repeaters", "max-repetitions"
		secondField, thirdField = "snmp.non_repeaters", "snmp.max_repetitions"
		secondNames = noNames
	}
	var kids []Node
	for _, f := range []struct {
		field, name string
		names       func(int64) string
	}{
		{"snmp.request_id", "request-id", noNames},
		{secondField, second, secondNames},
		{thirdField, third, noNames},
	} {
		n, found := p.intNode(r, f.field, f.name, f.names)
		if !found {
			return kids
		}
		kids = append(kids, n)
	}

	return p.appendVarbinds(r, kids)
}

// trapV1 is the SNMPv1 Trap-PDU, whose layout shares nothing with the others.
func (p *snmpParser) trapV1(t berTLV) []Node {
	r := p.body(t)
	var kids []Node
	ent, ok := p.expect(r, berOID)
	if !ok {
		return kids
	}
	oid, ok := oidString(ent.val.b)
	if !ok {
		p.setFail(ent.all.start)

		return kids
	}
	kids = append(kids, ent.val.node("snmp.enterprise", "enterprise: "+oid, oid))

	agent, ok := p.expect(r, berIPAddress)
	if !ok {
		return kids
	}
	kids = append(kids, ip4Node(agent.val, "snmp.agent_addr", "agent-addr"))

	for _, f := range []struct {
		field, name string
		names       func(int64) string
	}{
		{"snmp.generic_trap", "generic-trap", snmpGenericTrapName},
		{"snmp.specific_trap", "specific-trap", noNames},
	} {
		n, found := p.intNode(r, f.field, f.name, f.names)
		if !found {
			return kids
		}
		kids = append(kids, n)
	}
	stamp, ok := p.expect(r, berTimeTicks)
	if !ok {
		return kids
	}
	kids = append(kids, stamp.val.node("snmp.time_stamp", "time-stamp: "+stamp.val.dec(), stamp.val.dec()))

	return p.appendVarbinds(r, kids)
}

func (p *snmpParser) appendVarbinds(r *reader, kids []Node) []Node {
	list, ok := p.expect(r, berSequence)
	if !ok {
		return kids
	}
	lr := p.body(list)
	var items []Node
	for lr.left() > 0 {
		if len(items) >= maxRecords {
			p.truncated = true

			break
		}
		vb, found := p.expect(lr, berSequence)
		if !found {
			break
		}
		item, complete := p.varbind(vb)
		items = append(items, item)
		if !complete {
			break
		}
	}

	return append(kids, group("variable-bindings: "+strconv.Itoa(len(items))+" items", "",
		list.all.start, list.all.end, items...))
}

func (p *snmpParser) varbind(vb berTLV) (Node, bool) {
	r := p.body(vb)
	nameTLV, ok := p.expect(r, berOID)
	if !ok {
		return Node{}, false
	}
	oid, ok := oidString(nameTLV.val.b)
	if !ok {
		p.setFail(nameTLV.all.start)

		return Node{}, false
	}
	p.oids = append(p.oids, oid)
	nameNode := nameTLV.val.node("snmp.name", "Object Name: "+oid+isoOID(oid), oid)

	val, ok := p.next(r)
	if !ok {
		return group(oid, "", vb.all.start, vb.all.end, nameNode), false
	}
	valNode, text := valueNode(val)

	return group(oid+": "+text, "", vb.all.start, vb.all.end, nameNode, valNode), true
}

// valueNode names a varbind value by its BER/SMI type and returns the text the
// varbind's own label shows.
func valueNode(t berTLV) (Node, string) {
	var field, kind, text, value string
	switch t.tag {
	case berNull:
		field, kind = "snmp.value.null", "Null"
	case berInteger:
		field, kind, value = "snmp.value.int", "Integer32", strconv.FormatInt(berInt(t.val.b), decimal)
	case berOctetString:
		field, kind, value = "snmp.value.octets", "OctetString", octetText(t.val.b)
		if printableText(t.val.b) {
			// Wireshark quotes a printable string value, not a hex one.
			label := "Value (OctetString): \"" + value + "\""

			return t.val.node(field, label, value), value
		}
	case berOID:
		oid, ok := oidString(t.val.b)
		if !ok {
			return Node{Label: "Value (OID): malformed", Start: t.all.start, End: t.all.end}, "malformed"
		}
		field, kind, value = "snmp.value.oid", "OID", oid
	case berIPAddress:
		field, kind, value = "snmp.value.ipv4", "IpAddress", t.val.ip4()
	case berCounter32:
		field, kind, value = "snmp.value.counter", "Counter32", t.val.dec()
	case berGauge32:
		field, kind, value = "snmp.value.g32", "Gauge32", t.val.dec()
	case berTimeTicks:
		field, kind, value = "snmp.value.timeticks", "Timeticks", t.val.dec()
	case berOpaque:
		field, kind, value = "snmp.value.octets", "Opaque", octetText(t.val.b)
	case berCounter64:
		field, kind, value = "snmp.value.counter64", "Counter64", t.val.dec()
	case berNoSuchObj:
		field, kind = "snmp.noSuchObject", "noSuchObject"
	case berNoSuchInst:
		field, kind = "snmp.noSuchInstance", "noSuchInstance"
	case berEndOfMIB:
		field, kind = "snmp.endOfMibView", "endOfMibView"
	default:
		field, kind = "snmp.value.unknown", "tag 0x"+hexDigits(uint64(t.tag), hexPerByte)
	}
	text = value
	label := "Value (" + kind + ")"
	if value != "" {
		label += ": " + value
	} else {
		text = label
	}

	return t.val.node(field, label, value), text
}

// isoOID is the symbolic form Wireshark shows beside an OID, with its first
// arc named: 1.3.6.1.2.1.1.1.0 (iso.3.6.1.2.1.1.1.0).
func isoOID(oid string) string {
	rest, ok := strings.CutPrefix(oid, "1.")
	if !ok {
		return ""
	}

	return " (iso." + rest + ")"
}
