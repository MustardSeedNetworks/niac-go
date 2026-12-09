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

// learnedDefaultGateway is the next hop of the default route the kernel
// installed from an advertisement, if it installed one.
func learnedDefaultGateway(t *testing.T) (netip.Addr, bool) {
	t.Helper()
	for line := range strings.SplitSeq(ip(t, "-6", "route", "show", "default", "dev", testIface), "\n") {
		fields := strings.Fields(line)
		if !strings.Contains(line, "proto ra") {
			continue
		}
		if i := slices.Index(fields, "via"); i >= 0 && i+1 < len(fields) {
			if gateway, err := netip.ParseAddr(fields[i+1]); err == nil {
				return gateway, true
			}
		}
	}
	return netip.Addr{}, false
}
