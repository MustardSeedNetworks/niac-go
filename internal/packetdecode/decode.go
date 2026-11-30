// Package packetdecode turns raw Ethernet frames into the field set both packet
// surfaces render: the live inspector's SSE stream and the uploaded-capture
// analyzer.
//
// It exists because those two had separate decoders that disagreed. The live
// path handled 802.1Q, STP, CDP, LLDP, LLC and SNAP -- including the tagged-LLC
// case gopacket cannot chain on its own -- while the analyzer handled DNS and
// named a protocol by its well-known port. A frame that the inspector called
// "STP" the analyzer called "Unknown", and the pcapng an operator exported from
// the inspector did not read back the way it had just been shown (niac#1798,
// P1c-11). One decoder, so both surfaces agree by construction.
//
// Output keys are the SSE wire spelling (snake_case); the analyzer projects
// them onto its own struct. That direction was chosen deliberately: the live
// stream's shape is the one a browser is already parsing, so making the
// analyzer follow it changes nothing a user is looking at today.
package packetdecode

import (
	"strconv"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
)

// ipv4Len is the byte length of an IPv4 protocol address.
const ipv4Len = 4

// dot1qLLCMinPayload is a length field plus a minimal LLC header.
const dot1qLLCMinPayload = 5

// minEtherType is the first value that is an EtherType rather than a length.
const minEtherType = 0x0600

// Enrich does a best-effort gopacket decode of buf, a frame of the given link
// type, and writes the decoded fields into out. Decode errors are swallowed: the caller still has the raw
// bytes, and a frame NIAC cannot name is better shown unnamed than dropped.
//
// The flat keys (protocol, addresses, ports) come from gopacket; the "tree" and
// the Wireshark-worded "summary" come from dissect, which owns the byte
// offsets. Both read the same frame, so they cannot disagree about what it is.
func Enrich(out map[string]any, buf []byte, link layers.LinkType) {
	if len(buf) == 0 {
		return
	}
	packet := gopacket.NewPacket(buf, link, gopacket.NoCopy)

	if ethLayer := packet.Layer(layers.LayerTypeEthernet); ethLayer != nil {
		if eth, ok := ethLayer.(*layers.Ethernet); ok {
			out["src_mac"] = eth.SrcMAC.String()
			out["dst_mac"] = eth.DstMAC.String()
		}
	}

	enrichVLAN(out, packet)
	enrichNetworkLayer(out, packet)
	enrichTransportLayer(out, packet)

	d := dissect(buf, link)
	out["tree"] = d.tree
	if d.info != "" {
		out["summary"] = d.info
	}
	// A real dissection of the payload beats the port guess: it only fires for
	// a message that parsed, so a non-standard port still gets the right name.
	if d.proto != "" {
		out["protocol"] = d.proto
	}

	enrichApplicationLayer(out, packet)
	enrichLinkLayer(out, packet)
}

// enrichApplicationLayer names the application protocol above TCP/UDP.
//
// The live stream reported "UDP 161->1234" for an SNMP GET and "UDP 68->67" for
// a DHCP offer: correct, and useless to anyone reading a NIAC capture, since
// those are the two protocols NIAC exists to answer. The analyzer already named
// them by port and decoded DNS; folding that in here is what makes the two
// surfaces agree, and it is a straight improvement for the live one.
//
// Runs after the transport layer, whose ports it reads, and only ever refines a
// TCP/UDP label into something more specific.
func enrichApplicationLayer(out map[string]any, packet gopacket.Packet) {
	proto, _ := out["protocol"].(string)
	if proto != "TCP" && proto != "UDP" {
		return
	}

	// A port number alone does not make a TCP segment that protocol. The
	// three-way handshake and bare ACKs on port 80 carry no application data,
	// and both tcpdump and Wireshark show those as TCP, reserving the
	// application name for segments that actually carry payload. Labelling them
	// HTTP made a NIAC capture disagree with tcpdump on the first three rows of
	// every conversation. UDP has no such handshake, so its ports always name it.
	if proto == "TCP" && !tcpCarriesPayload(packet) {
		return
	}

	src, _ := out["source_port"].(uint16)
	dst, _ := out["dest_port"].(uint16)
	named := protocolByPort(src, dst)
	if named == "" {
		return
	}
	out["protocol"] = named
}

