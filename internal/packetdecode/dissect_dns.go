package packetdecode

import (
	"encoding/binary"
	"slices"
	"strconv"
	"strings"

	"github.com/gopacket/gopacket/layers"
)

// DNS header geometry, flag bits and the name-compression encoding (RFC 1035).
const (
	dnsHeaderLen    = 12
	dnsFlagResponse = 0x8000
	dnsOpcodeMask   = 0x7800
	dnsOpcodeShift  = 11
	dnsRcodeMask    = 0x000f
	dnsPointerMask  = 0xc0
	dnsLabelMask    = 0x3f
	dnsPointerLen   = 2
	dnsMaxHops      = 16
	dnsMaxNameLen   = 255
	dnsHexDigits    = 4

	dnsOpQuery  = 0
	dnsOpIQuery = 1
	dnsOpStatus = 2
	dnsOpNotify = 4
	dnsOpUpdate = 5

	dnsRcodeNoError  = 0
	dnsRcodeFormErr  = 1
	dnsRcodeServFail = 2
	dnsRcodeNXDomain = 3
	dnsRcodeNotImp   = 4
	dnsRcodeRefused  = 5
)

func dnsOpName(op uint64) string {
	switch op {
	case dnsOpQuery:
		return "Standard query"
	case dnsOpIQuery:
		return "Inverse query"
	case dnsOpStatus:
		return "Server status request"
	case dnsOpNotify:
		return "Notify"
	case dnsOpUpdate:
		return "Update"
	default:
		return "Opcode " + strconv.FormatUint(op, decimal)
	}
}

func dnsRcodeName(rc uint64) string {
	switch rc {
	case dnsRcodeNoError:
		return "No error"
	case dnsRcodeFormErr:
		return "Format error"
	case dnsRcodeServFail:
		return "Server failure"
	case dnsRcodeNXDomain:
		return "No such name"
	case dnsRcodeNotImp:
		return "Not implemented"
	case dnsRcodeRefused:
		return "Refused"
	default:
		return "Error " + strconv.FormatUint(rc, decimal)
	}
}

// dnsTypeName and dnsClassName borrow gopacket's tables and report "" for what
// it does not know, so the label falls back to the bare number.
func dnsTypeName(t span) string {
	if len(t.b) != u16Len {
		return ""
	}
	if n := layers.DNSType(binary.BigEndian.Uint16(t.b)).String(); n != "Unknown" {
		return n
	}

	return ""
}

func dnsClassName(c span) string {
	if len(c.b) != u16Len {
		return ""
	}
	if n := layers.DNSClass(binary.BigEndian.Uint16(c.b)).String(); n != "Unknown" {
		return n
	}

	return ""
}

// dnsParser walks a message's four record sections. fail is the offset where
// the walk gave up, or -1.
type dnsParser struct {
	d    *dissection
	r    *reader
	msg  int
	fail int
	// questions and answers feed the Info column.
	questions, answers []string
}

// nameStep is what one byte of a domain name encodes.
type nameStep int

const (
	stepLabel nameStep = iota
	stepPointer
	stepRoot
	stepBad
)

// step decodes the name element at cur: a length-prefixed label, a compression
// pointer (next is the offset it points at), or the root terminator.
func (p *dnsParser) step(cur int) (nameStep, int, string) {
	if cur < 0 || cur >= p.r.limit {
		return stepBad, 0, ""
	}
	buf := p.d.buf
	l := int(buf[cur])
	switch {
	case l == 0:
		return stepRoot, cur + 1, ""
	case l&dnsPointerMask == dnsPointerMask:
		if cur+1 >= p.r.limit {
			return stepBad, 0, ""
		}

		// A pointer must point strictly backwards, which also makes a loop
		// impossible: each jump lands before the last one.
		target := p.msg + ((l&dnsLabelMask)<<byteBits | int(buf[cur+1]))
		if target >= cur {
			return stepBad, 0, ""
		}

		return stepPointer, target, ""
	case l&dnsPointerMask != 0 || cur+1+l > p.r.limit:
		return stepBad, 0, ""
	default:
		return stepLabel, cur + 1 + l, string(buf[cur+1 : cur+1+l])
	}
}

