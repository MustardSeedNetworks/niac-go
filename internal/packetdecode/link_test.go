package packetdecode_test

import (
	"encoding/binary"
	"encoding/hex"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/packetdecode"
)

// linkFrame is a golden frame framed for a link type other than Ethernet.
type linkFrame struct {
	name  string
	link  layers.LinkType
	frame []byte
}

const ethHeaderLen = 14

// linkFrames re-frames golden Ethernet frames the way other link types carry
// them. Every expectation in TestLinkTypes was read from tshark 4.x PDML for
// the same bytes, so these trees match Wireshark's offsets and names.
func linkFrames() []linkFrame {
	payload := func(name string) []byte {
		raw, err := hex.DecodeString(fixtureFrames()[name])
		if err != nil {
			panic(err) // the fixture table is a constant
		}

		return raw[ethHeaderLen:]
	}
	icmp, v6, arp := payload("icmpEchoRequest"), payload("ipv6UDP"), payload("arpRequest")[:28]
	null := func(order binary.AppendByteOrder, family uint32, p []byte) []byte {
		return append(order.AppendUint32(nil, family), p...)
	}
	src := []byte{0x02, 0, 0, 0, 0, 0x01}
	sll := func(pktType, proto uint16, p []byte) []byte {
		h := binary.BigEndian.AppendUint16(nil, pktType)
		h = binary.BigEndian.AppendUint16(h, 1)
		h = binary.BigEndian.AppendUint16(h, 6)
		h = append(append(h, src...), 0, 0)
		h = binary.BigEndian.AppendUint16(h, proto)

		return append(h, p...)
	}
	sll2 := func(proto uint16, p []byte) []byte {
		h := binary.BigEndian.AppendUint16(nil, proto)
		h = append(h, 0, 0)
		h = binary.BigEndian.AppendUint32(h, 2)
		h = binary.BigEndian.AppendUint16(h, 1)
		h = append(h, 4, 6)
		h = append(append(h, src...), 0, 0)

		return append(h, p...)
	}

	return []linkFrame{
		{"null IPv4 (macOS lo0)", layers.LinkTypeNull, null(binary.LittleEndian, 2, icmp)},
		{"null IPv6 (macOS lo0)", layers.LinkTypeNull, null(binary.LittleEndian, 30, v6)},
		{"loop IPv4 (OpenBSD lo0)", layers.LinkTypeLoop, null(binary.BigEndian, 2, icmp)},
		{"sll IPv4", layers.LinkTypeLinuxSLL, sll(0, 0x0800, icmp)},
		{"sll ARP", layers.LinkTypeLinuxSLL, sll(4, 0x0806, arp)},
		{"sll2 IPv4", layers.LinkTypeLinuxSLL2, sll2(0x0800, icmp)},
		{"raw IPv4", layers.LinkTypeRaw, icmp},
		{"raw IPv6", layers.LinkTypeRaw, v6},
	}
}

