package packetdecode_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/packetdecode"
)

func TestTreeLayersInFrameOrder(t *testing.T) {
	tests := []struct {
		frame string
		want  string
	}{
		{"arpRequest", "eth,arp"},
		{"icmpEchoRequest", "eth,ip,icmp"},
		{"snmpGet", "eth,ip,udp,snmp"},
		{"lldp", "eth,lldp"},
		{"cdp", "eth,llc,cdp"},
		{"taggedSYN", "eth,vlan,ip,tcp"},
		{"dnsQuery", "eth,ip,udp,dns"},
		{"ipv6UDP", "eth,ipv6,udp,data"},
		{"stp", "eth,llc,stp"},
	}
	for _, tt := range tests {
		t.Run(tt.frame, func(t *testing.T) {
			got := strings.Join(layerFields(treeOf(t, decode(t, frameBytes(t, tt.frame)))), ",")
			if got != tt.want {
				t.Errorf("layers = %s, want %s", got, tt.want)
			}
		})
	}
}

// Every offset below was checked against the frame by hand: a field's span is
// what the hex pane highlights when its row is selected.
func TestTreeFieldValuesAndOffsets(t *testing.T) {
	tests := []struct {
		frame, field, value string
		start, end          int
	}{
		{"arpRequest", "eth.type", "0x0806", 12, 14},
		{"arpRequest", "arp.opcode", "1", 20, 22},
		{"arpRequest", "arp.src.hw_mac", "02:00:00:00:00:01", 22, 28},
		{"arpRequest", "arp.src.proto_ipv4", "192.0.2.1", 28, 32},
		{"arpRequest", "arp.dst.proto_ipv4", "192.0.2.10", 38, 42},
		{"arpReply", "arp.opcode", "2", 20, 22},

		{"icmpEchoRequest", "ip.ttl", "64", 22, 23},
		{"icmpEchoRequest", "ip.proto", "1", 23, 24},
		{"icmpEchoRequest", "ip.src", "192.0.2.1", 26, 30},
		{"icmpEchoRequest", "ip.checksum", "0xf6b5", 24, 26},
		{"icmpEchoRequest", "icmp.type", "8", 34, 35},
		{"icmpEchoRequest", "icmp.ident", "1", 38, 40},
		{"icmpEchoRequest", "icmp.seq", "1", 40, 42},
		{"icmpEchoReply", "icmp.type", "0", 34, 35},

		{"snmpGet", "udp.srcport", "50000", 34, 36},
		{"snmpGet", "udp.dstport", "161", 36, 38},
		{"snmpGet", "snmp.version", "1", 46, 47},
		{"snmpGet", "snmp.community", "public", 49, 55},
		{"snmpGet", "snmp.data", "0", 55, 83},
		{"snmpGet", "snmp.request_id", "1234", 59, 61},
		{"snmpGet", "snmp.error_status", "0", 63, 64},
		{"snmpGet", "snmp.error_index", "0", 66, 67},
		{"snmpGet", "snmp.name", "1.3.6.1.2.1.1.1.0", 73, 81},
		{"snmpGet", "snmp.value.null", "", 83, 83},
		{"snmpResponse", "snmp.data", "2", 55, 104},
		{"snmpResponse", "snmp.value.octets", "NIAC simulated router", 83, 104},

		{"lldp", "lldp.tlv.type", "1", 14, 16},
		{"lldp", "lldp.chassis.subtype", "4", 16, 17},
		{"lldp", "lldp.chassis.id.mac", "02:00:00:00:00:02", 17, 23},
		{"lldp", "lldp.port.subtype", "5", 25, 26},
		{"lldp", "lldp.port.id", "Gi0/1", 26, 31},
		{"lldp", "lldp.time_to_live", "120", 33, 35},
		{"lldp", "lldp.tlv.system.name", "sim-switch-01", 37, 50},
		{"lldp", "lldp.tlv.system.desc", "NIAC simulated switch", 52, 73},

		{"cdp", "eth.len", "59", 12, 14},
		{"cdp", "llc.dsap", "0xaa", 14, 15},
		{"cdp", "llc.oui", "0x00000c", 17, 20},
		{"cdp", "llc.cisco_pid", "0x2000", 20, 22},
		{"cdp", "cdp.version", "2", 22, 23},
		{"cdp", "cdp.ttl", "180", 23, 24},
		{"cdp", "cdp.checksum", "0xa21b", 24, 26},
		{"cdp", "cdp.tlv.type", "0x0001", 26, 28},
		{"cdp", "cdp.deviceid", "sim-router-01", 30, 43},
		{"cdp", "cdp.portid", "GigabitEthernet0/1", 47, 65},
		{"cdp", "cdp.platform", "NIAC", 69, 73},

		{"taggedSYN", "vlan.priority", "0", 14, 16},
		{"taggedSYN", "vlan.id", "200", 14, 16},
		{"taggedSYN", "vlan.etype", "0x0800", 16, 18},
		{"taggedSYN", "ip.src", "192.0.2.1", 30, 34},
		{"taggedSYN", "tcp.srcport", "50001", 38, 40},
		{"taggedSYN", "tcp.dstport", "80", 40, 42},
		{"taggedSYN", "tcp.seq_raw", "1000", 42, 46},
		{"taggedSYN", "tcp.hdr_len", "20", 50, 51},
		{"taggedSYN", "tcp.flags", "0x002", 50, 52},
		{"taggedSYN", "tcp.flags.syn", "1", 51, 52},
		{"taggedSYN", "tcp.flags.ack", "0", 51, 52},
		{"taggedSYN", "tcp.window_size_value", "64240", 52, 54},
		{"taggedSYN", "tcp.len", "0", 58, 58},

		{"dnsQuery", "dns.id", "0x1234", 42, 44},
		{"dnsQuery", "dns.flags", "0x0100", 44, 46},
		{"dnsQuery", "dns.count.queries", "1", 46, 48},
		{"dnsQuery", "dns.qry.name", "example.com", 54, 67},
		{"dnsQuery", "dns.qry.type", "1", 67, 69},

		{"ipv6UDP", "ipv6.version", "6", 14, 15},
		{"ipv6UDP", "ipv6.plen", "16", 18, 20},
		{"ipv6UDP", "ipv6.nxt", "17", 20, 21},
		{"ipv6UDP", "ipv6.hlim", "64", 21, 22},
		{"ipv6UDP", "ipv6.src", "2001:db8::1", 22, 38},
		{"ipv6UDP", "ipv6.dst", "2001:db8::a", 38, 54},
		{"ipv6UDP", "udp.dstport", "40000", 56, 58},

		{"stp", "llc.dsap", "0x42", 14, 15},
		{"stp", "stp.protocol", "0x0000", 17, 19},
		{"stp", "stp.version", "0", 19, 20},
		{"stp", "stp.type", "0x00", 20, 21},
		{"stp", "stp.root.hw", "02:00:00:00:00:02", 24, 30},
		{"stp", "stp.root.cost", "0", 30, 34},
		{"stp", "stp.bridge.hw", "02:00:00:00:00:02", 36, 42},
		{"stp", "stp.port", "0x8001", 42, 44},
		{"stp", "stp.msg_age", "0", 44, 46},
		{"stp", "stp.max_age", "20", 46, 48},
		{"stp", "stp.hello", "2", 48, 50},
		{"stp", "stp.forward", "15", 50, 52},
	}
	for _, tt := range tests {
		t.Run(tt.frame+"/"+tt.field, func(t *testing.T) {
			n, ok := find(treeOf(t, decode(t, frameBytes(t, tt.frame))), tt.field)
			if !ok {
				t.Fatalf("%s missing from the tree", tt.field)
			}
			if n.Value != tt.value {
				t.Errorf("value = %q, want %q", n.Value, tt.value)
			}
			if n.Start != tt.start || n.End != tt.end {
				t.Errorf("span = [%d:%d], want [%d:%d]", n.Start, n.End, tt.start, tt.end)
			}
		})
	}
}

