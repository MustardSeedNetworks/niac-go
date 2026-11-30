package packetdecode_test

import (
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/packetdecode"
)

func berInt(v byte) []byte { return tlv(0x02, []byte{v}) }

func sysDescrOID() []byte { return []byte{0x2b, 0x06, 0x01, 0x02, 0x01, 0x01, 0x01, 0x00} }

func varbindList(value []byte) []byte {
	return tlv(0x30, tlv(0x30, tlv(0x06, sysDescrOID()), value))
}

func snmpV2c(pduTag byte, fields ...[]byte) []byte {
	return tlv(0x30, berInt(1), tlv(0x04, []byte("public")), tlv(pduTag, fields...))
}

func snmpTree(t *testing.T, payload []byte, dstPort uint16) (map[string]any, []packetdecode.Node) {
	t.Helper()
	out := decode(t, udpFrame(50000, dstPort, payload))

	return out, treeOf(t, out)
}

// berShortHeader is a short-form BER element's tag and length bytes.
const berShortHeader = 2

func TestSNMPVarbindValueTypes(t *testing.T) {
	tests := []struct {
		name, field, value string
		tlv                []byte
	}{
		{"null", "snmp.value.null", "", tlv(0x05)},
		{"integer", "snmp.value.int", "-5", tlv(0x02, []byte{0xfb})},
		{"printable octets", "snmp.value.octets", "router", tlv(0x04, []byte("router"))},
		{"binary octets", "snmp.value.octets", "00ff", tlv(0x04, []byte{0x00, 0xff})},
		{"oid", "snmp.value.oid", "1.3.6.1.4.1.9", tlv(0x06, []byte{0x2b, 0x06, 0x01, 0x04, 0x01, 0x09})},
		{"ip address", "snmp.value.ipv4", "192.0.2.1", tlv(0x40, []byte{192, 0, 2, 1})},
		{"counter32", "snmp.value.counter", "7", tlv(0x41, []byte{7})},
		{"gauge32", "snmp.value.g32", "256", tlv(0x42, []byte{1, 0})},
		{"timeticks", "snmp.value.timeticks", "360000", tlv(0x43, []byte{0x05, 0x7e, 0x40})},
		{"counter64", "snmp.value.counter64", "4294967296", tlv(0x46, []byte{1, 0, 0, 0, 0})},
		{"noSuchObject", "snmp.noSuchObject", "", tlv(0x80)},
		{"noSuchInstance", "snmp.noSuchInstance", "", tlv(0x81)},
		{"endOfMibView", "snmp.endOfMibView", "", tlv(0x82)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := snmpV2c(0xa2, tlv(0x02, []byte{1}), berInt(0), berInt(0), varbindList(tt.tlv))
			out, tree := snmpTree(t, msg, 161)
			if out["protocol"] != "SNMP" {
				t.Fatalf("protocol = %v", out["protocol"])
			}
			n, ok := find(tree, tt.field)
			if !ok || n.Value != tt.value {
				t.Fatalf("%s = %+v (found %v), want value %q", tt.field, n, ok, tt.value)
			}
			// Wireshark highlights a value's content, not its tag and length.
			if want := len(tt.tlv) - berShortHeader; n.End-n.Start != want {
				t.Errorf("value spans %d bytes, want its %d content bytes", n.End-n.Start, want)
			}
			if _, bad := find(tree, "_ws.malformed"); bad {
				t.Error("a well-formed message was marked malformed")
			}
		})
	}
}

func TestSNMPGetBulk(t *testing.T) {
	msg := snmpV2c(0xa5, tlv(0x02, []byte{9}), berInt(0), berInt(10), varbindList(tlv(0x05)))
	out, tree := snmpTree(t, msg, 161)

	for field, want := range map[string]string{
		"snmp.request_id": "9", "snmp.non_repeaters": "0", "snmp.max_repetitions": "10", "snmp.data": "5",
	} {
		if n, ok := find(tree, field); !ok || n.Value != want {
			t.Errorf("%s = %+v, want %q", field, n, want)
		}
	}
	if _, has := find(tree, "snmp.error_status"); has {
		t.Error("getBulk reuses the status slots; error-status must not appear")
	}
	if out["summary"] != "getBulkRequest 1.3.6.1.2.1.1.1.0" {
		t.Errorf("summary = %q", out["summary"])
	}
}

