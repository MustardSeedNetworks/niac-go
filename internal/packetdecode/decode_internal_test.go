package packetdecode

import (
	"slices"
	"testing"

	"github.com/gopacket/gopacket/layers"
)

// A real 802.1Q-tagged RSTP BPDU captured from NIAC's own trunk on CT304.
// This is the exact frame shape the Packets page reported as
// "Unknown  Unknown->Unknown" while rendering its bytes correctly (D16).
//
//	01 80 c2 00 00 00  dst — IEEE 802.1D bridge group
//	d4 c1 9e 23 58 5e  src
//	81 00 01 2b        802.1Q tag, VLAN 0x12b = 299
//	00 27              LLC length 39 (not an EtherType)
//	42 42 03           LLC DSAP/SSAP 0x42, control 0x03 → STP
func taggedBPDU() []byte {
	return []byte{
		0x01, 0x80, 0xc2, 0x00, 0x00, 0x00,
		0xd4, 0xc1, 0x9e, 0x23, 0x58, 0x5e,
		0x81, 0x00, 0x01, 0x2b,
		0x00, 0x27,
		0x42, 0x42, 0x03,
		0x00, 0x00, 0x02, 0x02, 0x7e,
		0x00, 0x00, 0xd4, 0xc1, 0x9e, 0x23, 0x58, 0x43,
		0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0xd4, 0xc1, 0x9e, 0x23, 0x58, 0x43,
		0x80, 0x81, 0x00, 0x00, 0x14, 0x00, 0x02, 0x00, 0x0f, 0x00,
	}
}

func TestEnrichWithLayersDecodesTaggedBPDU(t *testing.T) {
	out := map[string]any{"protocol": "Unknown", "summary": ""}
	Enrich(out, taggedBPDU(), layers.LinkTypeEthernet)

	if got := out["protocol"]; got != "STP" {
		t.Errorf("protocol = %v, want STP — a tagged BPDU is not Unknown", got)
	}
	if got := out["vlan_tag"]; got != uint16(299) {
		t.Errorf("vlan_tag = %v, want 299", got)
	}
	if got := out["src_mac"]; got != "d4:c1:9e:23:58:5e" {
		t.Errorf("src_mac = %v, want d4:c1:9e:23:58:5e", got)
	}
	if got := out["dst_mac"]; got != "01:80:c2:00:00:00" {
		t.Errorf("dst_mac = %v, want 01:80:c2:00:00:00", got)
	}
}

// The Packets page renders the dissection tree; a BPDU on a trunk must show
// its 802.1Q tag, the LLC header and the STP layer, in frame order.
func TestEnrichEmitsTreeForTaggedBPDU(t *testing.T) {
	out := map[string]any{"protocol": "Unknown", "summary": ""}
	Enrich(out, taggedBPDU(), layers.LinkTypeEthernet)

	tree, ok := out["tree"].([]Node)
	if !ok {
		t.Fatal("no tree emitted")
	}
	var fields []string
	for _, n := range tree {
		fields = append(fields, n.Field)
	}
	want := []string{"eth", "vlan", "llc", "stp"}
	if !slices.Equal(fields, want) {
		t.Errorf("layers = %v, want %v", fields, want)
	}
	if _, has := out["headers"]; has {
		t.Error("the headers map was replaced by the tree")
	}
	if _, has := out["byte_ranges"]; has {
		t.Error("byte_ranges was replaced by the tree")
	}
}

// An IP packet must still classify as before — the L2 pass runs last and only
// fills a protocol still marked Unknown.
func TestEnrichWithLayersStillClassifiesIPv4(t *testing.T) {
	frame := []byte{
		0x00, 0x11, 0x22, 0x33, 0x44, 0x55,
		0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb,
		0x08, 0x00,
		0x45, 0x00, 0x00, 0x1c, 0x00, 0x01, 0x00, 0x00, 0x40, 0x01, 0x00, 0x00,
		0x0a, 0x00, 0x00, 0x01,
		0x0a, 0x00, 0x00, 0x02,
		0x08, 0x00, 0xf7, 0xff, 0x00, 0x01, 0x00, 0x01,
	}
	out := map[string]any{"protocol": "Unknown", "summary": ""}
	Enrich(out, frame, layers.LinkTypeEthernet)

	if got := out["protocol"]; got != "ICMP" {
		t.Errorf("protocol = %v, want ICMP", got)
	}
	if got := out["source_ip"]; got != "10.0.0.1" {
		t.Errorf("source_ip = %v, want 10.0.0.1", got)
	}
	tree, _ := out["tree"].([]Node)
	if len(tree) < 2 || tree[1].Field != "ip" {
		t.Errorf("tree = %+v, want an ip layer after eth", tree)
	}
}

// The well-known-port table came from the analyzer, which was the only surface
// that had it. It now names protocols on the live stream too.
func TestProtocolByPort(t *testing.T) {
	tests := []struct {
		name    string
		srcPort uint16
		dstPort uint16
		want    string
	}{
		{"HTTP dest", 12345, 80, "HTTP"},
		{"HTTPS dest", 12345, 443, "HTTPS"},
		{"SSH dest", 12345, 22, "SSH"},
		{"DNS dest", 12345, 53, "DNS"},
		{"SNMP dest", 12345, 161, "SNMP"},
		{"DHCP dest", 12345, 67, "DHCP"},
		{"HTTP src", 80, 12345, "HTTP"},
		{"unknown ports", 12345, 54321, ""},
		{"MySQL dest", 12345, 3306, "MySQL"},
		{"PostgreSQL dest", 12345, 5432, "PostgreSQL"},
		{"Redis dest", 12345, 6379, "Redis"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := protocolByPort(tt.srcPort, tt.dstPort); got != tt.want {
				t.Errorf("protocolByPort(%d, %d) = %q, want %q",
					tt.srcPort, tt.dstPort, got, tt.want)
			}
		})
	}
}
