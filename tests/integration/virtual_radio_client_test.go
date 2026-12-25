//go:build realdaemon && linux

package integration

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// supplicant is wpa_supplicant on the scanner's radio: a client that shares no
// code with NIAC.
type supplicant struct {
	control, log string
}

func startSupplicant(t *testing.T, ssid string) *supplicant {
	t.Helper()
	home := t.TempDir()
	s := &supplicant{control: filepath.Join(home, "control"), log: filepath.Join(home, "log")}
	network := fmt.Sprintf(`ctrl_interface=%s
p2p_disabled=1
network={
	ssid="%s"
	key_mgmt=NONE
	scan_ssid=1
}
`, s.control, ssid)
	settings := filepath.Join(home, "settings")
	if err := os.WriteFile(settings, []byte(network), 0o600); err != nil {
		t.Fatal(err)
	}
	pid := filepath.Join(home, "pid")
	root(t, "wpa_supplicant", "-B", "-D", "nl80211", "-i", scannerRadio, "-c", settings, "-P", pid, "-f", s.log)
	t.Cleanup(func() {
		root(t, "wpa_cli", "-p", s.control, "-i", scannerRadio, "terminate")
		eventually(t, "wpa_supplicant to end", func() (string, bool) {
			out, err := exec.Command("sudo", "test", "-e", pid).CombinedOutput()
			return string(out), err != nil
		})
		if t.Failed() {
			t.Logf("client log:\n%s", root(t, "cat", s.log))
		}
		root(t, "rm", "-rf", s.control, s.log)
	})
	return s
}

func (s *supplicant) ask(t *testing.T, command string) string {
	t.Helper()
	return root(t, "wpa_cli", "-p", s.control, "-i", scannerRadio, command)
}

func (s *supplicant) joined(t *testing.T, bssid string) {
	t.Helper()
	eventually(t, "the client to join "+bssid, func() (string, bool) {
		status := s.ask(t, "status")
		return status, strings.Contains(status, "wpa_state=COMPLETED") && strings.Contains(status, "bssid="+bssid)
	})
}

func eventually(t *testing.T, what string, check func() (string, bool)) {
	t.Helper()
	var last string
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		var done bool
		if last, done = check(); done {
			return
		}
	}
	t.Fatalf("waited in vain for %s:\n%s", what, last)
}

// overheard is a running tcpdump, one line per packet.
type overheard struct{ packets string }

func overhear(t *testing.T, args ...string) overheard {
	t.Helper()
	home := t.TempDir()
	o := overheard{packets: filepath.Join(home, "packets")}
	packets, err := os.Create(o.packets)
	if err != nil {
		t.Fatal(err)
	}
	said, err := os.Create(filepath.Join(home, "said"))
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("sudo", append([]string{"tcpdump", "-n", "-l", "--immediate-mode"}, args...)...)
	command.Stdout, command.Stderr = packets, said
	if err = command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// sudo does not pass on a signal that comes from its own group.
		_ = exec.Command("sudo", "pkill", "-x", "tcpdump").Run()
		_ = command.Wait()
		_ = errors.Join(packets.Close(), said.Close())
	})
	eventually(t, "tcpdump to listen", func() (string, bool) {
		text, readErr := os.ReadFile(said.Name())
		return string(text), readErr == nil && strings.Contains(string(text), "listening on")
	})
	return o
}

