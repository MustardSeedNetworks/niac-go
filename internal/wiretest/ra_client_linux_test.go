//go:build linux && integration

package wiretest_test

import (
	"net"
	"net/netip"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// acceptRouterAdvertisements readies the test end to act on advertisements.
// The veth end accepts them by default; what must not outlive the test is the
// route and the addresses the kernel took from them, which later tests share.
func acceptRouterAdvertisements(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		_ = exec.Command("ip", "-6", "route", "flush", "dev", testIface, "proto", "ra").Run()
		_ = exec.Command("ip", "-6", "addr", "flush", "dev", testIface, "scope", "global").Run()
	})
}

// assertKernelLearnedRouter fails unless the kernel installed a default route
// through router. The kernel does that only for an advertisement it considers
// valid (link-local source, hop limit 255, correct checksum), which a capture
// alone does not prove. There can be several RA-learned routes: every router
// on the segment that advertises gets one.
func assertKernelLearnedRouter(t *testing.T, router netip.Addr) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !slices.Contains(learnedDefaultGateways(t), router) && time.Now().Before(deadline) {
		time.Sleep(250 * time.Millisecond)
	}
	if gateways := learnedDefaultGateways(t); !slices.Contains(gateways, router) {
		t.Errorf("the client's kernel did not accept the advertisement from %s: default gateways %v\n%s",
			router, gateways, ip(t, "-6", "route", "show", "dev", testIface))
	}
}

func learnedDefaultGateways(t *testing.T) []netip.Addr {
	t.Helper()
	var gateways []netip.Addr
	for line := range strings.SplitSeq(ip(t, "-6", "route", "show", "default", "dev", testIface), "\n") {
		fields := strings.Fields(line)
		if !strings.Contains(line, "proto ra") {
			continue
		}
		if i := slices.Index(fields, "via"); i >= 0 && i+1 < len(fields) {
			if gateway, err := netip.ParseAddr(fields[i+1]); err == nil {
				gateways = append(gateways, gateway)
			}
		}
	}
	return gateways
}

// awaitAutoconfiguredAddress waits for the client kernel to accept the
// advertisement and form an address in prefix, which it does only for a valid
// one (link-local source, hop limit 255, correct checksum, autonomous flag).
func awaitAutoconfiguredAddress(t *testing.T, prefix netip.Prefix) netip.Addr {
	t.Helper()
	iface, err := net.InterfaceByName(testIface)
	if err != nil {
		t.Fatalf("interface %s: %v", testIface, err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		addresses, addrErr := iface.Addrs()
		if addrErr != nil {
			t.Fatalf("addresses of %s: %v", testIface, addrErr)
		}
		for _, address := range addresses {
			if configured, parseErr := netip.ParsePrefix(address.String()); parseErr == nil &&
				prefix.Contains(configured.Addr()) {
				return configured.Addr()
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the client kernel formed no address in %s; %s has %v\n%s",
				prefix, testIface, addresses, ip(t, "-6", "addr", "show", "dev", testIface))
		}
		time.Sleep(250 * time.Millisecond)
	}
}
