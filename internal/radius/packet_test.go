package radius_test

import (
	"bytes"
	"encoding/hex"
	"slices"
	"testing"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/radius"
)

// accessRequest is the example packet of RFC 2865 section 7.1.
const accessRequest = "010000380f403f9473978057bd83d5cb98f4227a01066e656d6f" +
	"02120dbe708d93d413ce3196e43f782a0aee0406c0a80110050600000003"

func decodeHex(tb testing.TB, text string) []byte {
	tb.Helper()
	data, err := hex.DecodeString(text)
	if err != nil {
		tb.Fatal(err)
	}
	return data
}

func TestParseReadsTheRFCExample(t *testing.T) {
	t.Parallel()
	data := decodeHex(t, accessRequest)
	packet, err := radius.Parse(append(slices.Clone(data), 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if packet.Code != radius.CodeAccessRequest || packet.ID != 0 || len(packet.Attributes) != 4 {
		t.Fatalf("read %+v", packet)
	}
	if name, found := packet.Get(1); !found || string(name) != "nemo" {
		t.Errorf("User-Name = %q, %v", name, found)
	}
	if _, found := packet.Get(radius.AttributeEAPMessage); found {
		t.Error("found an EAP-Message that is not there")
	}
	if out, marshalErr := packet.Marshal(); marshalErr != nil || !bytes.Equal(out, data) {
		t.Errorf("written as %x, %v", out, marshalErr)
	}
}

func TestParseRefusesBadLengths(t *testing.T) {
	t.Parallel()
	header := func(length uint16, attributes ...byte) []byte {
		return append(append([]byte{1, 0, byte(length >> 8), byte(length)}, make([]byte, 16)...), attributes...)
	}
	for name, data := range map[string][]byte{
		"empty":                    nil,
		"short header":             make([]byte, 19),
		"length below the header":  header(19),
		"length past the data":     header(21),
		"length past the maximum":  header(4097, make([]byte, 4077)...),
		"attribute header cut":     header(21, 1),
		"attribute of length zero": header(22, 1, 0),
		"attribute of length one":  header(22, 1, 1),
		"attribute past the end":   header(23, 1, 4, 'a'),
	} {
		if packet, err := radius.Parse(data); err == nil {
			t.Errorf("%s: read %+v", name, packet)
		}
	}
}

func TestEAPMessageIsSplitAndJoined(t *testing.T) {
	t.Parallel()
	message := bytes.Repeat([]byte{1, 2, 3}, 200)
	packet := &radius.Packet{Code: radius.CodeAccessChallenge}
	packet.AddEAPMessage(message)
	if len(packet.Attributes) != 3 {
		t.Fatalf("600 octets in %d attributes, want 3", len(packet.Attributes))
	}
	if got, err := packet.EAPMessage(); err != nil || !bytes.Equal(got, message) {
		t.Errorf("joined to %x, %v", got, err)
	}

	packet.Attributes = slices.Insert(packet.Attributes, 1, radius.Attribute{Type: 1, Value: []byte("a")})
	if _, err := packet.EAPMessage(); err == nil {
		t.Error("pieces that stand apart were joined")
	}
}

func TestMarshalRefusesWhatDoesNotFit(t *testing.T) {
	t.Parallel()
	long := &radius.Packet{Attributes: []radius.Attribute{{Type: 1, Value: make([]byte, 254)}}}
	if _, err := long.Marshal(); err == nil {
		t.Error("attribute value of 254 octets was accepted")
	}
	big := &radius.Packet{}
	big.AddEAPMessage(make([]byte, radius.MaxPacketLen))
	if _, err := big.Marshal(); err == nil {
		t.Error("packet above 4096 octets was accepted")
	}
}

// FuzzParse holds every accepted packet to a second reader and to a round trip.
func FuzzParse(f *testing.F) {
	f.Add([]byte{})
	f.Add(decodeHex(f, accessRequest))
	f.Add(append(append([]byte{11, 1, 0, 25}, make([]byte, 16)...), 79, 5, 3, 1, 0))
	f.Add(append(append([]byte{1, 1, 0, 22}, make([]byte, 16)...), 79, 0))
	f.Add(append(append([]byte{1, 1, 0, 22}, make([]byte, 16)...), 79, 2))
	f.Fuzz(func(t *testing.T, data []byte) {
		packet, err := radius.Parse(data)
		if err != nil {
			return
		}
		out, err := packet.Marshal()
		if err != nil || !bytes.Equal(out, data[:len(out)]) {
			t.Fatalf("written as %x, %v", out, err)
		}
		checkAttributes(t, out, packet)
		if _, err = packet.EAPMessage(); err != nil && len(packet.Attributes) < 3 {
			t.Fatalf("fewer than three attributes cannot stand apart: %v", err)
		}
	})
}

func checkAttributes(t *testing.T, data []byte, packet *radius.Packet) {
	t.Helper()
	var other layers.RADIUS
	if err := other.DecodeFromBytes(data, gopacket.NilDecodeFeedback); err != nil {
		t.Fatalf("gopacket refuses the packet: %v", err)
	}
	// gopacket leaves out an attribute that has no value.
	filled := slices.DeleteFunc(slices.Clone(packet.Attributes), func(attribute radius.Attribute) bool {
		return len(attribute.Value) == 0
	})
	if !slices.EqualFunc(filled, other.Attributes, func(ours radius.Attribute, theirs layers.RADIUSAttribute) bool {
		return uint8(ours.Type) == uint8(theirs.Type) && bytes.Equal(ours.Value, theirs.Value)
	}) {
		t.Fatalf("gopacket reads %+v, not %+v", other.Attributes, filled)
	}
}