func TestTreeLabels(t *testing.T) {
	tests := []struct {
		frame, field, label string
	}{
		{"arpRequest", "arp", "Address Resolution Protocol (request)"},
		{"arpRequest", "arp.hw.type", "Hardware type: Ethernet (1)"},
		{"arpRequest", "arp.proto.type", "Protocol type: IPv4 (0x0800)"},
		{"arpRequest", "eth", "Ethernet II, Src: 02:00:00:00:00:01, Dst: ff:ff:ff:ff:ff:ff"},
		{"arpRequest", "eth.type", "Type: ARP (0x0806)"},
		{"icmpEchoRequest", "ip", "Internet Protocol Version 4, Src: 192.0.2.1, Dst: 192.0.2.10"},
		{"icmpEchoRequest", "ip.hdr_len", ".... 0101 = Header Length: 20 bytes (5)"},
		{"icmpEchoRequest", "ip.flags", "000. .... = Flags: 0x0"},
		{"icmpEchoRequest", "icmp.type", "Type: Echo (ping) request (8)"},
		{"icmpEchoRequest", "icmp.ident", "Identifier (BE): 1 (0x0001)"},
		{"icmpEchoRequest", "data", "Data (32 bytes)"},
		{"snmpGet", "udp", "User Datagram Protocol, Src Port: 50000, Dst Port: 161"},
		{"snmpGet", "snmp.version", "version: v2c (1)"},
		{"snmpGet", "snmp.data", "data: get-request (0)"},
		{"snmpGet", "snmp.error_status", "error-status: noError (0)"},
		{"snmpGet", "snmp.value.null", "Value (Null)"},
		{"lldp", "lldp.tlv.type", "0000 001. .... .... = TLV Type: Chassis Id (1)"},
		{"lldp", "lldp.chassis.subtype", "Chassis Id Subtype: MAC address (4)"},
		{"cdp", "cdp.ttl", "TTL: 180 seconds"},
		{"cdp", "cdp.portid", "Sent through Interface: GigabitEthernet0/1"},
		{"taggedSYN", "vlan", "802.1Q Virtual LAN, PRI: 0, DEI: 0, ID: 200"},
		{"taggedSYN", "tcp.flags", "Flags: 0x002 (SYN)"},
		{"taggedSYN", "tcp.flags.syn", ".... .... ..1. = Syn: Set"},
		{"taggedSYN", "tcp.flags.urg", ".... ..0. .... = Urgent: Not set"},
		{"taggedSYN", "tcp", "Transmission Control Protocol, Src Port: 50001, Dst Port: 80, Seq: 1000, Len: 0"},
		{"taggedSYN", "tcp.hdr_len", "0101 .... = Header Length: 20 bytes (5)"},
		{"dnsQuery", "dns", "Domain Name System (query)"},
		{"dnsQuery", "dns.flags", "Flags: 0x0100 Standard query"},
		{"ipv6UDP", "ipv6.tclass", ".... 0000 0000 .... .... .... .... .... = Traffic Class: 0x00"},
		{"ipv6UDP", "ipv6.flow", ".... 0000 0000 0000 0000 0000 = Flow Label: 0x00000"},
		{"ipv6UDP", "ipv6.nxt", "Next Header: UDP (17)"},
		{"stp", "stp.root.hw", "Root Identifier: 32768 / 0 / 02:00:00:00:00:02"},
		{"stp", "stp.version", "Protocol Version Identifier: Spanning Tree (0)"},
		{"stp", "stp.type", "BPDU Type: Configuration (0x00)"},
	}
	for _, tt := range tests {
		t.Run(tt.frame+"/"+tt.field, func(t *testing.T) {
			n, ok := find(treeOf(t, decode(t, frameBytes(t, tt.frame))), tt.field)
			if !ok {
				t.Fatalf("%s missing from the tree", tt.field)
			}
			if n.Label != tt.label {
				t.Errorf("label = %q, want %q", n.Label, tt.label)
			}
		})
	}
}

