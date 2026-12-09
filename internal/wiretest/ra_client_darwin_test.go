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

const acceptRtadvSysctl = "net.inet6.ip6.accept_rtadv"

// acceptRouterAdvertisements makes the macOS kernel act on advertisements
// heard on the test end: the global switch on, IPv6 enabled on the feth, and
// autoconfiguration started, which is what sends solicitations and installs
// the router, prefix addresses and default route. The sysctl is restored, and
// the route and addresses removed, when the test ends.
func acceptRouterAdvertisements(t *testing.T) {
	t.Helper()
	previous, err := exec.Command("sysctl", "-n", acceptRtadvSysctl).Output()
	if err != nil {
		t.Fatalf("reading %s: %v", acceptRtadvSysctl, err)
	}
	if value := strings.TrimSpace(string(previous)); value != "1" {
		if err = run("sysctl", "-w", acceptRtadvSysctl+"=1"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = run("sysctl", "-w", acceptRtadvSysctl+"="+value) })
	}
	if err = run("ifconfig", testIface, "inet6", "-ifdisabled"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = run("ifconfig", testIface, "inet6", "-autoconf")
		_ = run("route", "-n", "delete", "-inet6", "default", "-ifscope", testIface)
		for _, address := range globalAddresses(t) {
			_ = run("ifconfig", testIface, "inet6", address.String(), "delete")
		}
	})
	if err = run("ifconfig", testIface, "inet6", "autoconf"); err != nil {
		t.Fatal(err)
	}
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

// learnedDefaultGateway is the next hop of the IPv6 default route on the test
// end, read from the routing table, if the kernel installed one.
func learnedDefaultGateway(t *testing.T) (netip.Addr, bool) {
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
		return unscoped(netip.AddrFrom16(gateway.IP)), true
	}
	return netip.Addr{}, false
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