func (o overheard) heard(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile(o.packets)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// managementWire is a cable between the simulation and a management station on
// this host, which has an address there.
func managementWire(t *testing.T) string {
	t.Helper()
	const simulated, station = "niacsim0", "niacnms0"
	root(t, "ip", "link", "add", simulated, "type", "veth", "peer", "name", station)
	t.Cleanup(func() { root(t, "ip", "link", "del", simulated) })
	// The checksums a virtual cable leaves out would be wrong on the wire.
	root(t, "ethtool", "-K", station, "tx", "off")
	root(t, "ip", "address", "add", "192.0.2.200/24", "dev", station)
	root(t, "ip", "link", "set", simulated, "up")
	root(t, "ip", "link", "set", station, "up")
	return simulated
}

// clientsOverSNMP walks the access point's client table, as an NMS does.
func clientsOverSNMP(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("snmpwalk", "-v2c", "-c", "public", "-On", "-t", "2", "-r", "3", "192.0.2.10",
		"1.3.6.1.4.1.9.9.273.1.2.1.1").CombinedOutput()
	if err != nil {
		t.Fatalf("snmpwalk: %v\n%s", err, out)
	}
	return string(out)
}

func TestVirtualRadio_AClientJoinsAndLeaves(t *testing.T) {
	useOnce(t)
	wire := managementWire(t)
	radio := threeRadios()[0]
	d := newRadioDaemonOn(t, wire, []airRadio{radio})
	// hwsim0 hears everything the virtual radios send.
	root(t, "ip", "link", "set", "hwsim0", "up")
	before := hostRadios(t)
	host := overhear(t, "-i", "any", "-Q", "out")
	air := overhear(t, "-i", "hwsim0", "type data and wlan addr2 "+radio.bssid)
	fromClients := overhear(t, "-i", "hwsim0", "type data subtype data and dir tods")
	out, ok := d.start([]airRadio{radio})
	if !ok {
		t.Fatalf("start refused:\n%s", out)
	}
	if !strings.Contains(out, `join the Wi-Fi network \"ward-0\"`) {
		t.Errorf("start does not warn about the open network:\n%s", out)
	}
	added := regexp.MustCompile(`Interface (niac\d+)`).FindStringSubmatch(root(t, "iw", "dev"))
	if added == nil {
		t.Fatalf("no access point:\n%s", root(t, "iw", "dev"))
	}
	stations := func() string { return root(t, "iw", "dev", added[1], "station", "dump") }

	client := startSupplicant(t, "ward-0")
	client.joined(t, radio.bssid)
	if scan := root(t, "iw", "dev", scannerRadio, "scan", "dump"); !strings.Contains(scan, "Probe Response") {
		t.Errorf("the client's search was not answered:\n%s", scan)
	}

	address := strings.TrimSpace(root(t, "cat", "/sys/class/net/"+scannerRadio+"/address"))
	if got := stations(); !strings.Contains(got, "Station "+address) {
		t.Errorf("the kernel does not list %s:\n%s", address, got)
	}
	arcs := make([]string, 0, 6)
	for octet := range strings.SplitSeq(address, ":") {
		var arc int
		if _, err := fmt.Sscanf(octet, "%x", &arc); err != nil {
			t.Fatal(err)
		}
		arcs = append(arcs, fmt.Sprint(arc))
	}
	row := "." + strings.Join(arcs, ".") + " = "
	listedInSNMP := func() (string, bool) {
		table := clientsOverSNMP(t)
		return table, strings.Contains(table, row)
	}
	eventually(t, "the client in SNMP", listedInSNMP)

	// Traffic is held back: the client sends, and the host is given nothing.
	root(t, "ip", "address", "add", "198.51.100.2/24", "dev", scannerRadio)
	t.Cleanup(func() { root(t, "ip", "address", "flush", "dev", scannerRadio) })
	_ = exec.Command("ping", "-c", "3", "-W", "1", "-I", scannerRadio, "198.51.100.1").Run()
	counter := func(name, which string) string {
		return strings.TrimSpace(root(t, "cat", "/sys/class/net/"+name+"/statistics/"+which))
	}
	if sent := counter(scannerRadio, "tx_packets"); sent == "0" {
		t.Error("the client sent nothing, so this proves nothing")
	}
	if got := counter(added[1], "rx_packets"); got != "0" {
		t.Errorf("the host was given %s packets from the air", got)
	}

	// Nor does the host say anything there, whatever its programs do. Here they
	// do what a network manager would: an address, and packets from it. The
	// client's own packets show that the host's would be seen.
	root(t, "ip", "address", "add", "198.51.100.1/24", "dev", added[1])
	root(t, "ip", "address", "add", "fe80::1/64", "dev", added[1], "nodad")
	for _, target := range []string{"198.51.100.255", "ff02::1"} {
		_ = exec.Command("sudo", "ping", "-b", "-c", "2", "-W", "1", "-I", added[1], target).Run()
	}
	if got := root(t, "tc", "-s", "qdisc", "show", "dev", added[1]); strings.Contains(got, "dropped 0,") {
		t.Errorf("the host tried nothing, so this proves nothing:\n%s", got)
	}
	eventually(t, "the client's own packets", func() (string, bool) {
		sent := host.heard(t)
		return sent + fromClients.heard(t), strings.Contains(sent, scannerRadio+" ") && fromClients.heard(t) != ""
	})
	for line := range strings.Lines(host.heard(t)) {
		if strings.Contains(line, added[1]+" ") {
			t.Errorf("the host talks on its access point: %s", line)
		}
	}
	if got := air.heard(t); got != "" {
		t.Errorf("the access point sent data:\n%s", got)
	}

	client.ask(t, "disconnect")
	eventually(t, "the kernel to forget the client", func() (string, bool) {
		listed := stations()
		return listed, !strings.Contains(listed, "Station")
	})
	eventually(t, "SNMP to forget the client", func() (string, bool) {
		table := clientsOverSNMP(t)
		return table, !strings.Contains(table, row)
	})

	// It joins again, across a crash as well, and a stop says goodbye.
	client.ask(t, "reconnect")
	client.joined(t, radio.bssid)
	d.crash()
	d.resume(t)
	eventually(t, "the client in SNMP after the crash", listedInSNMP)
	client.joined(t, radio.bssid)
	d.stop(t)
	eventually(t, "the goodbye", func() (string, bool) {
		log := root(t, "cat", client.log)
		// The client's own goodbye has the same reason and one more word.
		return log, strings.Contains(log, "CTRL-EVENT-DISCONNECTED bssid="+radio.bssid+" reason=3\n")
	})
	sameHost(t, before)
}