// name reads a possibly compressed domain name at the reader. Pointers are
// followed from the start of the message with a hop limit, since a hostile
// capture can point a name at itself.
func (p *dnsParser) name() (string, span, bool) {
	start := p.r.pos
	var labels []string
	cur, total, hops := start, 0, 0
	// resume is where the reader continues: just past the first pointer, or
	// past the root label if the name never jumps.
	resume := -1
	for {
		kind, next, label := p.step(cur)
		switch kind {
		case stepLabel:
			total += len(label) + 1
			if total > dnsMaxNameLen {
				return "", span{}, false
			}
			labels = append(labels, label)
		case stepPointer:
			if resume < 0 {
				resume = cur + dnsPointerLen
			}
			hops++
			if hops > dnsMaxHops {
				return "", span{}, false
			}
		case stepRoot:
			if resume < 0 {
				resume = next
			}
			p.r.pos = resume
			name := strings.Join(labels, ".")
			if name == "" {
				name = "<Root>"
			}

			return name, span{b: p.d.buf[start:resume], start: start, end: resume}, true
		case stepBad:
			return "", span{}, false
		}
		cur = next
	}
}

func (p *dnsParser) setFail(at int) {
	if p.fail < 0 {
		p.fail = at
	}
}

func (p *dnsParser) question() (Node, bool) {
	at := p.r.pos
	name, nameSpan, ok := p.name()
	typ, class := p.r.u16(), p.r.u16()
	if !ok || p.r.short {
		p.setFail(at)

		return Node{}, false
	}
	typeName, className := dnsTypeName(typ), dnsClassName(class)
	p.questions = append(p.questions, orNum(typeName, typ.dec())+" "+name)

	return group(name+": type "+orNum(typeName, typ.dec())+", class "+orNum(className, class.dec()), "", at, p.r.pos,
		nameSpan.node("dns.qry.name", "Name: "+name, name),
		typ.node("dns.qry.type", "Type: "+named(typeName, typ.dec()), typ.dec()),
		class.node("dns.qry.class", "Class: "+className+" (0x"+hexDigits(class.num(), dnsHexDigits)+")", class.dec()),
	), true
}

// orNum prefers the name and falls back to the number.
func orNum(name, number string) string {
	if name != "" {
		return name
	}

	return number
}

// record parses one resource record. text is what the Info column shows after
// the record's type.
func (p *dnsParser) record() (Node, bool) {
	at := p.r.pos
	name, nameSpan, ok := p.name()
	typ, class, ttl, rdlen := p.r.u16(), p.r.u16(), p.r.u32(), p.r.u16()
	rdata := p.r.take(rdlen.size())
	if !ok || p.r.short {
		p.setFail(at)

		return Node{}, false
	}
	typeName, className := dnsTypeName(typ), dnsClassName(class)
	kids := []Node{
		nameSpan.node("dns.resp.name", "Name: "+name, name),
		typ.node("dns.resp.type", "Type: "+named(typeName, typ.dec()), typ.dec()),
		class.node("dns.resp.class", "Class: "+className+" (0x"+hexDigits(class.num(), dnsHexDigits)+")", class.dec()),
		ttl.node("dns.resp.ttl", "Time to live: "+ttl.dec(), ttl.dec()),
		rdlen.node("dns.resp.len", "Data length: "+rdlen.dec(), rdlen.dec()),
	}
	rdNode, text := p.rdata(typ.num(), rdata)
	if rdNode.Field != "" {
		kids = append(kids, rdNode)
	}
	label := name + ": type " + orNum(typeName, typ.dec()) + ", class " + orNum(className, class.dec())
	info := orNum(typeName, typ.dec())
	if text != "" {
		label += ", " + text
		info += " " + text[strings.LastIndexByte(text, ' ')+1:]
	}
	p.answers = append(p.answers, info)

	return group(label, "", at, p.r.pos, kids...), true
}

