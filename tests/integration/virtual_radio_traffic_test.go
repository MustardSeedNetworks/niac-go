//go:build realdaemon && linux

package integration

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// client is a network namespace with one of the virtual radios in it: a
// computer of its own, as far as addresses and routes go. Empty is the host.
type client string

func newClient(t *testing.T, name, radio string) client {
	t.Helper()
	phy := strings.TrimSpace(root(t, "cat", "/sys/class/net/"+radio+"/phy80211/name"))
	root(t, "ip", "netns", "add", name)
	t.Cleanup(func() {
		// The kernel gives the radio back when the namespace ends, a moment later.
		root(t, "ip", "netns", "del", name)
		eventually(t, radio+" to come back", func() (string, bool) {
			out, err := exec.Command("ip", "link", "show", radio).CombinedOutput()
			return string(out), err == nil
		})
	})
	root(t, "iw", "phy", phy, "set", "netns", "name", name)
	c := client(name)
	c.run(t, "ip", "link", "set", radio, "up")
	return c
}

func (c client) command(args ...string) []string {
	if c == "" {
		return args
	}
	return append([]string{"ip", "netns", "exec", string(c)}, args...)
}

func (c client) run(t *testing.T, args ...string) string {
	t.Helper()
	return root(t, c.command(args...)...)
}

// try returns what a command said and whether it succeeded.
func (c client) try(args ...string) (string, bool) {
	out, err := exec.Command("sudo", c.command(args...)...).CombinedOutput()
	return string(out), err == nil
}

func (c client) reaches(t *testing.T, address string) {
	t.Helper()
	eventually(t, "an answer from "+address, func() (string, bool) {
		return c.try("ping", "-c", "1", "-W", "1", address)
	})
}

// lease asks for an address as a client does that just joined.
func (c client) lease(t *testing.T, radio string) string {
	t.Helper()
	// Its usual script would also rewrite the name servers of this host.
	script := filepath.Join(t.TempDir(), "leased")
	if err := os.WriteFile(script, []byte(`#!/bin/sh
[ "$1" = bound ] || exit 0
ip address replace "$ip/$mask" dev "$interface" && ip route replace default via "$router"
`), 0o755); err != nil {
		t.Fatal(err)
	}
	c.run(t, "udhcpc", "-i", radio, "-s", script, "-n", "-q", "-t", "5", "-T", "2")
	found := regexp.MustCompile(`inet (\S+)/`).FindStringSubmatch(c.run(t, "ip", "-4", "address", "show", "dev", radio))
	if found == nil {
		t.Fatal("the client got no address")
	}
	return found[1]
}

// accessPoints maps the BSSIDs on the air to NIAC's interfaces.
func accessPoints(t *testing.T) map[string]string {
	t.Helper()
	list := root(t, "iw", "dev")
	found := make(map[string]string)
	for _, match := range regexp.MustCompile(`Interface (niac\d+)[^I]*?addr (\S+)`).FindAllStringSubmatch(list, -1) {
		found[match[2]] = match[1]
	}
	if len(found) == 0 {
		t.Fatalf("no access point:\n%s", list)
	}
	return found
}

// hostShutOut checks that what keeps the host and the clients apart is still
// there, whatever ran on this host meanwhile. A program of this host that gave the
// access point an address or sent something there does no harm then, but it is
// shown who it was.
func hostShutOut(t *testing.T, accessPoint string) {
	t.Helper()
	queues := root(t, "tc", "-s", "qdisc", "show", "dev", accessPoint)
	filters := root(t, "tc", "filter", "show", "dev", accessPoint, "ingress")
	address := root(t, "ip", "address", "show", "dev", accessPoint)
	apart := strings.Contains(queues, "blackhole") && strings.Contains(queues, "ingress") &&
		strings.Contains(filters, "protocol all") && strings.Contains(filters, "matchall") &&
		strings.Contains(filters, "drop")
	silent := regexp.MustCompile(`qdisc blackhole.*\n.*\(dropped 0,`).MatchString(queues)
	if apart && silent && !strings.Contains(address, "inet") {
		return
	}
	status, _ := client("").try("networkctl", "status", "--no-pager", accessPoint)
	journal, _ := client("").try("journalctl", "--since", "-1min", "--no-pager")
	datagrams := root(t, "ss", "-uanp")
	packets := root(t, "ss", "-0", "-anp")
	seen := []string{address, queues, filters, status, datagrams, packets, journal}
	t.Log(strings.Join(seen, "\n"))
	if !apart {
		t.Errorf("the host and the clients are not kept apart on %s", accessPoint)
	}
}

