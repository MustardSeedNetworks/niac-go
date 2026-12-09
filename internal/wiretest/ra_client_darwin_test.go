//go:build darwin && integration

package wiretest_test

import (
	"net/netip"
	"testing"
)

// The macOS kernel does not act on advertisements heard on the feth test end,
// so the kernel's side of the exchange (the default route and the SLAAC
// address it takes from a valid advertisement) is asserted on Linux only. The
// advertisements themselves are asserted on both, and the parity transcript
// compares them field for field.
//
// This was tried and measured on the CI runner rather than assumed: with
// net.inet6.ip6.accept_rtadv=1 and net.inet6.ip6.forwarding=0, a link-local
// address configured on the feth, `ifconfig inet6 autoconf` and
// `ndp -i <if> accept_rtadv`, the interface's ND flags stayed PERFORMNUD|DAD
// (no ACCEPT_RTADV), the kernel sent no solicitation, and `ndp -rn`, `ndp -pn`
// and the routing table stayed empty of the advertising router. Router
// discovery on macOS belongs to configd's IPConfiguration agent, which does not
// manage a feth.
func acceptRouterAdvertisements(*testing.T) {}

func assertKernelLearnedRouter(t *testing.T, router netip.Addr) {
	t.Helper()
	t.Logf("macOS kernel acceptance of the advertisement from %s is not asserted; see ra_client_darwin_test.go", router)
}

// awaitAutoconfiguredAddress is the address SLAAC would form from prefix and
// the client's MAC, which is what the kernel does on Linux: with no kernel
// autoconfiguration the test end is given the address so the routed echo is
// still exercised from inside the advertised prefix.
func awaitAutoconfiguredAddress(t *testing.T, prefix netip.Prefix) netip.Addr {
	t.Helper()
	address := prefix.Addr().As16()
	identifier := eui64LinkLocal(clientMAC(t))
	copy(address[8:], identifier[8:])
	return netip.AddrFrom16(address)
}