func TestSNMPv1Trap(t *testing.T) {
	enterprise := tlv(0x06, []byte{0x2b, 0x06, 0x01, 0x04, 0x01, 0x09})
	msg := tlv(0x30, berInt(0), tlv(0x04, []byte("public")),
		tlv(0xa4, enterprise, tlv(0x40, []byte{192, 0, 2, 1}), berInt(6), berInt(1),
			tlv(0x43, []byte{0x64}), varbindList(tlv(0x02, []byte{1}))))
	out, tree := snmpTree(t, msg, 162)

	for field, want := range map[string]string{
		"snmp.version": "0", "snmp.enterprise": "1.3.6.1.4.1.9", "snmp.agent_addr": "192.0.2.1",
		"snmp.generic_trap": "6", "snmp.specific_trap": "1", "snmp.time_stamp": "100", "snmp.data": "4",
	} {
		if n, ok := find(tree, field); !ok || n.Value != want {
			t.Errorf("%s = %+v, want %q", field, n, want)
		}
	}
	if n, _ := find(tree, "snmp.generic_trap"); n.Label != "generic-trap: enterpriseSpecific (6)" {
		t.Errorf("generic-trap label = %q", n.Label)
	}
	if out["protocol"] != "SNMP" || out["summary"] != "trap 1.3.6.1.2.1.1.1.0" {
		t.Errorf("got %v / %q; port 162 is SNMP like 161", out["protocol"], out["summary"])
	}
}

func TestSNMPv3IsNotDissected(t *testing.T) {
	msg := tlv(0x30, berInt(3), tlv(0x30, berInt(1)), tlv(0x04, []byte("opaque")))
	out, tree := snmpTree(t, msg, 161)

	if n, _ := find(tree, "snmp.version"); n.Label != "version: v3 (3)" {
		t.Errorf("version label = %q", n.Label)
	}
	snmp, _ := find(tree, "snmp")
	if len(snmp.Children) != 2 || !strings.Contains(snmp.Children[1].Label, "not dissected") {
		t.Errorf("children = %+v, want version then the not-dissected node", snmp.Children)
	}
	if out["summary"] != "SNMPv3" {
		t.Errorf("summary = %q", out["summary"])
	}
}

// Malformed BER stops the walk at the element that failed, keeps what was read
// before it, and adds the malformed marker -- it never panics.
func TestSNMPMalformed(t *testing.T) {
	valid := snmpV2c(0xa0, tlv(0x02, []byte{1}), berInt(0), berInt(0), varbindList(tlv(0x05)))
	overrun := append([]byte{0x30, 0x82, 0xff, 0xff}, valid[2:]...)

	tests := []struct {
		name        string
		payload     []byte
		wantFields  []string
		malformedAt int
	}{
		{"indefinite length", []byte{0x30, 0x80, 0x02, 0x01, 0x01}, nil, 42},
		{"length overruns the datagram", overrun, nil, 42},
		{"not a sequence", []byte{0x04, 0x01, 0x41}, nil, 42},
		{"truncated after the version", valid[:5], nil, 42},
		{"wrong tag for the community", tlv(0x30, berInt(1), berInt(2)), []string{"snmp.version"}, 47},
		{
			"not a PDU",
			tlv(0x30, berInt(1), tlv(0x04, []byte("public")), berInt(2)),
			[]string{"snmp.version", "snmp.community"},
			55,
		},
		{
			"varbind OID is not an OID",
			snmpV2c(0xa0, tlv(0x02, []byte{1}), berInt(0), berInt(0), tlv(0x30, tlv(0x30, berInt(1), tlv(0x05)))),
			[]string{"snmp.request_id", "snmp.error_status", "snmp.error_index"},
			70,
		},
		{"empty payload sequence", tlv(0x30), nil, 44},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, tree := snmpTree(t, tt.payload, 161)
			if out["protocol"] != "SNMP" {
				t.Errorf("protocol = %v; the port still names it", out["protocol"])
			}
			bad, ok := find(tree, "_ws.malformed")
			if !ok || bad.Label != "[Malformed Packet]" {
				t.Fatalf("no malformed node in %+v", layerFields(tree))
			}
			if bad.Start != tt.malformedAt {
				t.Errorf("malformed starts at %d, want %d", bad.Start, tt.malformedAt)
			}
			for _, f := range tt.wantFields {
				if _, has := find(tree, f); !has {
					t.Errorf("%s decoded before the failure was dropped", f)
				}
			}
		})
	}
}

func TestSNMPEveryTruncationIsSafe(t *testing.T) {
	valid := snmpV2c(0xa2, tlv(0x02, []byte{1}), berInt(0), berInt(0),
		varbindList(tlv(0x04, []byte("NIAC simulated router"))))
	for n := range valid {
		_, tree := snmpTree(t, valid[:n], 161)
		if _, bad := find(tree, "_ws.malformed"); !bad && n > 0 {
			t.Errorf("truncated to %d of %d bytes was not marked malformed", n, len(valid))
		}
	}
}

func TestSNMPLongFormLength(t *testing.T) {
	long := strings.Repeat("x", 200)
	msg := snmpV2c(0xa2, tlv(0x02, []byte{1}), berInt(0), berInt(0), varbindList(tlv(0x04, []byte(long))))
	_, tree := snmpTree(t, msg, 161)

	n, ok := find(tree, "snmp.value.octets")
	if !ok || n.Value != long {
		t.Fatalf("octets = %q (found %v)", n.Value, ok)
	}
	if _, bad := find(tree, "_ws.malformed"); bad {
		t.Error("a long-form length was rejected")
	}
}
