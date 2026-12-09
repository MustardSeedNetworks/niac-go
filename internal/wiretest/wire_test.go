//go:build (linux || darwin) && integration

// Package wiretest drives a running simulation over a real wire.
//
// Every other test in this repo asserts on structs. This one asserts on frames:
// the daemon serves a generated pack on one end of a virtual cable, and the
// test reads what actually arrives on the other. A responder that satisfies its
// unit tests and emits nothing — or emits the wrong field — fails here and
// nowhere else.
//
// The cable is a veth pair inside a network namespace on Linux
// (harness_linux_test.go) and a feth pair on macOS (harness_darwin_test.go).
// The assertions are the same on both, so a suite that passes on each is the
// evidence that the two platforms put the same frames on the wire.
package wiretest_test

import (
	"net"
	"net/netip"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// The test end carries one address, because an SNMP client needs a source
// address to be answered at. That is the client's own address and nothing
// simulated: the invariant that matters is that no *simulated* address is
// assigned to a kernel interface, which TestNoSimulatedAddressIsOnAKernelInterface
// asserts.
const (
	// The pack's transit network. clientCIDR is below the authored DHCP pool
	// (.100-.199) so it can never collide with a lease the simulation hands out.
	clientCIDR = "10.254.200.50/24"
)

// requireWire fails a test that somehow ran off the wire, so a missing
// interface is reported as the setup fault it is rather than as a protocol
// timeout twenty seconds later.
func requireWire(t *testing.T) {
	t.Helper()
	if reason := inWire(); reason != "" {
		t.Fatal(reason)
	}
	for _, name := range []string{simIface, testIface} {
		if _, err := net.InterfaceByName(name); err != nil {
			t.Fatalf("interface %s is missing: %v", name, err)
		}
	}
}

// siteRoutes is every network of a compiled topology the test end reaches
// through a gateway rather than on-link: the IPv4 networks in 10/8 other than
// the one the tester is plugged into. Each is routed on its own rather than as
// the 10/8 supernet so that, on a host whose routing table the suite shares,
// nothing the host itself reaches in 10/8 is pulled onto the test cable.
func siteRoutes(topology fabric.Topology, attached string) []netip.Prefix {
	sites := netip.MustParsePrefix("10.0.0.0/8")
	var routes []netip.Prefix
	for _, network := range topology.Networks {
		if network.Name == attached || !sites.Overlaps(network.Prefix) {
			continue
		}
		routes = append(routes, network.Prefix)
	}
	return routes
}