// author replaces the daemon's scenario with a ward: a router with DHCP, two
// access points of one network and a name server behind the router.
func (d *radioDaemon) author(t *testing.T, radios []airRadio) {
	t.Helper()
	var scenario strings.Builder
	scenario.WriteString(`networks:
  - {name: ward-lan, subnet: 192.0.2.0/24}
  - {name: servers, subnet: 198.51.100.0/24}
attachments:
  - {name: tester, connect: ward-lan}
devices:
  - name: rtr-01
    type: router
    mac: "02:00:00:00:02:01"
    icmp: {enabled: true}
    snmp_agent: {enabled: true, community: public}
    dhcp:
      pool_start: "192.0.2.100"
      pool_end: "192.0.2.110"
      subnet_mask: "255.255.255.0"
      router: "192.0.2.1"
      domain_name_servers: ["198.51.100.10"]
    interfaces:
      - {name: Gi0/0/1, network: ward-lan, address: 192.0.2.1/24}
      - {name: Gi0/0/2, network: servers, address: 198.51.100.1/24}
  - name: srv-01
    type: server
    mac: "02:00:00:00:02:10"
    icmp: {enabled: true}
    dns:
      forward_records:
        - {name: "srv-01.ward.example", ip: "198.51.100.10"}
    interfaces:
      - {name: eth0, network: servers, address: 198.51.100.10/24}
`)
	for index, radio := range radios {
		fmt.Fprintf(&scenario, `  - name: ap-%d
    type: ap
    mac: "02:00:00:00:01:%02x"
    icmp: {enabled: true}
    snmp_agent: {enabled: true, community: public}
    interfaces:
      - {name: Gi0, network: ward-lan, address: 192.0.2.%d/24}
      - {name: Dot11Radio0, type: ieee80211}
    wifi:
      radios:
        - {interface: Dot11Radio0, ssid: ward, bssid: "%s", band: %s, channel: %d, tx_power_dbm: 17}
`, index, index+1, index+10, radio.bssid, radio.band, radio.channel)
	}
	path := filepath.Join(d.home, "library", "networks", "air.yaml")
	if err := os.WriteFile(path, []byte(scenario.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	d.attachment = "tester"
}

func (d *radioDaemon) status(t *testing.T) string {
	t.Helper()
	command := exec.Command(d.niac, append([]string{"status"}, d.connect...)...)
	command.Env = d.env
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("status: %v\n%s", err, out)
	}
	return string(out)
}

// TestVirtualRadio_AClientUsesTheSimulation is a visitor with a laptop: it
// joins, gets an address, resolves a name, polls a device, walks to the next
// access point and keeps working, and never meets the real network.
func TestVirtualRadio_AClientUsesTheSimulation(t *testing.T) {
	useOnce(t)
	wire := managementWire(t)
	const station = "niacnms0"
	radios := threeRadios()[:2]
	d := newRadioDaemonOn(t, wire, radios)
	d.author(t, radios)
	laptop := newClient(t, "laptop", scannerRadio)
	before := hostRadios(t)
	out, ok := d.start(radios)
	if !ok {
		t.Fatalf("start refused:\n%s", out)
	}
	onAir := accessPoints(t)
	for _, accessPoint := range onAir {
		hostShutOut(t, accessPoint)
		isolated(t, accessPoint)
	}

	laptopMAC := strings.TrimSpace(laptop.run(t, "cat", "/sys/class/net/"+scannerRadio+"/address"))
	stationMAC := strings.TrimSpace(root(t, "cat", "/sys/class/net/"+station+"/address"))
	onWire := overhear(t, "-i", station, "-e", "ether src "+laptopMAC)
	onLaptop := overhearAt(t, laptop, "-i", scannerRadio, "-e", "ether src "+stationMAC)

	supplicant := startSupplicantAt(t, laptop, scannerRadio, "ward")
	supplicant.joined(t, radios[0].bssid)
	address := laptop.lease(t, scannerRadio)
	if !strings.HasPrefix(address, "192.0.2.10") {
		t.Errorf("the client got %s, not one of the pool", address)
	}
	laptop.reaches(t, "192.0.2.1")
	laptop.reaches(t, "198.51.100.10")
	resolved := laptop.run(t, "dig", "+short", "+time=2", "@198.51.100.10", "srv-01.ward.example")
	if resolved != "198.51.100.10\n" {
		t.Errorf("the name resolves to %q", resolved)
	}
	system := laptop.run(t, "snmpwalk", "-v2c", "-c", "public", "-t", "2", "-r", "3", "192.0.2.1", "1.3.6.1.2.1.1")
	if !strings.Contains(system, "rtr-01") {
		t.Errorf("the router says over SNMP:\n%s", system)
	}

	// The wire works beside it, and the two never meet: neither a packet for
	// one nor one for everybody gets across.
	client("").reaches(t, "192.0.2.1")
	if said, met := laptop.try("ping", "-c", "2", "-W", "1", "192.0.2.200"); met {
		t.Errorf("the client reached a real computer on the wire:\n%s", said)
	}
	if said, met := client("").try("ping", "-I", station, "-c", "2", "-W", "1", address); met {
		t.Errorf("a real computer on the wire reached the client:\n%s", said)
	}
	_, _ = laptop.try("ping", "-b", "-c", "2", "-W", "1", "192.0.2.255")
	_, _ = client("").try("ping", "-I", station, "-b", "-c", "2", "-W", "1", "192.0.2.255")
	time.Sleep(time.Second)
	if got := onWire.heard(t); got != "" {
		t.Errorf("the client's frames are on the wire:\n%s", got)
	}
	if got := onLaptop.heard(t); got != "" {
		t.Errorf("frames from the wire are on the air:\n%s", got)
	}

	hostHearsNothing(t, d, laptop, onAir[radios[0].bssid], radios[0].bssid)
	hostShutOut(t, onAir[radios[0].bssid])

	// It walks to the next access point. Its address stays, and the first
	// packets get through without asking for one.
	supplicant.ask(t, "roam", radios[1].bssid)
	supplicant.joined(t, radios[1].bssid)
	laptop.reaches(t, "192.0.2.1")
	if again := laptop.lease(t, scannerRadio); again != address {
		t.Errorf("after the move the client has %s, before it had %s", again, address)
	}

	// Its new access point is pulled out. The session says so, forgets the
	// client, and everything else goes on.
	root(t, "iw", "dev", onAir[radios[1].bssid], "del")
	eventually(t, "the status to name the lost access point", func() (string, bool) {
		status := d.status(t)
		return status, strings.Contains(status, "ap-1") && strings.Contains(status, "off the air")
	})
	client("").reaches(t, "192.0.2.1")
	supplicant.joined(t, radios[0].bssid)
	laptop.reaches(t, "192.0.2.1")
	hostShutOut(t, onAir[radios[0].bssid])

	d.stop(t)
	sameHost(t, before)
}

// isolated reads the kernel's own word on it. No packet can show it here: the
// host's silence would swallow what the kernel passed on.
func isolated(t *testing.T, accessPoint string) {
	t.Helper()
	const dontBridge = 1 << 3 // IEEE80211_SDATA_DONT_BRIDGE_PACKETS
	phy := strings.TrimSpace(root(t, "cat", "/sys/class/net/"+accessPoint+"/phy80211/name"))
	text := strings.TrimSpace(root(t, "cat", "/sys/kernel/debug/ieee80211/"+phy+"/netdev:"+accessPoint+"/flags"))
	flags, err := strconv.ParseUint(text, 0, 32)
	if err != nil {
		t.Fatal(err)
	}
	if flags&dontBridge == 0 {
		t.Errorf("%s passes packets from one client to another: flags %s", accessPoint, text)
	}
}

// hostHearsNothing sends packets to a program of the host, at an address the
// host really has, through the access point. Without the filter they arrive,
// which shows that it is the filter that stops them. The kernel's check of
// where a sender belongs is off meanwhile, as on hosts that do not use it: it
// would stop them as well. The daemon stands still while the filter is away, or
// it would take the access point off the air.
func hostHearsNothing(t *testing.T, d *radioDaemon, laptop client, accessPoint, bssid string) {
	t.Helper()
	listener, err := net.ListenPacket("udp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	_, port, err := net.SplitHostPort(listener.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"all", accessPoint} {
		setting := "net.ipv4.conf." + scope + ".rp_filter"
		was := strings.TrimSpace(root(t, "sysctl", "-n", setting))
		root(t, "sysctl", "-q", setting+"=0")
		defer root(t, "sysctl", "-q", setting+"="+was)
	}
	arrives := func() bool {
		laptop.run(t, "ip", "neighbor", "replace", "192.0.2.200", "lladdr", bssid, "dev", scannerRadio)
		for range 5 {
			laptop.run(t, "bash", "-c", "echo hello >/dev/udp/192.0.2.200/"+port)
		}
		if err = listener.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
			t.Fatal(err)
		}
		_, _, readErr := listener.ReadFrom(make([]byte, 64))
		return readErr == nil
	}
	if arrives() {
		t.Error("a client reached a program of the host")
	}
	filter := []string{"dev", accessPoint, "ingress"}
	root(t, "pkill", "-STOP", "-f", "^"+d.niac+" daemon")
	defer root(t, "pkill", "-CONT", "-f", "^"+d.niac+" daemon")
	root(t, append([]string{"tc", "filter", "del"}, filter...)...)
	if !arrives() {
		t.Error("without the filter nothing arrives either, so this proves nothing")
	}
	root(t, append(append([]string{"tc", "filter", "add"}, filter...), "matchall", "action", "drop")...)
	laptop.run(t, "ip", "neighbor", "del", "192.0.2.200", "dev", scannerRadio)
}

