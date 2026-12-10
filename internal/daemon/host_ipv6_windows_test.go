package daemon

import "testing"

func TestWindowsAcceptsRouterAdvertisements(t *testing.T) {
	const header = "Interface Ethernet Parameters\r\n----------------------------------------------\r\n" +
		"IfLuid                             : ethernet_32769\r\n"
	cases := []struct {
		name, netsh string
		want        bool
	}{
		{"enabled", header + "Router Discovery                   : enabled\r\n", true},
		{"dhcp", header + "Router Discovery                   : dhcp\r\n", true},
		{"disabled", header + "Router Discovery                   : disabled\r\n", false},
		{"no IPv6 entry", "Element not found.\r\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := windowsAcceptsRouterAdvertisements(tc.netsh); got != tc.want {
				t.Errorf("windowsAcceptsRouterAdvertisements() = %v, want %v", got, tc.want)
			}
		})
	}
}
