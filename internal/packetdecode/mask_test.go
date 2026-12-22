package packetdecode_test

import (
	"bytes"
	"testing"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/packetdecode"
)

func usmMessage() []byte {
	usm := tlv(0x30, tlv(0x04, []byte("engine")), berInt(1), berInt(1), tlv(0x04, []byte("user")),
		tlv(0x04, []byte("DIGESTDIGEST")), tlv(0x04, []byte("SALTSALT")))
	return tlv(0x30, berInt(3), tlv(0x30, berInt(1)), tlv(0x04, usm), tlv(0x04, []byte("CIPHERTEXTCIPHERTEXT")))
}

// However much of a message there is, what is there of a secret is not shown.
func TestMaskedSNMPShowsNoSecretAtAnyLength(t *testing.T) {
	for name, message := range map[string][]byte{
		"v3": usmMessage(),
		"v1": tlv(0x30, berInt(0), tlv(0x04, []byte("public")),
			tlv(0xa0, tlv(0x02, []byte{1}), berInt(0), berInt(0), varbindList(tlv(0x05)))),
		"v2c": snmpV2c(0xa0, tlv(0x02, []byte{1}), berInt(0), berInt(0), varbindList(tlv(0x05))),
	} {
		for _, port := range []uint16{161, 1162} {
			whole := udpFrame(50000, port, message)
			header := len(whole) - len(message)
			for length := header + 1; length <= len(whole); length++ {
				got := packetdecode.MaskFrame(whole[:length], layers.LinkTypeEthernet, nil)
				if len(got) != length {
					t.Fatalf("%s: %d bytes became %d", name, length, len(got))
				}
				for _, secret := range []string{"public", "DIGEST", "SALT", "CIPHER"} {
					// The first two bytes: a frame cut short holds no more.
					if bytes.Contains(got[header:], []byte(secret[:2])) {
						t.Errorf("%s to port %d, first %d bytes: %q shows part of %s",
							name, port, length, got[header:], secret)
					}
				}
			}
		}
	}
}

func TestMaskKeepsAnSNMPv3PayloadSentInTheClear(t *testing.T) {
	usm := tlv(0x30, tlv(0x04, []byte("engine")), berInt(1), berInt(1), tlv(0x04, []byte("user")),
		tlv(0x04, []byte("DIGESTDIGEST")), tlv(0x04))
	message := tlv(0x30, berInt(3), tlv(0x30, berInt(1)), tlv(0x04, usm), tlv(0x30, tlv(0x04, []byte("context"))))
	got := packetdecode.MaskFrame(udpFrame(50000, 161, message), layers.LinkTypeEthernet, nil)
	if bytes.Contains(got, []byte("DIGEST")) || !bytes.Contains(got, []byte("context")) {
		t.Errorf("masked = %q", got)
	}
}