// tcpCarriesPayload reports whether the segment has application bytes.
func tcpCarriesPayload(packet gopacket.Packet) bool {
	l := packet.Layer(layers.LayerTypeTCP)
	if l == nil {
		return false
	}
	tcp, ok := l.(*layers.TCP)

	return ok && len(tcp.Payload) > 0
}

// wellKnownPorts names the protocols NIAC simulates or a tester is likely to
// look for. Destination is checked first: for a request that is the service,
// which is the name an operator scans the list for.
//
//nolint:gochecknoglobals // a lookup table, read-only after init.
var wellKnownPorts = map[uint16]string{
	20: "FTP-DATA", 21: "FTP", 22: "SSH", 23: "Telnet", 25: "SMTP",
	53: "DNS", 67: "DHCP", 68: "DHCP", 80: "HTTP", 110: "POP3",
	123: "NTP", 137: "NetBIOS", 138: "NetBIOS", 139: "NetBIOS", 143: "IMAP",
	161: "SNMP", 162: "SNMP", 443: "HTTPS", 445: "SMB", 514: "Syslog",
	546: "DHCPv6", 547: "DHCPv6", 993: "IMAPS", 995: "POP3S", 3306: "MySQL",
	3389: "RDP", 5353: "mDNS", 5432: "PostgreSQL", 6379: "Redis",
	8080: "HTTP-Alt", 8443: "HTTPS-Alt",
}

// protocolByPort names a well-known service, or "" when neither port is one.
func protocolByPort(src, dst uint16) string {
	if name, ok := wellKnownPorts[dst]; ok {
		return name
	}
	if name, ok := wellKnownPorts[src]; ok {
		return name
	}

	return ""
}

// enrichVLAN records an 802.1Q tag when the frame carries one.
func enrichVLAN(out map[string]any, packet gopacket.Packet) {
	l := packet.Layer(layers.LayerTypeDot1Q)
	if l == nil {
		return
	}
	dot1q, ok := l.(*layers.Dot1Q)
	if !ok {
		return
	}
	out["vlan_tag"] = dot1q.VLANIdentifier
}

// enrichLinkLayer names the L2 control protocols NIAC itself emits.
//
// Nothing here was decoded before: enrichNetworkLayer and
// enrichTransportLayer only ever tested IPv4/IPv6/ARP and TCP/UDP/ICMP, so a
// tagged STP BPDU — exactly what NIAC puts on a trunk — fell through every
// branch and kept the "Unknown" default. gopacket's chain for one of these is
// Ethernet → Dot1Q → LLC → STP, and none of those four layer types was ever
// queried (D16).
//
// Runs last and only fills a protocol still marked Unknown, so it can never
// override a real L3/L4 classification.
func enrichLinkLayer(out map[string]any, packet gopacket.Packet) {
	if out["protocol"] != "Unknown" {
		return
	}
	// gopacket cannot chain past Dot1Q into LLC: Dot1Q.NextLayerType() hands its
	// inner value to EthernetType.LayerType(), and unlike the Ethernet decoder
	// that mapping has no "< 0x0600 means a length, so this is LLC" branch. A
	// tagged LLC frame therefore decodes as Dot1Q → Payload and every layer
	// lookup below misses. Re-decode the tag's payload as LLC by hand.
	if inner := taggedLLCProtocol(packet); inner != "" {
		out["protocol"] = inner

		return
	}

	switch {
	case packet.Layer(layers.LayerTypeSTP) != nil:
		out["protocol"] = "STP"
	case packet.Layer(layers.LayerTypeCiscoDiscovery) != nil:
		out["protocol"] = "CDP"
	case packet.Layer(layers.LayerTypeLinkLayerDiscovery) != nil:
		out["protocol"] = "LLDP"
	case packet.Layer(layers.LayerTypeSNAP) != nil:
		out["protocol"] = "SNAP"
	case packet.Layer(layers.LayerTypeLLC) != nil:
		out["protocol"] = "LLC"
	}
}