func TestSummariesUseWiresharkWording(t *testing.T) {
	tests := []struct {
		frame, protocol, summary string
	}{
		{"arpRequest", "ARP", "Who has 192.0.2.10? Tell 192.0.2.1"},
		{"arpReply", "ARP", "192.0.2.10 is at 02:00:00:00:00:0a"},
		{"icmpEchoRequest", "ICMP", "Echo (ping) request  id=0x0001, seq=1/256, ttl=64"},
		{"icmpEchoReply", "ICMP", "Echo (ping) reply    id=0x0001, seq=1/256, ttl=64"},
		{"snmpGet", "SNMP", "get-request 1.3.6.1.2.1.1.1.0"},
		{"snmpResponse", "SNMP", "get-response 1.3.6.1.2.1.1.1.0"},
		{"lldp", "LLDP", "MA/02:00:00:00:00:02 IN/Gi0/1 120 SysN=sim-switch-01 SysD=NIAC simulated switch "},
		{"cdp", "CDP", "Device ID: sim-router-01  Port ID: GigabitEthernet0/1  "},
		{"taggedSYN", "TCP", "50001 → 80 [SYN] Seq=1000 Win=64240 Len=0"},
		{"dnsQuery", "DNS", "Standard query 0x1234 A example.com"},
		{"ipv6UDP", "UDP", "50003 → 40000 Len=8"},
		{"stp", "STP", "Conf. Root = 32768/0/02:00:00:00:00:02  Cost = 0  Port = 0x8001"},
	}
	for _, tt := range tests {
		t.Run(tt.frame, func(t *testing.T) {
			out := decode(t, frameBytes(t, tt.frame))
			if out["protocol"] != tt.protocol {
				t.Errorf("protocol = %v, want %s", out["protocol"], tt.protocol)
			}
			if out["summary"] != tt.summary {
				t.Errorf("summary = %q, want %q", out["summary"], tt.summary)
			}
		})
	}
}