// TestVirtualRadio_OpenToTheHostIsTakenOff removes one after the other what
// keeps the host and the clients apart. Each time that access point is gone,
// the status says why, and everything else goes on.
func TestVirtualRadio_OpenToTheHostIsTakenOff(t *testing.T) {
	useOnce(t)
	wire := managementWire(t)
	radios := threeRadios()[:2]
	d := newRadioDaemonOn(t, wire, radios)
	d.author(t, radios)
	before := hostRadios(t)
	if out, ok := d.start(radios); !ok {
		t.Fatalf("start refused:\n%s", out)
	}
	onAir := accessPoints(t)
	for index, step := range []struct{ kind, reason string }{
		{"filter", "the filter that drops what clients send to the host"},
		{"qdisc", "the queue that discards what the host sends"},
	} {
		accessPoint := onAir[radios[index].bssid]
		place := map[string]string{"filter": "ingress", "qdisc": "root"}[step.kind]
		root(t, "tc", step.kind, "del", "dev", accessPoint, place)
		removed := time.Now()
		eventually(t, accessPoint+" to go", func() (string, bool) {
			out, err := exec.Command("ip", "link", "show", accessPoint).CombinedOutput()
			return string(out), err != nil
		})
		t.Logf("without the %s it took %v", step.kind, time.Since(removed))
		eventually(t, "the reason in the status", func() (string, bool) {
			status := d.status(t)
			return status, strings.Contains(status, fmt.Sprintf("ap-%d", index)) &&
				strings.Contains(status, step.reason)
		})
		client("").reaches(t, "192.0.2.1")
		if index == 0 {
			hostShutOut(t, onAir[radios[1].bssid])
		}
	}
	d.stop(t)
	sameHost(t, before)
}

