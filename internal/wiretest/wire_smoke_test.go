//go:build (linux || darwin) && integration

package wiretest_test

import (
	"net"
	"net/netip"
	"testing"
)

// The wire is a precondition for every assertion in this package, so it gets
// its own test: when the wire pair is what broke, a protocol test failing on
// "no response" points at the responder and wastes the hour.
func TestWireExistsAndIsUp(t *testing.T) {
	requireWire(t)

	for _, name := range []string{simIface, testIface} {
		iface, err := net.InterfaceByName(name)
		if err != nil {
			t.Fatalf("interface %s: %v", name, err)
		}
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagRunning == 0 {
			t.Errorf("%s flags = %v, want up and running", name, iface.Flags)
		}
	}
}

// No simulated address may be assigned to a kernel interface. If one ever is,
// the kernel starts answering ARP and emitting ICMP unreachables on behalf of
// the simulation, and an assertion can pass against the kernel instead of
// against NIAC — the worst kind of green.
func TestNoSimulatedAddressIsOnAKernelInterface(t *testing.T) {
	requireWire(t)

	gateway := netip.MustParseAddr(transitGateway)
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatalf("listing kernel addresses: %v", err)
	}
	for _, addr := range addrs {
		prefix, parseErr := netip.ParsePrefix(addr.String())
		if parseErr != nil {
			continue
		}
		if prefix.Addr() == gateway {
			t.Errorf("the simulated gateway %s is assigned to a kernel interface, so the kernel can answer for it",
				gateway)
		}
	}
}
