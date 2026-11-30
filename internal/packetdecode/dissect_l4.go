package packetdecode

import (
	"strconv"
	"strings"
)

// UDP and TCP geometry. TCP's data offset is the top nibble of byte 12 and
// counts 32-bit words; the flags are the low 12 bits of bytes 12-13.
const (
	udpHeaderLen  = 8
	tcpMinHeader  = 20
	tcpWordBytes  = 4
	tcpFlagsMask  = 0x0fff
	tcpFlagsWidth = 12
	tcpFlagsDigit = 3

	tcpFlagFIN = 0x01
	tcpFlagSYN = 0x02
	tcpFlagRST = 0x04
	tcpFlagPSH = 0x08
	tcpFlagACK = 0x10
	tcpFlagURG = 0x20

	portSNMP     = 161
	portSNMPTrap = 162
	portDNS      = 53
	portMDNS     = 5353
)

func (d *dissection) udp(pos, limit int) {
	r := newReader(d.buf, pos, limit)
	sp, dp, ln, sum := r.u16(), r.u16(), r.u16(), r.u16()
	if r.short {
		d.malformed(pos)

		return
	}
	end := limit
	if length := ln.size(); length >= udpHeaderLen && pos+length < limit {
		end = pos + length
	}
	payload := end - r.pos
	d.info = sp.dec() + " → " + dp.dec() + " Len=" + strconv.Itoa(payload)
	d.add(group("User Datagram Protocol, Src Port: "+sp.dec()+", Dst Port: "+dp.dec(), "udp", pos, r.pos,
		numNode(sp, "udp.srcport", "Source Port"),
		numNode(dp, "udp.dstport", "Destination Port"),
		numNode(ln, "udp.length", "Length"),
		hexNode(sum, "udp.checksum", "Checksum"),
	))

	src, dst := sp.num(), dp.num()
	switch {
	case payload <= 0:
	case isPort(src, dst, portSNMP, portSNMPTrap):
		d.snmp(r.pos, end)
	case isPort(src, dst, portDNS, portMDNS):
		d.dns(r.pos, end)
	default:
		d.data(r.pos, end)
	}
}

// isPort reports whether either end of a flow uses one of the service ports.
func isPort(src, dst uint64, ports ...uint64) bool {
	for _, p := range ports {
		if src == p || dst == p {
			return true
		}
	}

	return false
}

// tcpFlagNames lists flags in the order Wireshark prints them: ascending bit
// value, so a SYN/ACK reads "SYN, ACK".
func tcpFlagNames(flags uint64) string {
	var names []string
	for _, f := range []struct {
		bit  uint64
		name string
	}{
		{tcpFlagFIN, "FIN"},
		{tcpFlagSYN, "SYN"},
		{tcpFlagRST, "RST"},
		{tcpFlagPSH, "PSH"},
		{tcpFlagACK, "ACK"},
		{tcpFlagURG, "URG"},
	} {
		if flags&f.bit != 0 {
			names = append(names, f.name)
		}
	}
	if len(names) == 0 {
		return "<None>"
	}

	return strings.Join(names, ", ")
}

// tcpFlagNodes are the per-bit children of tcp.flags. Wireshark compares these
// booleans as 1/0, so that is the Value.
func tcpFlagNodes(flagSpan span, flags uint64) []Node {
	var kids []Node
	for _, f := range []struct {
		bit         uint64
		field, name string
	}{
		{tcpFlagURG, "tcp.flags.urg", "Urgent"},
		{tcpFlagACK, "tcp.flags.ack", "Acknowledgment"},
		{tcpFlagPSH, "tcp.flags.push", "Push"},
		{tcpFlagRST, "tcp.flags.reset", "Reset"},
		{tcpFlagSYN, "tcp.flags.syn", "Syn"},
		{tcpFlagFIN, "tcp.flags.fin", "Fin"},
	} {
		state, value := "Not set", "0"
		if flags&f.bit != 0 {
			state, value = "Set", "1"
		}
		kids = append(kids,
			flagSpan.node(f.field, bitPattern(flags, f.bit, tcpFlagsWidth)+" = "+f.name+": "+state, value))
	}

	return kids
}

func (d *dissection) tcp(pos, limit int) {
	r := newReader(d.buf, pos, limit)
	sp, dp, seq, ack := r.u16(), r.u16(), r.u32(), r.u32()
	offByte, flagByte, win, sum, urg := r.u8(), r.u8(), r.u16(), r.u16(), r.u16()
	hdrLen := int(offByte.num()>>nibbleBits) * tcpWordBytes
	if r.short || hdrLen < tcpMinHeader {
		d.malformed(pos)

		return
	}
	options := r.take(hdrLen - tcpMinHeader)
	if r.short {
		d.malformed(pos)

		return
	}
	segLen := max(limit-r.pos, 0)
	segText := strconv.Itoa(segLen)

	flagSpan := join(offByte, flagByte)
	flags := flagSpan.num() & tcpFlagsMask
	flagHex := "0x" + hexDigits(flags, tcpFlagsDigit)
	flagNames := tcpFlagNames(flags)

	kids := []Node{
		numNode(sp, "tcp.srcport", "Source Port"),
		numNode(dp, "tcp.dstport", "Destination Port"),
		derivedNode(r.pos, "tcp.len", "TCP Segment Len: "+segText, segText),
		seq.node("tcp.seq_raw", "Sequence Number (raw): "+seq.dec(), seq.dec()),
		ack.node("tcp.ack_raw", "Acknowledgment number (raw): "+ack.dec(), ack.dec()),
		offByte.node(
			"tcp.hdr_len",
			bitPattern(offByte.num(), highNibble, byteBits)+" = Header Length: "+strconv.Itoa(hdrLen)+
				" bytes ("+strconv.Itoa(hdrLen/tcpWordBytes)+")",
			strconv.Itoa(hdrLen),
		),
		{
			Label: "Flags: " + flagHex + " (" + flagNames + ")", Field: "tcp.flags", Value: flagHex,
			Start: flagSpan.start, End: flagSpan.end, Children: tcpFlagNodes(flagSpan.last(1), flags),
		},
		numNode(win, "tcp.window_size_value", "Window"),
		hexNode(sum, "tcp.checksum", "Checksum"),
		numNode(urg, "tcp.urgent_pointer", "Urgent Pointer"),
	}
	if len(options.b) > 0 {
		kids = append(kids, options.node("tcp.options", "Options: ("+strconv.Itoa(len(options.b))+" bytes)", ""))
	}
	// Wireshark names the acknowledgment number only when ACK is set.
	acked := ""
	if flags&tcpFlagACK != 0 {
		acked = ", Ack: " + ack.dec()
	}
	d.add(group("Transmission Control Protocol, Src Port: "+sp.dec()+", Dst Port: "+dp.dec()+
		", Seq: "+seq.dec()+acked+", Len: "+segText, "tcp", pos, r.pos, kids...))

	d.info = sp.dec() + " → " + dp.dec() + " [" + tcpFlagNames(flags) + "] Seq=" + seq.dec()
	if flags&tcpFlagACK != 0 {
		d.info += " Ack=" + ack.dec()
	}
	d.info += " Win=" + win.dec() + " Len=" + segText

	d.data(r.pos, limit)
}