// TestNetworkdRadio has systemd-networkd manage everything it sees, as a
// computer without a desktop may.
func TestNetworkdRadio(t *testing.T) {
	useOnce(t)
	const everything, rule = "/etc/systemd/network/50-everything.network", "/usr/lib/systemd/network/05-niac.network"
	home := t.TempDir()
	settings := filepath.Join(home, "everything")
	if err := os.WriteFile(settings, []byte("[Match]\nName=niac*\n\n[Network]\nDHCP=yes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root(t, "install", "-D", "-m", "0644", settings, everything)
	root(t, "systemctl", "start", "systemd-networkd")
	t.Cleanup(func() {
		root(t, "rm", "-f", everything, rule)
		root(t, "networkctl", "reload")
	})
	radios := threeRadios()[:1]
	onAir := func(t *testing.T) string {
		root(t, "networkctl", "reload")
		d := newRadioDaemon(t, radios)
		if out, ok := d.start(radios); !ok {
			t.Fatalf("start refused:\n%s", out)
		}
		t.Cleanup(func() { d.stop(t) })
		time.Sleep(5 * time.Second)
		return accessPoints(t)[radios[0].bssid]
	}

	t.Run("without the package's file it takes the access point", func(t *testing.T) {
		accessPoint := onAir(t)
		status, _ := client("").try("networkctl", "status", "--no-pager", accessPoint)
		t.Logf("%s\n%s", status, root(t, "tc", "qdisc", "show", "dev", accessPoint))
		if !strings.Contains(status, everything) {
			t.Errorf("networkd left it alone by itself, so the next step proves nothing:\n%s", status)
		}
	})
	t.Run("the package's file prevents it", func(t *testing.T) {
		root(t, "install", "-D", "-m", "0644", "../../deploy/networkd/05-niac.network", rule)
		accessPoint := onAir(t)
		status := root(t, "networkctl", "status", "--no-pager", accessPoint)
		if !strings.Contains(status, "unmanaged") {
			t.Errorf("networkd manages %s:\n%s", accessPoint, status)
		}
		hostShutOut(t, accessPoint)
	})
}
