//go:build darwin && integration

package wiretest_test

import (
	"net"
	"net/netip"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/net/route"
)

// acceptRouterAdvertisements makes the macOS kernel act on advertisements
// heard on the test end. A host that forwards IPv6 is a router and ignores
// them, so the two sysctls are set for the test and put back after it. A feth
// comes up with no IPv6 at all (configd, which gives an ethernet its
// link-local address, does not manage it), so the link-local address a host
// would derive from the MAC is configured and autoconfiguration started: that
// is what sends solicitations and installs the router, prefix addresses and
// default route. Both are removed when the test ends.
func acceptRouterAdvertisements(t *testing.T) {
	t.Helper()
	setSysctl(t, "net.inet6.ip6.accept_rtadv", "1")
	setSysctl(t, "net.inet6.ip6.forwarding", "0")
	if err := run("ifconfig", testIface, "inet6", "-ifdisabled"); err != nil {
		t.Fatal(err)
	}
	linkLocal := eui64LinkLocal(clientMAC(t)).String()
	t.Cleanup(func() {
		_ = run("ndp", "-i", testIface, "--", "-accept_rtadv")
		_ = run("ifconfig", testIface, "inet6", "-autoconf")
		_ = run("ifconfig", testIface, "inet6", linkLocal, "delete")
		_ = run("route", "-n", "delete", "-inet6", "default", "-ifscope", testIface)
		for _, address := range globalAddresses(t) {
			_ = run("ifconfig", testIface, "inet6", address.String(), "delete")
		}
	})
	if err := run("ifconfig", testIface, "inet6", linkLocal, "prefixlen", "64"); err != nil {
		t.Fatal(err)
	}
	if err := run("ifconfig", testIface, "inet6", "autoconf"); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("ndp", "-i", testIface, "accept_rtadv").CombinedOutput()
	t.Logf("ndp -i %s accept_rtadv: %v\n%s%s", testIface, err, out, raState(t))
}

// setSysctl sets name to value for the rest of the test.
func setSysctl(t *testing.T, name, value string) {
	t.Helper()
	previous, err := exec.Command("sysctl", "-n", name).Output()
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	was := strings.TrimSpace(string(previous))
	if was == value {
		return
	}
	if err = run("sysctl", "-w", name+"="+value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run("sysctl", "-w", name+"="+was) })
}

func globalAddresses(t *testing.T) []netip.Addr {
	t.Helper()
	iface, err := net.InterfaceByName(testIface)
	if err != nil {
		t.Logf("interface %s: %v", testIface, err)
		return nil
	}
	addresses, err := iface.Addrs()
	if err != nil {
		t.Logf("addresses of %s: %v", testIface, err)
		return nil
	}
	var global []netip.Addr
	for _, address := range addresses {
		if prefix, parseErr := netip.ParsePrefix(address.String()); parseErr == nil &&
			prefix.Addr().Is6() && !prefix.Addr().IsLinkLocalUnicast() {
			global = append(global, prefix.Addr())
		}
	}
	return global
}

// learnedDefaultGateways are the next hops of the IPv6 default routes on the
// test end, read from the routing table.
func learnedDefaultGateways(t *testing.T) []netip.Addr {
	t.Helper()
	iface, err := net.InterfaceByName(testIface)
	if err != nil {
		t.Fatalf("interface %s: %v", testIface, err)
	}
	rib, err := route.FetchRIB(syscall.AF_INET6, route.RIBTypeRoute, 0)
	if err != nil {
		t.Fatalf("reading the routing table: %v", err)
	}
	messages, err := route.ParseRIB(route.RIBTypeRoute, rib)
	if err != nil {
		t.Fatalf("parsing the routing table: %v", err)
	}
	var gateways []netip.Addr
	for _, message := range messages {
		entry, ok := message.(*route.RouteMessage)
		if !ok || entry.Index != iface.Index || entry.Flags&syscall.RTF_GATEWAY == 0 {
			continue
		}
		destination, isInet6 := entry.Addrs[syscall.RTAX_DST].(*route.Inet6Addr)
		gateway, hasGateway := entry.Addrs[syscall.RTAX_GATEWAY].(*route.Inet6Addr)
		if !isInet6 || !hasGateway || netip.AddrFrom16(destination.IP) != netip.IPv6Unspecified() {
			continue
		}
		gateways = append(gateways, unscoped(netip.AddrFrom16(gateway.IP)))
	}
	return gateways
}

// raState is what the kernel holds for the test end, for a failure message.
func raState(t *testing.T) string {
	t.Helper()
	var report strings.Builder
	for _, command := range [][]string{
		{"sysctl", "net.inet6.ip6.accept_rtadv", "net.inet6.ip6.forwarding"},
		{"ifconfig", testIface},
		{"ndp", "-i", testIface},
		{"ndp", "-rn"},
		{"ndp", "-pn"},
		{"netstat", "-rn", "-f", "inet6"},
	} {
		out, _ := exec.Command(command[0], command[1:]...).CombinedOutput()
		report.WriteString("$ " + strings.Join(command, " ") + "\n" + string(out))
	}
	return report.String()
}

// unscoped drops the interface index the BSD kernels embed in bytes 2-3 of a
// link-local address, so that it compares with the address on the wire.
func unscoped(address netip.Addr) netip.Addr {
	if !address.IsLinkLocalUnicast() {
		return address
	}
	raw := address.As16()
	raw[2], raw[3] = 0, 0
	return netip.AddrFrom16(raw)
}