func TestLinkTypes(t *testing.T) {
	type field struct {
		name, value string
		start, end  int
	}
	tests := []struct {
		name     string
		layers   []string
		protocol string
		summary  string
		fields   []field
	}{
		{
			"null IPv4 (macOS lo0)",
			[]string{"null", "ip", "icmp"},
			"ICMP",
			"Echo (ping) request  id=0x0001, seq=1/256, ttl=64",
			[]field{{"null.family", "2", 0, 4}, {"ip.src", "192.0.2.1", 16, 20}},
		},
		{
			"null IPv6 (macOS lo0)",
			[]string{"null", "ipv6", "udp", "data"},
			"UDP",
			"50003 → 40000 Len=8",
			[]field{{"null.family", "30", 0, 4}, {"ipv6.src", "2001:db8::1", 12, 28}},
		},
		{
			"loop IPv4 (OpenBSD lo0)",
			[]string{"null", "ip", "icmp"},
			"ICMP", "",
			[]field{{"null.family", "2", 0, 4}},
		},
		{
			"sll IPv4",
			[]string{"sll", "ip", "icmp"},
			"ICMP", "",
			[]field{
				{"sll.pkttype", "0", 0, 2},
				{"sll.hatype", "1", 2, 4},
				{"sll.halen", "6", 4, 6},
				{"sll.src.eth", "02:00:00:00:00:01", 6, 12},
				{"sll.unused", "0000", 12, 14},
				{"sll.etype", "0x0800", 14, 16},
				{"ip.dst", "192.0.2.10", 32, 36},
			},
		},
		{
			"sll ARP",
			[]string{"sll", "arp"},
			"ARP", "Who has 192.0.2.10? Tell 192.0.2.1",
			[]field{{"sll.pkttype", "4", 0, 2}, {"arp.dst.proto_ipv4", "192.0.2.10", 40, 44}},
		},
		{
			"sll2 IPv4",
			[]string{"sll", "ip", "icmp"},
			"ICMP", "",
			[]field{
				{"sll.etype", "0x0800", 0, 2},
				{"sll.reserved", "0000", 2, 4},
				{"sll.ifindex", "2", 4, 8},
				{"sll.hatype", "1", 8, 10},
				{"sll.pkttype", "4", 10, 11},
				{"sll.halen", "6", 11, 12},
				{"sll.src.eth", "02:00:00:00:00:01", 12, 18},
				{"sll.unused", "0000", 18, 20},
			},
		},
		{
			"raw IPv4",
			[]string{"raw", "ip", "icmp"},
			"ICMP", "",
			[]field{{"ip.src", "192.0.2.1", 12, 16}},
		},
		{
			"raw IPv6",
			[]string{"raw", "ipv6", "udp", "data"},
			"UDP", "",
			[]field{{"udp.dstport", "40000", 42, 44}},
		},
	}
	frames := map[string]linkFrame{}
	for _, lf := range linkFrames() {
		frames[lf.name] = lf
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lf, found := frames[tt.name]
			if !found {
				t.Fatalf("no frame named %q", tt.name)
			}
			out := map[string]any{"protocol": "Unknown", "summary": ""}
			packetdecode.Enrich(out, lf.frame, lf.link)
			checkLinkFrame(t, out, tt.layers, tt.protocol, tt.summary)
			tree := treeOf(t, out)
			for _, f := range tt.fields {
				n, ok := find(tree, f.name)
				if !ok || n.Value != f.value || n.Start != f.start || n.End != f.end {
					t.Errorf("%s = %+v, want %q [%d:%d]", f.name, n, f.value, f.start, f.end)
				}
			}
		})
	}
}

func checkLinkFrame(t *testing.T, out map[string]any, wantLayers []string, protocol, summary string) {
	t.Helper()
	var got []string
	for _, n := range treeOf(t, out) {
		got = append(got, n.Field)
	}
	if !slices.Equal(got, wantLayers) {
		t.Errorf("layers = %v, want %v", got, wantLayers)
	}
	if out["protocol"] != protocol {
		t.Errorf("protocol = %v, want %s", out["protocol"], protocol)
	}
	if summary != "" && out["summary"] != summary {
		t.Errorf("summary = %q, want %q", out["summary"], summary)
	}
}

// A link type the dissector does not read still yields a bounded tree: the
// frame as data, never a guess that it is Ethernet.
func TestUnknownLinkTypeIsData(t *testing.T) {
	frame := frameBytes(t, "icmpEchoRequest")
	out := map[string]any{"protocol": "Unknown", "summary": ""}
	packetdecode.Enrich(out, frame, layers.LinkTypeIEEE802_11)
	tree := treeOf(t, out)
	if len(tree) != 1 || tree[0].Field != "data" || tree[0].End != len(frame) {
		t.Fatalf("tree = %+v, want one data node over the frame", tree)
	}
}

// The browser's display filter rejects a field it does not list, so every
// field a link layer emits must be in its registry (ui/src/utils/filter/types.ts)
// or "Apply as Filter" on it would write a filter the bar refuses.
func TestUIFilterRegistryNamesLinkFields(t *testing.T) {
	registry, err := os.ReadFile("../../ui/src/utils/filter/types.ts")
	if err != nil {
		t.Fatal(err)
	}
	var walk func(nodes []packetdecode.Node)
	walk = func(nodes []packetdecode.Node) {
		for _, n := range nodes {
			if n.Field != "" && !strings.HasPrefix(n.Field, "_ws.") &&
				!strings.Contains(string(registry), "'"+n.Field+"'") &&
				!strings.Contains(string(registry), "\n  "+n.Field+": ") {
				t.Errorf("%s is not in the UI filter registry", n.Field)
			}
			walk(n.Children)
		}
	}
	for _, lf := range linkFrames() {
		out := map[string]any{"protocol": "Unknown", "summary": ""}
		packetdecode.Enrich(out, lf.frame, lf.link)
		walk(treeOf(t, out))
	}
}
