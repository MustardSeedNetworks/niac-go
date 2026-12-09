//go:build linux && integration

package wiretest_test

import (
	"net/netip"
	"os/exec"
	"slices"
	"strings"
	"testing"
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

// learnedDefaultGateways are the next hops of the default routes the kernel
// installed from advertisements. There can be several: every router on the
// segment that advertises gets one.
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

// raState is what the kernel holds for the test end, for a failure message.
func raState(t *testing.T) string {
	t.Helper()
	return ip(t, "-6", "addr", "show", "dev", testIface) + ip(t, "-6", "route", "show", "dev", testIface)
}
