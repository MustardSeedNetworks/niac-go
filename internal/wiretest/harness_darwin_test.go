//go:build darwin && integration

package wiretest_test

import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/net/route"
)

// The darwin cable is a feth pair: two fake-ethernet interfaces peered so that
// a frame written on one is received on the other, which is what a veth pair
// is on Linux. macOS has no network namespaces, so both ends sit in the host's
// one routing table. The simulated end carries no address, so the kernel never
// answers for a simulated device; the test end's routes are scoped to the
// networks a scenario authors (siteRoutes, transitSites) so that the run never
// takes over anything else the host reaches in 10/8.
const (
	simIface  = "feth2600" // the daemon binds this end
	testIface = "feth2601" // the test client drives this end
)

// transitSites is what the test end routes through the transit gateway for
// the authored fixtures: their routed networks are 10.77/16 and the transit
// block's other /24s. Not 10/8, which would shadow every 10.x network the host
// reaches through its own default route for as long as the suite runs.
func transitSites() []netip.Prefix {
	return []netip.Prefix{
		netip.MustParsePrefix("10.77.0.0/16"),
		netip.MustParsePrefix("10.254.0.0/16"),
	}
}

// TestMain builds the feth pair, runs the suite and destroys the pair, which
// also drops every address and route on it.
func TestMain(m *testing.M) {
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "wiretest: needs root to create a feth pair; run under sudo")
		os.Exit(0)
	}
	if err := setupFeth(); err != nil {
		teardownFeth()
		fmt.Fprintf(os.Stderr, "wiretest: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	teardownFeth()
	os.Exit(code)
}

func setupFeth() error {
	teardownFeth()
	steps := [][]string{
		{simIface, "create"},
		{testIface, "create"},
		{simIface, "peer", testIface},
		{simIface, "up"},
		{testIface, "up"},
	}
	for _, args := range steps {
		if out, err := exec.Command("ifconfig", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("ifconfig %s: %w\n%s", strings.Join(args, " "), err, out)
		}
	}
	return setAddress(clientCIDR, transitGateway, transitSites())
}

// teardownFeth is best-effort: on a clean run the pair does not exist yet.
func teardownFeth() {
	_ = exec.Command("ifconfig", simIface, "destroy").Run()
	_ = exec.Command("ifconfig", testIface, "destroy").Run()
}

func inWire() string {
	if os.Geteuid() != 0 {
		return "test is running without root; TestMain should have refused to start"
	}
	return ""
}

// readdress puts the test end on cidr and routes sites through gateway, as
// re-plugging a tester into another port would. Unlike Linux, removing an
// address on macOS leaves the routes through the old gateway in place, so they
// are deleted explicitly first.
func readdress(t *testing.T, cidr, gateway string, sites []netip.Prefix) {
	t.Helper()
	if err := setAddress(cidr, gateway, sites); err != nil {
		t.Fatal(err)
	}
}

func setAddress(cidr, gateway string, sites []netip.Prefix) error {
	stale, err := gatewayRoutes(testIface)
	if err != nil {
		return err
	}
	for _, prefix := range stale {
		if deleteErr := run("route", "-n", "delete", "-net", prefix.String()); deleteErr != nil {
			return deleteErr
		}
	}
	prefix, err := netip.ParsePrefix(cidr)
	if err != nil {
		return fmt.Errorf("parsing %s: %w", cidr, err)
	}
	mask := net.CIDRMask(prefix.Bits(), 32)
	if err = run("ifconfig", testIface, "inet", prefix.Addr().String(),
		"netmask", net.IP(mask).String()); err != nil {
		return err
	}
	for _, site := range sites {
		if err = run("route", "-n", "add", "-net", site.String(), gateway); err != nil {
			return err
		}
	}
	return nil
}

// gatewayRoutes lists the IPv4 routes through a gateway on the named
// interface, read from the kernel's routing table.
func gatewayRoutes(name string) ([]netip.Prefix, error) {
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return nil, fmt.Errorf("interface %s: %w", name, err)
	}
	rib, err := route.FetchRIB(syscall.AF_INET, route.RIBTypeRoute, 0)
	if err != nil {
		return nil, fmt.Errorf("reading the routing table: %w", err)
	}
	messages, err := route.ParseRIB(route.RIBTypeRoute, rib)
	if err != nil {
		return nil, fmt.Errorf("parsing the routing table: %w", err)
	}
	var prefixes []netip.Prefix
	for _, message := range messages {
		entry, ok := message.(*route.RouteMessage)
		if !ok || entry.Index != iface.Index || entry.Flags&syscall.RTF_GATEWAY == 0 {
			continue
		}
		destination, ok := entry.Addrs[syscall.RTAX_DST].(*route.Inet4Addr)
		if !ok {
			continue
		}
		bits := 32
		if mask, hasMask := entry.Addrs[syscall.RTAX_NETMASK].(*route.Inet4Addr); hasMask {
			bits, _ = net.IPMask(mask.IP[:]).Size()
		}
		prefixes = append(prefixes, netip.PrefixFrom(netip.AddrFrom4(destination.IP), bits))
	}
	return prefixes, nil
}

func run(name string, args ...string) error {
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, out)
	}
	return nil
}
