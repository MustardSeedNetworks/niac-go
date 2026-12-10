package daemon

import "testing"

func TestDarwinAcceptsRouterAdvertisements(t *testing.T) {
	cases := []struct {
		name, ifconfig string
		want           bool
	}{
		{
			"configure IPv6 automatically",
			"en10: flags=8863<UP,BROADCAST,SMART,RUNNING,SIMPLEX,MULTICAST> mtu 1500\n" +
				"\teflags=400001c1<AUTOCONFIGURING,ACCEPT_RTADV,TXSTART,RXPOLL,FASTLN_ON>\n",
			true,
		},
		{
			"link-local only",
			"en10: flags=8863<UP,BROADCAST,SMART,RUNNING,SIMPLEX,MULTICAST> mtu 1500\n" +
				"\teflags=40000181<AUTOCONFIGURING,TXSTART,RXPOLL,FASTLN_ON>\n",
			false,
		},
		{"no extended flags", "lo0: flags=8049<UP,LOOPBACK,RUNNING,MULTICAST> mtu 16384\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := darwinAcceptsRouterAdvertisements(tc.ifconfig); got != tc.want {
				t.Errorf("darwinAcceptsRouterAdvertisements() = %v, want %v", got, tc.want)
			}
		})
	}
}