// rdata decodes the record types a resolver query commonly returns; the rest
// are shown by length only.
func (p *dnsParser) rdata(typ uint64, rdata span) (Node, string) {
	switch typ {
	case uint64(layers.DNSTypeA):
		if len(rdata.b) == ipv4Len {
			return ip4Node(rdata, "dns.a", "Address"), "addr " + rdata.ip4()
		}
	case uint64(layers.DNSTypeAAAA):
		if len(rdata.b) == ipv6Len {
			return ip6Node(rdata, "dns.aaaa", "AAAA Address"), "addr " + rdata.ip6()
		}
	case uint64(layers.DNSTypeCNAME):
		return p.nameRData(rdata, "dns.cname", "CNAME", "cname")
	case uint64(layers.DNSTypeNS):
		return p.nameRData(rdata, "dns.ns", "Name Server", "ns")
	case uint64(layers.DNSTypePTR):
		return p.nameRData(rdata, "dns.ptr.domain_name", "Domain Name", "domain")
	}

	return Node{}, ""
}

func (p *dnsParser) nameRData(rdata span, field, title, word string) (Node, string) {
	nr := &dnsParser{d: p.d, r: newReader(p.d.buf, rdata.start, p.r.limit), msg: p.msg, fail: -1}
	name, _, ok := nr.name()
	if !ok {
		return Node{}, ""
	}

	return rdata.node(field, title+": "+name, name), word + " " + name
}

// section parses count items and groups them under label; the group has no
// field, like Wireshark's "Queries" and "Answers" headers.
func (p *dnsParser) section(label string, count uint64, item func() (Node, bool)) (Node, bool) {
	start := p.r.pos
	var kids []Node
	for i := range count {
		if i >= maxRecords {
			p.d.truncated = true

			return group(label, "", start, p.r.pos, kids...), false
		}
		n, ok := item()
		if !ok {
			return group(label, "", start, p.r.pos, kids...), false
		}
		kids = append(kids, n)
	}

	return group(label, "", start, p.r.pos, kids...), true
}

func (d *dissection) dns(pos, limit int) {
	r := newReader(d.buf, pos, limit)
	id, flags := r.u16(), r.u16()
	qd, an, ns, ar := r.u16(), r.u16(), r.u16(), r.u16()
	if r.short {
		d.malformed(pos)

		return
	}
	d.proto = protoDNS

	f := flags.num()
	response := f&dnsFlagResponse != 0
	opText := dnsOpName((f & dnsOpcodeMask) >> dnsOpcodeShift)
	kind, flagText := "query", opText
	infoPrefix := opText
	if response {
		kind = "response"
		rcode := dnsRcodeName(f & dnsRcodeMask)
		flagText = opText + " response, " + rcode
		infoPrefix = opText + " response"
		if f&dnsRcodeMask != dnsRcodeNoError {
			infoPrefix += " 0x" + hexDigits(id.num(), dnsHexDigits) + " " + rcode
		} else {
			infoPrefix += " 0x" + hexDigits(id.num(), dnsHexDigits)
		}
	} else {
		infoPrefix += " 0x" + hexDigits(id.num(), dnsHexDigits)
	}
	kids := []Node{
		id.node("dns.id", "Transaction ID: "+id.hex(), id.hex()),
		flags.node("dns.flags", "Flags: "+flags.hex()+" "+flagText, flags.hex()),
		numNode(qd, "dns.count.queries", "Questions"),
		numNode(an, "dns.count.answers", "Answer RRs"),
		numNode(ns, "dns.count.auth_rr", "Authority RRs"),
		numNode(ar, "dns.count.add_rr", "Additional RRs"),
	}

	p := &dnsParser{d: d, r: r, msg: pos, fail: -1}
	sections := []struct {
		label string
		count uint64
		item  func() (Node, bool)
	}{
		{"Queries", qd.num(), p.question},
		{"Answers", an.num(), p.record},
		{"Authoritative nameservers", ns.num(), p.record},
		{"Additional records", ar.num(), p.record},
	}
	for _, s := range sections {
		if s.count == 0 {
			continue
		}
		n, ok := p.section(s.label, s.count, s.item)
		kids = append(kids, n)
		if !ok {
			break
		}
	}

	var info infoBuilder
	info.add(infoPrefix)
	for _, text := range slices.Concat(p.questions, p.answers) {
		info.add(" " + text)
	}
	d.info = info.String()
	end := r.pos
	if p.fail >= 0 {
		end = p.fail
	}
	d.add(group("Domain Name System ("+kind+")", "dns", pos, end, kids...))
	if p.fail >= 0 {
		d.malformed(p.fail)
	}
}