// Variations of the fixture frames that exercise a branch the originals do not.
func TestFrameVariations(t *testing.T) {
	synAck := patched(frameBytes(t, "taggedSYN"), 51, 0x12)
	unreachable := patched(frameBytes(t, "icmpEchoRequest"), 34, 3, 3)
	announcement := patched(frameBytes(t, "arpRequest"), 38, 192, 0, 2, 1)
	rstp := patched(frameBytes(t, "stp"), 19, 2, 2)
	mstp := patched(frameBytes(t, "stp"), 19, 3, 2)
	tcn := patched(frameBytes(t, "stp"), 19, 0, 0x80)

	tests := []struct {
		name     string
		frame    []byte
		protocol string
		summary  string
		field    string
		label    string
	}{
		{
			"SYN/ACK lists flags in Wireshark order and adds Ack", synAck, "TCP",
			"50001 → 80 [SYN, ACK] Seq=1000 Ack=0 Win=64240 Len=0", "tcp.flags", "Flags: 0x012 (SYN, ACK)",
		},
		{
			"destination unreachable names its code", unreachable, "ICMP",
			"Destination unreachable (Port unreachable)", "icmp.code", "Code: 3 (Port unreachable)",
		},
		{
			"gratuitous ARP is an announcement", announcement, "ARP",
			"ARP Announcement for 192.0.2.1", "arp", "Address Resolution Protocol (ARP Announcement)",
		},
		{
			"rapid spanning tree",
			rstp,
			"STP",
			"RST. Root = 32768/0/02:00:00:00:00:02  Cost = 0  Port = 0x8001",
			"stp.version",
			"Protocol Version Identifier: Rapid Spanning Tree (2)",
		},
		{
			"multiple spanning tree",
			mstp,
			"STP",
			"MST. Root = 32768/0/02:00:00:00:00:02  Cost = 0  Port = 0x8001",
			"stp.type",
			"BPDU Type: Rapid/Multiple Spanning Tree (0x02)",
		},
		{
			"topology change notification", tcn, "STP", "Topology Change Notification", "stp.type",
			"BPDU Type: Topology Change Notification (0x80)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := decode(t, tt.frame)
			if out["protocol"] != tt.protocol || out["summary"] != tt.summary {
				t.Errorf("got %v / %q, want %s / %q", out["protocol"], out["summary"], tt.protocol, tt.summary)
			}
			n, ok := find(treeOf(t, out), tt.field)
			if !ok || n.Label != tt.label {
				t.Errorf("%s = %q (found %v), want %q", tt.field, n.Label, ok, tt.label)
			}
		})
	}
}

