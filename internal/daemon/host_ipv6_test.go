package daemon

import (
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

func attachmentTopology(iface string, prefixV6 netip.Prefix, tagged bool) *fabric.Topology {
	return &fabric.Topology{
		Binding: fabric.CompiledBinding{
			Binding: fabric.Binding{Interface: iface}, Network: "tester-net", WireTagged: tagged,
		},
		Networks: []fabric.Network{
			{Name: "core", PrefixV6: netip.MustParsePrefix("fd00:51:d2::/64")},
			{Name: "tester-net", PrefixV6: prefixV6},
		},
	}
}

func TestAttachmentPrefixV6(t *testing.T) {
	attachment := netip.MustParsePrefix("fd00:51:c8::/64")
	cases := []struct {
		name     string
		topology *fabric.Topology
		want     netip.Prefix
	}{
		{"untagged attachment with IPv6", attachmentTopology("en10", attachment, false), attachment},
		{"trunk: advertisements leave tagged", attachmentTopology("en10", attachment, true), netip.Prefix{}},
		{"IPv4-only attachment", attachmentTopology("en10", netip.Prefix{}, false), netip.Prefix{}},
		{"flat scenario", nil, netip.Prefix{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := attachmentPrefixV6(tc.topology)
			if got != tc.want || ok != tc.want.IsValid() {
				t.Errorf("attachmentPrefixV6() = %s, %v; want %s", got, ok, tc.want)
			}
		})
	}
}

func TestSimulatedHostAddresses(t *testing.T) {
	prefix := netip.MustParsePrefix("fd00:51:c8::/64")
	addrs := []net.Addr{
		&net.IPNet{IP: net.ParseIP("fe80::2d:de10:8c83:b5a8"), Mask: net.CIDRMask(64, 128)},
		&net.IPNet{IP: net.ParseIP("fd00:51:c8::1c3b:9df2"), Mask: net.CIDRMask(64, 128)},
		&net.IPNet{IP: net.ParseIP("fda0:79f:ba17:1::1"), Mask: net.CIDRMask(64, 128)},
		&net.IPNet{IP: net.ParseIP("10.51.210.50"), Mask: net.CIDRMask(24, 32)},
		&net.IPAddr{IP: net.ParseIP("fd00:51:c8::9")},
	}
	got := simulatedHostAddresses(addrs, prefix)
	want := []netip.Addr{netip.MustParseAddr("fd00:51:c8::1c3b:9df2")}
	if !slices.Equal(got, want) {
		t.Errorf("simulatedHostAddresses() = %v, want %v", got, want)
	}
}

// The watch reads the real NIC. Loopback carries ::1 on every platform, so a
// "simulated prefix" of ::1/128 stands in for an address the host took.
func TestHostAddressWatchReportsATakenAddressUntilItIsGone(t *testing.T) {
	loopback := ipv6LoopbackInterface(t)
	taken := attachmentTopology(loopback, netip.MustParsePrefix("::1/128"), false)
	gone := attachmentTopology(loopback, netip.MustParsePrefix("fd00:51:c8::/64"), false)
	var watch hostAddressWatch
	start := time.Now()

	warning := watch.check(taken, start)
	if warning == nil || warning.Code != fabric.CodeHostIPv6Autoconf {
		t.Fatalf("check() = %+v, want a %s warning", warning, fabric.CodeHostIPv6Autoconf)
	}
	if !strings.Contains(warning.Message, "::1") || !strings.Contains(warning.Hint, "::1") {
		t.Errorf("warning %+v does not name the address it took and how to remove it", warning)
	}
	if again := watch.check(gone, start.Add(time.Second)); again != warning {
		t.Errorf("check() within %s re-read the NIC: %+v", hostAddressRecheck, again)
	}
	if later := watch.check(gone, start.Add(hostAddressRecheck)); later != nil {
		t.Errorf("check() after the address is gone = %+v, want none", later)
	}
}

func ipv6LoopbackInterface(t *testing.T) string {
	t.Helper()
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, iface := range interfaces {
		addrs, _ := iface.Addrs()
		if iface.Flags&net.FlagLoopback != 0 &&
			len(simulatedHostAddresses(addrs, netip.MustParsePrefix("::1/128"))) > 0 {
			return iface.Name
		}
	}
	t.Skip("no loopback interface carries ::1")
	return ""
}
