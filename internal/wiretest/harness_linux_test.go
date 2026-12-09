//go:build linux && integration

package wiretest_test

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Both veth ends live in one dedicated namespace.
//
// NIAC does not bind sockets: capture.New opens libpcap on the interface and
// the responders match on the captured frame's fields (internal/protocols/udp.go
// keys SNMP off udp.DstPort == 161). So the host's snmpd was never a competitor
// for a bind. What the namespace actually prevents is the kernel itself
// answering for the simulated network — replying to ARP for, or returning ICMP
// unreachables about, addresses that exist only inside the simulation.
const (
	wireNS    = "niacwire"
	simIface  = "nw-sim"  // the daemon binds this end
	testIface = "nw-test" // the test client drives this end
	nsEnvVar  = "NIAC_WIRETEST_IN_NS"
)

// transitSites is what the test end routes through the transit gateway: every
// generated site sits in 10/8. The namespace has its own routing table, so the
// supernet hides nothing the host can reach.
func transitSites() []netip.Prefix {
	return []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
}

// TestMain builds the namespace once, then re-executes this test binary inside
// it. Entering a namespace in-process would mean setns(2) on a thread-locked
// goroutine, and neither libpcap handles nor the daemon's goroutines would
// reliably inherit it; re-exec makes every thread in the process start there.
func TestMain(m *testing.M) {
	if os.Getenv(nsEnvVar) == "1" {
		os.Exit(m.Run())
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(
			os.Stderr,
			"wiretest: needs root to create a network namespace; run under sudo",
		)
		os.Exit(0)
	}
	if _, err := exec.LookPath("ip"); err != nil {
		fmt.Fprintln(os.Stderr, "wiretest: iproute2 not installed")
		os.Exit(0)
	}

	if err := setupNamespace(); err != nil {
		teardownNamespace()
		fmt.Fprintf(os.Stderr, "wiretest: %v\n", err)
		os.Exit(1)
	}
	// Re-run ourselves inside the namespace with the same flags. Teardown is
	// explicit rather than deferred because this function ends in os.Exit.
	args := append([]string{"netns", "exec", wireNS, os.Args[0]}, os.Args[1:]...)
	cmd := exec.Command("ip", args...)
	cmd.Env = append(os.Environ(), nsEnvVar+"=1")
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin

	code := 0
	if err := cmd.Run(); err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			code = exit.ExitCode()
		} else {
			fmt.Fprintf(os.Stderr, "wiretest: re-exec failed: %v\n", err)
			code = 1
		}
	}
	teardownNamespace()
	os.Exit(code)
}

// setupNamespace creates the namespace and an unaddressed veth pair inside it.
func setupNamespace() error {
	teardownNamespace()
	steps := [][]string{
		{"netns", "add", wireNS},
		{"link", "add", testIface, "type", "veth", "peer", "name", simIface},
		{"link", "set", testIface, "netns", wireNS},
		{"link", "set", simIface, "netns", wireNS},
		{"netns", "exec", wireNS, "ip", "link", "set", "lo", "up"},
		{"netns", "exec", wireNS, "ip", "link", "set", testIface, "up"},
		{"netns", "exec", wireNS, "ip", "link", "set", simIface, "up"},
		{"netns", "exec", wireNS, "ip", "addr", "add", clientCIDR, "dev", testIface},
	}
	// A tester on this segment reaches the simulated sites the way any host
	// does: through the edge router. Without these routes the client can only
	// talk to devices on the transit network itself, and a pack's findings all
	// sit on site-internal devices.
	for _, site := range transitSites() {
		steps = append(steps, []string{
			"netns", "exec", wireNS, "ip", "route", "add", site.String(),
			"via", transitGateway, "dev", testIface,
		})
	}
	for _, args := range steps {
		if out, err := exec.Command("ip", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("ip %s: %w\n%s", strings.Join(args, " "), err, out)
		}
	}
	return nil
}

// teardownNamespace is best-effort: on a clean run the namespace does not exist
// yet, so a failure here is the normal case rather than an error.
func teardownNamespace() {
	_ = exec.Command("ip", "netns", "del", wireNS).Run()
	_ = exec.Command("ip", "link", "del", testIface).Run()
}

// inWire reports why the test is not on the wire, or "" when it is.
func inWire() string {
	if os.Getenv(nsEnvVar) != "1" {
		return "test is running outside the wire namespace; TestMain should have re-executed it"
	}
	return ""
}

// readdress puts the test end on cidr and routes sites through gateway, as
// re-plugging a tester into another port would. Flushing the addresses drops
// every route through the old gateway with them.
func readdress(t *testing.T, cidr, gateway string, sites []netip.Prefix) {
	t.Helper()
	ip(t, "addr", "flush", "dev", testIface)
	ip(t, "addr", "add", cidr, "dev", testIface)
	for _, site := range sites {
		ip(t, "route", "replace", site.String(), "via", gateway, "dev", testIface)
	}
}

// ip runs iproute2 and fails the test with the combined output, which is where
// ip puts its actual reason for refusing.
func ip(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("ip", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("ip %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}