func TestTCNEndsAfterTheHeader(t *testing.T) {
	tree := treeOf(t, decode(t, patched(frameBytes(t, "stp"), 19, 0, 0x80)))
	stp, _ := find(tree, "stp")
	if stp.End != 21 {
		t.Errorf("TCN BPDU ends at %d, want 21", stp.End)
	}
	if _, has := find(tree, "stp.root.hw"); has {
		t.Error("a TCN carries no root identifier")
	}
}

// A tagged frame is where gopacket cannot chain Dot1Q into LLC; the tree has
// to find CDP anyway.
func TestTaggedCDP(t *testing.T) {
	raw := frameBytes(t, "cdp")
	tagged := slices.Concat(raw[:12], []byte{0x81, 0x00, 0x00, 0x64}, raw[12:])
	out := decode(t, tagged)

	if got := strings.Join(layerFields(treeOf(t, out)), ","); got != "eth,vlan,llc,cdp" {
		t.Errorf("layers = %s", got)
	}
	if out["protocol"] != "CDP" {
		t.Errorf("protocol = %v", out["protocol"])
	}
	tree := treeOf(t, out)
	if n, _ := find(tree, "cdp.deviceid"); n.Start != 34 || n.End != 47 {
		t.Errorf("cdp.deviceid = [%d:%d], want [34:47]", n.Start, n.End)
	}
	if n, ok := find(tree, "vlan.len"); !ok || n.Value != "59" {
		t.Errorf("vlan.len = %+v", n)
	}
	if out["vlan_tag"] != uint16(100) {
		t.Errorf("vlan_tag = %v", out["vlan_tag"])
	}
}

func TestTaggedSTP(t *testing.T) {
	raw := frameBytes(t, "stp")
	tagged := slices.Concat(raw[:12], []byte{0x81, 0x00, 0x01, 0x2b}, raw[12:])
	out := decode(t, tagged)

	if got := strings.Join(layerFields(treeOf(t, out)), ","); got != "eth,vlan,llc,stp" {
		t.Errorf("layers = %s", got)
	}
	if n, _ := find(treeOf(t, out), "stp.port"); n.Start != 46 || n.End != 48 {
		t.Errorf("stp.port = [%d:%d], want [46:48]", n.Start, n.End)
	}
}

func TestIPv4OptionsShiftTheTransport(t *testing.T) {
	raw := frameBytes(t, "icmpEchoRequest")
	frame := slices.Concat(raw[:14], raw[14:34], []byte{1, 1, 1, 1}, raw[34:])
	frame[14] = 0x46
	frame[17] = 0x40
	tree := treeOf(t, decode(t, frame))

	if n, ok := find(tree, "ip.options"); !ok || n.Start != 34 || n.End != 38 {
		t.Errorf("ip.options = %+v", n)
	}
	if n, _ := find(tree, "ip.hdr_len"); n.Value != "24" || n.Label != ".... 0110 = Header Length: 24 bytes (6)" {
		t.Errorf("ip.hdr_len = %+v", n)
	}
	if n, _ := find(tree, "icmp.type"); n.Start != 38 {
		t.Errorf("icmp.type starts at %d, want 38", n.Start)
	}
}

func TestNonFirstFragmentIsShownAsData(t *testing.T) {
	frame := patched(frameBytes(t, "icmpEchoRequest"), 20, 0x00, 0x01)
	tree := treeOf(t, decode(t, frame))

	if got := strings.Join(layerFields(tree), ","); got != "eth,ip,data" {
		t.Errorf("layers = %s", got)
	}
	if n, _ := find(tree, "ip.frag_offset"); n.Value != "8" {
		t.Errorf("ip.frag_offset = %q, want 8 (bytes)", n.Value)
	}
}

