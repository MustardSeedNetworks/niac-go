package packetdecode_test

import (
	"encoding/binary"
	"encoding/hex"
	"slices"
	"testing"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/packetdecode"
)

// The twelve frames of ui/e2e/fixtures/packet-stream.json, as hex. The fixture
// test in internal/api/sse builds them from layers; these are the same bytes,
// so a dissector change shows up here with the offsets spelled out.
const (
	arpRequest = "ffffffffffff02000000000108060001080006040001020000000001c0000201" +
		"000000000000c000020a000000000000000000000000000000000000"
	arpReply = "02000000000102000000000a0806000108000604000202000000000ac000020a" +
		"020000000001c0000201000000000000000000000000000000000000"
	icmpEchoRequest = "02000000000a02000000000108004500003c000000004001f6b5c0000201c000" +
		"020a08006884000100016e6961632d70696e672d6461746121216e6961632d70" +
		"696e672d646174612121"
	icmpEchoReply = "02000000000102000000000a08004500003c000000004001f6b5c000020ac000" +
		"020100007084000100016e6961632d70696e672d6461746121216e6961632d70" +
		"696e672d646174612121"
	snmpGet = "02000000000a020000000001080045000045000000004011f69cc0000201c000" +
		"020ac35000a100311be3302702010104067075626c6963a01a020204d2020100" +
		"020100300e300c06082b060102010101000500"
	snmpResponse = "02000000000102000000000a08004500005a000000004011f687c000020ac000" +
		"020100a1c3500046c7d6303c02010104067075626c6963a22f020204d2020100" +
		"0201003023302106082b0601020101010004154e4941432073696d756c617465" +
		"6420726f75746572"
	lldp = "0180c200000e02000000000288cc0207040200000000020406054769302f3106" +
		"0200780a0d73696d2d7377697463682d30310c154e4941432073696d756c6174" +
		"6564207377697463680000"
	cdp = "01000ccccccc02000000000a003baaaa0300000c200002b4a21b000100117369" +
		"6d2d726f757465722d3031000300164769676162697445746865726e6574302f" +
		"31000600084e494143"
	taggedSYN = "02000000000a020000000001810000c8080045000028000000004006f6c4c000" +
		"0201c000020ac3510050000003e8000000005002faf0695c00000000"
	dnsQuery = "02000000000a020000000001080045000039000000004011f67dc0000201c000" +
		"0235c35200350025d643123401000001000000000000076578616d706c650363" +
		"6f6d0000010001"
	ipv6UDP = "02000000000a02000000000186dd600000000010114020010db8000000000000" +
		"00000000000120010db800000000000000000000000ac3539c4000101dae6e69" +
		"616336212121"
	stp = "0180c20000000200000000020026424203000000000080000200000000020000" +
		"0000800002000000000280010000140002000f000000000000000000"
)

func fixtureNames() []string {
	return []string{
		"arpRequest", "arpReply", "icmpEchoRequest", "icmpEchoReply", "snmpGet", "snmpResponse",
		"lldp", "cdp", "taggedSYN", "dnsQuery", "ipv6UDP", "stp",
	}
}

func fixtureFrames() map[string]string {
	return map[string]string{
		"arpRequest": arpRequest, "arpReply": arpReply, "icmpEchoRequest": icmpEchoRequest,
		"icmpEchoReply": icmpEchoReply, "snmpGet": snmpGet, "snmpResponse": snmpResponse,
		"lldp": lldp, "cdp": cdp, "taggedSYN": taggedSYN, "dnsQuery": dnsQuery,
		"ipv6UDP": ipv6UDP, "stp": stp,
	}
}

func frameBytes(t testing.TB, name string) []byte {
	t.Helper()
	raw, err := hex.DecodeString(fixtureFrames()[name])
	if err != nil {
		t.Fatal(err)
	}

	return raw
}

func decode(t testing.TB, frame []byte) map[string]any {
	t.Helper()
	out := map[string]any{"protocol": "Unknown", "summary": ""}
	packetdecode.Enrich(out, frame, layers.LinkTypeEthernet)

	return out
}

func treeOf(t testing.TB, out map[string]any) []packetdecode.Node {
	t.Helper()
	tree, ok := out["tree"].([]packetdecode.Node)
	if !ok {
		t.Fatalf("no tree in %v", out)
	}

	return tree
}

// find returns the first node with the given field, depth first.
func find(nodes []packetdecode.Node, field string) (packetdecode.Node, bool) {
	for _, n := range nodes {
		if n.Field == field {
			return n, true
		}
		if c, ok := find(n.Children, field); ok {
			return c, true
		}
	}

	return packetdecode.Node{}, false
}

func layerFields(nodes []packetdecode.Node) []string {
	fields := make([]string, 0, len(nodes))
	for _, n := range nodes {
		fields = append(fields, n.Field)
	}

	return fields
}

// patched returns a copy of frame with b written at offset.
func patched(frame []byte, offset int, b ...byte) []byte {
	out := slices.Clone(frame)
	copy(out[offset:], b)

	return out
}

func tlv(tag byte, content ...[]byte) []byte {
	var body []byte
	for _, c := range content {
		body = append(body, c...)
	}
	out := []byte{tag}
	if len(body) < 0x80 {
		out = append(out, byte(len(body)))
	} else {
		out = append(out, 0x81, byte(len(body)))
	}

	return append(out, body...)
}

// udpFrame wraps payload in Ethernet, IPv4 and UDP with correct lengths; the
// checksums are left zero, which the dissector shows and does not verify.
func udpFrame(src, dst uint16, payload []byte) []byte {
	frame := []byte{
		0x02, 0, 0, 0, 0, 0x0a, 0x02, 0, 0, 0, 0, 0x01, 0x08, 0x00,
		0x45, 0, 0, 0, 0, 0, 0, 0, 64, 17, 0, 0, 192, 0, 2, 1, 192, 0, 2, 10,
	}
	binary.BigEndian.PutUint16(frame[16:], uint16(20+8+len(payload)))
	frame = binary.BigEndian.AppendUint16(frame, src)
	frame = binary.BigEndian.AppendUint16(frame, dst)
	frame = binary.BigEndian.AppendUint16(frame, uint16(8+len(payload)))
	frame = append(frame, 0, 0)

	return append(frame, payload...)
}
