package daemon

import "testing"

func TestLinuxAcceptsRouterAdvertisements(t *testing.T) {
	cases := []struct {
		name   string
		values map[string]int
		want   bool
	}{
		{"defaults", map[string]int{"autoconf": 1, "accept_ra": 1}, true},
		{"accept_ra off", map[string]int{"autoconf": 1, "accept_ra": 0}, false},
		{"forwarding ignores accept_ra 1", map[string]int{"autoconf": 1, "accept_ra": 1, "forwarding": 1}, false},
		{"accept_ra 2 despite forwarding", map[string]int{"autoconf": 1, "accept_ra": 2, "forwarding": 1}, true},
		{"autoconf off", map[string]int{"autoconf": 0, "accept_ra": 1}, false},
		{"IPv6 disabled", map[string]int{"disable_ipv6": 1, "autoconf": 1, "accept_ra": 1}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := linuxAcceptsRouterAdvertisements(tc.values); got != tc.want {
				t.Errorf("linuxAcceptsRouterAdvertisements(%v) = %v, want %v", tc.values, got, tc.want)
			}
		})
	}
}