func TestIPv6ExtensionHeader(t *testing.T) {
	raw := frameBytes(t, "ipv6UDP")
	ext := []byte{17, 0, 1, 4, 0, 0, 0, 0}
	frame := slices.Concat(raw[:54], ext, raw[54:])
	frame[20] = 0
	frame[19] = 24
	tree := treeOf(t, decode(t, frame))

	if got := strings.Join(layerFields(tree), ","); got != "eth,ipv6,ipv6.hopopts,udp,data" {
		t.Errorf("layers = %s", got)
	}
	if n, _ := find(tree, "udp.dstport"); n.Start != 64 || n.End != 66 {
		t.Errorf("udp.dstport = [%d:%d], want [64:66]", n.Start, n.End)
	}
}

// A response carries answers; they appear in the tree and, as in Wireshark's
// Info column, after the question.
func TestDNSResponse(t *testing.T) {
	query := frameBytes(t, "dnsQuery")
	answer := []byte{0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 0x78, 0, 4, 192, 0, 2, 53}
	frame := slices.Concat(query, answer)
	frame[16], frame[17] = 0, 57+16
	frame[38], frame[39] = 0, 37+16
	frame[44], frame[45] = 0x81, 0x80
	frame[49] = 1
	out := decode(t, frame)

	want := "Standard query response 0x1234 A example.com A 192.0.2.53"
	if out["summary"] != want {
		t.Errorf("summary = %q, want %q", out["summary"], want)
	}
	tree := treeOf(t, out)
	if n, ok := find(tree, "dns.a"); !ok || n.Value != "192.0.2.53" || n.Start != 83 || n.End != 87 {
		t.Errorf("dns.a = %+v", n)
	}
	if n, _ := find(tree, "dns.resp.name"); n.Value != "example.com" || n.Start != 71 || n.End != 73 {
		t.Errorf("dns.resp.name = %+v (the answer name is a compression pointer)", n)
	}
	if n, _ := find(tree, "dns"); n.Label != "Domain Name System (response)" {
		t.Errorf("label = %q", n.Label)
	}
	if n, _ := find(tree, "dns.flags"); n.Label != "Flags: 0x8180 Standard query response, No error" {
		t.Errorf("flags label = %q", n.Label)
	}
}

// A TCP segment with no payload stays "TCP"; with payload on a known port it
// takes the application's name, and the summary stays the transport's.
func TestTCPPayloadNamesTheApplication(t *testing.T) {
	syn := frameBytes(t, "taggedSYN")
	if got := decode(t, syn)["protocol"]; got != "TCP" {
		t.Fatalf("a bare SYN is %v, want TCP", got)
	}
	frame := slices.Concat(syn, []byte("GET / HTTP/1.1\r\n"))
	frame[20], frame[21] = 0, 40+16
	out := decode(t, frame)
	if out["protocol"] != "HTTP" {
		t.Errorf("protocol = %v, want HTTP", out["protocol"])
	}
	if out["summary"] != "50001 → 80 [SYN] Seq=1000 Win=64240 Len=16" {
		t.Errorf("summary = %q", out["summary"])
	}
	tree := treeOf(t, out)
	if n, _ := find(tree, "data"); n.Label != "Data (16 bytes)" || n.Start != 58 || n.End != 74 {
		t.Errorf("data = %+v", n)
	}
}

func TestTreeIsNilSafeForEmptyAndTinyFrames(t *testing.T) {
	out := map[string]any{"protocol": "Unknown", "summary": ""}
	packetdecode.Enrich(out, nil, layers.LinkTypeEthernet)
	if _, has := out["tree"]; has {
		t.Error("an empty frame has no tree")
	}
	tree := treeOf(t, decode(t, []byte{1, 2, 3}))
	if len(tree) != 1 || tree[0].Field != "_ws.malformed" {
		t.Errorf("tree = %+v, want one malformed node", tree)
	}
}