// enrichNetworkLayer sets source/dest IP and the L3 protocol label.
func enrichNetworkLayer(out map[string]any, packet gopacket.Packet) {
	if l := packet.Layer(layers.LayerTypeIPv4); l != nil {
		if ip, ok := l.(*layers.IPv4); ok {
			out["source_ip"] = ip.SrcIP.String()
			out["dest_ip"] = ip.DstIP.String()
			out["protocol"] = "IPv4"
		}
		return
	}
	if l := packet.Layer(layers.LayerTypeIPv6); l != nil {
		if ip, ok := l.(*layers.IPv6); ok {
			out["source_ip"] = ip.SrcIP.String()
			out["dest_ip"] = ip.DstIP.String()
			out["protocol"] = "IPv6"
		}
		return
	}
	if l := packet.Layer(layers.LayerTypeARP); l != nil {
		out["protocol"] = "ARP"
		enrichARP(out, l)
	}
}

// enrichARP adds source/dest IPv4 keys for an ARP layer if the
// addresses are well-formed.
func enrichARP(out map[string]any, l gopacket.Layer) {
	arp, ok := l.(*layers.ARP)
	if !ok {
		return
	}
	if len(arp.SourceProtAddress) == ipv4Len {
		out["source_ip"] = ipv4String(arp.SourceProtAddress)
	}
	if len(arp.DstProtAddress) == ipv4Len {
		out["dest_ip"] = ipv4String(arp.DstProtAddress)
	}
}

// enrichTransportLayer sets ports and the L4 protocol label.
func enrichTransportLayer(out map[string]any, packet gopacket.Packet) {
	if l := packet.Layer(layers.LayerTypeTCP); l != nil {
		if tcp, ok := l.(*layers.TCP); ok {
			out["source_port"] = uint16(tcp.SrcPort)
			out["dest_port"] = uint16(tcp.DstPort)
			out["protocol"] = "TCP"
		}

		return
	}
	if l := packet.Layer(layers.LayerTypeUDP); l != nil {
		if udp, ok := l.(*layers.UDP); ok {
			out["source_port"] = uint16(udp.SrcPort)
			out["dest_port"] = uint16(udp.DstPort)
			out["protocol"] = "UDP"
		}

		return
	}
	if packet.Layer(layers.LayerTypeICMPv4) != nil {
		out["protocol"] = "ICMP"

		return
	}
	if packet.Layer(layers.LayerTypeICMPv6) != nil {
		out["protocol"] = "ICMPv6"
	}
}

// taggedLLCProtocol names the control protocol inside an 802.1Q tag, or "" if
// the frame is not tagged LLC.
func taggedLLCProtocol(packet gopacket.Packet) string {
	l := packet.Layer(layers.LayerTypeDot1Q)
	if l == nil {
		return ""
	}
	dot1q, ok := l.(*layers.Dot1Q)
	if !ok {
		return ""
	}

	return decodeTaggedLLC(uint16(dot1q.Type), l.LayerPayload())
}

// decodeTaggedLLC decodes an 802.1Q tag's payload as LLC and names the control
// protocol it carries. Returns "" when the tag does not carry LLC.
//
// innerType is the Dot1Q header's own type field, which holds a *length* rather
// than an EtherType when it is below 0x0600 — that is what marks the payload as
// LLC. gopacket already consumed those two bytes, so payload starts at the LLC
// header itself.
func decodeTaggedLLC(innerType uint16, payload []byte) string {
	if innerType >= minEtherType || len(payload) < dot1qLLCMinPayload {
		return ""
	}
	inner := gopacket.NewPacket(payload, layers.LayerTypeLLC, gopacket.NoCopy)
	switch {
	case inner.Layer(layers.LayerTypeSTP) != nil:
		return "STP"
	case inner.Layer(layers.LayerTypeCiscoDiscovery) != nil:
		return "CDP"
	case inner.Layer(layers.LayerTypeSNAP) != nil:
		return "SNAP"
	case inner.Layer(layers.LayerTypeLLC) != nil:
		return "LLC"
	}

	return ""
}

// ipv4String formats a 4-byte IPv4 address as dotted-quad. Avoids a
// net.IP allocation on the hot path.
func ipv4String(b []byte) string {
	return strconv.Itoa(int(b[0])) + "." +
		strconv.Itoa(int(b[1])) + "." +
		strconv.Itoa(int(b[2])) + "." +
		strconv.Itoa(int(b[3]))
}
