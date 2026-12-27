package scenario_test

import (
	"testing"
)

// testPackProtocolConfigIsPinned holds the protocol-config digest to its job: a
// change to what a pack's devices answer on the wire moves it, while the digests
// that pin identity and wiring stay put, so only this one catches the change. The
// SNMP community reaches every SNMP agent in the pack; the request is changed
// rather than a generated config because a fixture result is shared and
// read-only.
func testPackProtocolConfigIsPinned(t *testing.T, fixture *packFixture) {
	pack := hospitalPack(t)
	if pack.Manifest.ProtocolConfigSHA256 == "" {
		t.Fatalf("%q pins no protocol-config digest", pack.ID)
	}

	changed := pack.Request
	changed.SNMPCommunity += "-changed"
	got := fixture.request(t, pack.ID+"/changed-community", changed).Manifest.Parity()

	if got.ProtocolConfigSHA256 == pack.Manifest.ProtocolConfigSHA256 {
		t.Error("changing every device's SNMP community did not move the protocol-config digest")
	}
	if got == pack.Manifest {
		t.Error("a changed protocol config still satisfies the pack's pinned parity")
	}
	want := pack.Manifest
	want.ProtocolConfigSHA256 = got.ProtocolConfigSHA256
	if got != want {
		t.Errorf("only the protocol-config digest should move:\n got  %#v\n want %#v", got, want)
	}
}
