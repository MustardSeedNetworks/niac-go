//go:build realdaemon && linux

package integration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The suite needs five virtual radios (modprobe mac80211_hwsim radios=5),
// wlan0 to wlan4, and sudo for iw and ip. wlan4 is the client that scans.
// What it asserts is read with iw and ip, never through NIAC.

const scannerRadio = "wlan4"

type airRadio struct {
	host, bssid, band string
	channel, mhz      int
}

func threeRadios() []airRadio {
	return []airRadio{
		{"wlan0", "00:0c:ce:88:23:c1", "2.4GHz", 1, 2412},
		{"wlan1", "00:0c:ce:88:23:c2", "2.4GHz", 6, 2437},
		{"wlan2", "00:0c:ce:88:23:c3", "2.4GHz", 11, 2462},
	}
}

// radioDaemon is one private NIAC installation with a scenario called air.
type radioDaemon struct {
	niac, home, certs string
	wire              string // the interface the scenario runs on
	attachment        string // for a scenario that names one
	env, connect      []string
	crash             func()
}

func newRadioDaemon(t *testing.T, radios []airRadio) *radioDaemon {
	t.Helper()
	return newRadioDaemonOn(t, "lo", radios)
}

func newRadioDaemonOn(t *testing.T, wire string, radios []airRadio) *radioDaemon {
	t.Helper()
	home := t.TempDir()
	d := &radioDaemon{
		niac: niacBinary(t), home: home, env: privateEnv(home), certs: filepath.Join(home, "certs"), wire: wire,
	}
	var scenario strings.Builder
	scenario.WriteString("devices:\n")
	for index, radio := range radios {
		fmt.Fprintf(&scenario, `  - name: ap-%d
    type: ap
    mac: "02:00:00:00:01:%02x"
    ips: ["192.0.2.%d"]
    snmp_agent:
      community: public
    interfaces:
      - name: Dot11Radio0
        type: ieee80211
    wifi:
      radios:
        - interface: Dot11Radio0
          ssid: ward-%d
          bssid: "%s"
          band: %s
          channel: %d
          tx_power_dbm: 17
`, index, index+1, index+10, index, radio.bssid, radio.band, radio.channel)
	}
	networks := filepath.Join(home, "library", "networks")
	if err := os.MkdirAll(networks, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(networks, "air.yaml"), []byte(scenario.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	runNiac(t, d.niac, d.env, "setup", "--generate-password", "--updates", "off")
	d.launch(t)
	return d
}

func (d *radioDaemon) launch(t *testing.T) {
	t.Helper()
	api, crash := launchRealDaemon(t, d.niac, d.env, d.certs, d.wire, "wlan0", "wlan1", "wlan2", "wlan3")
	d.crash = crash
	d.connect = []string{"--api", api, "--cacert", filepath.Join(d.certs, "server.crt")}
}

// start returns what the command said and whether the scenario started.
func (d *radioDaemon) start(radios []airRadio) (string, bool) {
	args := []string{"simulation", "start", "-i", d.wire, "--config", "air.yaml", "--session", "air"}
	if d.attachment != "" {
		args = append(args, "--attachment", d.attachment)
	}
	for index, radio := range radios {
		args = append(args, "--radio", fmt.Sprintf("ap-%d/Dot11Radio0=%s", index, radio.host))
	}
	command := exec.Command(d.niac, append(args, d.connect...)...)
	command.Env = d.env
	out, err := command.CombinedOutput()
	return string(out), err == nil
}

// resume launches the daemon again and waits until it runs the scenario the
// crash interrupted.
func (d *radioDaemon) resume(t *testing.T) {
	t.Helper()
	d.launch(t)
	var said []byte
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		status := exec.Command(d.niac, append([]string{"status"}, d.connect...)...)
		status.Env = d.env
		var err error
		if said, err = status.CombinedOutput(); err == nil {
			return // status fails while no scenario runs
		}
	}
	t.Fatalf("the interrupted scenario did not come back:\n%s", said)
}

func (d *radioDaemon) stop(t *testing.T) {
	t.Helper()
	runNiac(t, d.niac, d.env, append([]string{"simulation", "stop", "air"}, d.connect...)...)
}

func root(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("sudo", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// hostRadios is everything the host says about its own Wi-Fi: every
// interface with its address, mode, channel, power and link flags.
func hostRadios(t *testing.T) string {
	t.Helper()
	carrier := regexp.MustCompile(`,?(NO-CARRIER|LOWER_UP)|qdisc \w+|state \w+|mode \w+`)
	state := root(t, "iw", "dev")
	for _, host := range []string{"wlan0", "wlan1", "wlan2", "wlan3"} {
		state += carrier.ReplaceAllString(root(t, "ip", "link", "show", host), "")
	}
	return state
}

// heard scans until every radio is heard as authored, or time runs out. It
// flushes first, so what an earlier start sent cannot count.
func heard(t *testing.T, radios []airRadio) {
	t.Helper()
	root(t, "ip", "link", "set", scannerRadio, "up")
	args := []string{"iw", "dev", scannerRadio, "scan", "freq"}
	for _, radio := range radios {
		args = append(args, strconv.Itoa(radio.mhz))
	}
	args = append(args, "flush")
	var scan string
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(time.Second) {
		out, err := exec.Command("sudo", args...).CombinedOutput()
		if scan = string(out); err != nil {
			continue
		}
		missing := false
		for index, radio := range radios {
			entry := regexp.MustCompile(fmt.Sprintf(
				`(?s)BSS %s\(on %s\).*?freq: %d.*?SSID: ward-%d\n`, radio.bssid, scannerRadio, radio.mhz, index))
			missing = missing || !entry.MatchString(scan)
		}
		if !missing {
			return
		}
	}
	t.Fatalf("not every access point was heard:\n%s", scan)
}

// useOnce brings every radio up and down. The kernel reports 0 dBm for a radio
// that was never up since it appeared, and takes over what a new country allows
// only at the next use, whoever that is, so the comparison starts after it.
func useOnce(t *testing.T) {
	t.Helper()
	for _, radio := range []string{"wlan0", "wlan1", "wlan2", "wlan3", scannerRadio} {
		root(t, "ip", "link", "set", radio, "up")
		root(t, "ip", "link", "set", radio, "down")
	}
}

// mixedHost leaves the radios in the states a host can have them in: one up,
// one down, one set to monitor, and one on which nothing was changed.
func mixedHost(t *testing.T) {
	t.Helper()
	useOnce(t)
	root(t, "ip", "link", "set", "wlan0", "up")
	root(t, "iw", "dev", "wlan2", "set", "type", "monitor")
	t.Cleanup(func() { root(t, "iw", "dev", "wlan2", "set", "type", "managed") })
}

func sameHost(t *testing.T, before string) {
	t.Helper()
	if after := hostRadios(t); after != before {
		t.Errorf("the host's radios changed.\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestVirtualRadio_ScannedAndGivenBackAfterAStop(t *testing.T) {
	mixedHost(t)
	radios := threeRadios()
	d := newRadioDaemon(t, radios)
	before := hostRadios(t)
	if out, ok := d.start(radios); !ok {
		t.Fatalf("start refused:\n%s", out)
	}
	heard(t, radios)
	if during := hostRadios(t); during == before {
		t.Fatal("the comparison cannot tell a radio in use from a free one")
	}
	d.stop(t)
	sameHost(t, before)
}

func TestVirtualRadio_GivenBackAfterAFailedStart(t *testing.T) {
	mixedHost(t)
	radios := threeRadios()
	// Channel 14 is for Japan only, so the last radio is refused after the
	// first two are on air.
	radios[2].channel, radios[2].mhz = 14, 2484
	d := newRadioDaemon(t, radios)
	before := hostRadios(t)
	out, ok := d.start(radios)
	if ok || !strings.Contains(out, "may not send on the authored channel") {
		t.Fatalf("start should be refused for the channel:\n%s", out)
	}
	sameHost(t, before)
}

func TestVirtualRadio_GivenBackAfterACrash(t *testing.T) {
	mixedHost(t)
	radios := threeRadios()
	d := newRadioDaemon(t, radios)
	before := hostRadios(t)
	if out, ok := d.start(radios); !ok {
		t.Fatalf("start refused:\n%s", out)
	}
	heard(t, radios)
	d.crash()
	for deadline := time.Now().Add(5 * time.Second); strings.Contains(root(t, "iw", "dev"), "niac"); {
		if time.Now().After(deadline) {
			t.Fatal("the access points outlived the daemon")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if hostRadios(t) == before {
		t.Fatal("nothing is left for the next start to undo, so this proves nothing")
	}
	// The scenario comes back with the daemon, on the same radios.
	d.resume(t)
	heard(t, radios)
	d.stop(t)
	sameHost(t, before)
}

func TestVirtualRadio_InUseIsLeftAlone(t *testing.T) {
	useOnce(t)
	root(t, "ip", "link", "set", "wlan0", "up")
	root(t, "ip", "address", "add", "192.0.2.200/32", "dev", "wlan0")
	t.Cleanup(func() { root(t, "ip", "address", "del", "192.0.2.200/32", "dev", "wlan0") })
	radios := threeRadios()[:1]
	d := newRadioDaemon(t, radios)
	before := hostRadios(t)
	out, ok := d.start(radios)
	if ok || !strings.Contains(out, "192.0.2.200") {
		t.Fatalf("start should be refused and name the address:\n%s", out)
	}
	sameHost(t, before)
}

// The host's country decides where a radio may send, and NIAC never sets it:
// here the test does, as the operator would.
func TestVirtualRadio_CountryDecidesTheBand(t *testing.T) {
	t.Cleanup(func() { setCountry(t, "00") })
	for _, test := range []struct {
		country string
		radio   airRadio
		onAir   bool
	}{
		{"00", airRadio{"wlan3", "00:0c:ce:88:23:d1", "5GHz", 36, 5180}, false},
		{"00", airRadio{"wlan3", "00:0c:ce:88:23:d2", "5GHz", 149, 5745}, false},
		{"US", airRadio{"wlan3", "00:0c:ce:88:23:d4", "5GHz", 36, 5180}, true},
		{"US", airRadio{"wlan3", "00:0c:ce:88:23:d5", "5GHz", 149, 5745}, true},
		{"US", airRadio{"wlan3", "00:0c:ce:88:23:d6", "6GHz", 37, 6135}, false},
		{"DE", airRadio{"wlan3", "00:0c:ce:88:23:d7", "6GHz", 37, 6135}, true},
		{"DE", airRadio{"wlan3", "00:0c:ce:88:23:d8", "6GHz", 1, 5955}, true},
	} {
		radio := test.radio
		t.Run(fmt.Sprintf("%s %s channel %d", test.country, radio.band, radio.channel), func(t *testing.T) {
			setCountry(t, test.country)
			useOnce(t)
			radios := []airRadio{radio}
			d := newRadioDaemon(t, radios)
			before := hostRadios(t)
			out, ok := d.start(radios)
			if ok != test.onAir {
				t.Errorf("started %v, want %v:\n%s\n%s", ok, test.onAir, out, root(t, "iw", "reg", "get"))
			}
			if ok {
				heard(t, radios)
				d.stop(t)
			}
			sameHost(t, before)
			if !strings.Contains(root(t, "iw", "reg", "get"), "country "+test.country+":") {
				t.Error("the host's country changed")
			}
		})
	}
}

func setCountry(t *testing.T, country string) {
	t.Helper()
	root(t, "iw", "reg", "set", country)
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if strings.Contains(root(t, "iw", "reg", "get"), "country "+country+":") {
			return
		}
	}
	t.Fatalf("the host did not take country %s:\n%s", country, root(t, "iw", "reg", "get"))
}

func TestVirtualRadio_SwitchedOffIsRefusedByName(t *testing.T) {
	useOnce(t)
	root(t, "rfkill", "block", "wifi")
	t.Cleanup(func() { root(t, "rfkill", "unblock", "wifi") })
	radios := threeRadios()[:1]
	d := newRadioDaemon(t, radios)
	before := hostRadios(t)
	if out, ok := d.start(radios); ok || !strings.Contains(out, "is switched off") {
		t.Errorf("start should name the switch:\n%s", out)
	}
	sameHost(t, before)
}

// NetworkManager runs on most desktops and manages every Wi-Fi interface it
// sees. Here it manages all but the scanner, as it would on such a host.
func TestNetworkManagerRadio(t *testing.T) {
	root(t, "nmcli", "device", "set", scannerRadio, "managed", "no")
	radios := threeRadios()

	t.Run("a takeover is refused by name", func(t *testing.T) {
		before := managedHost(t)
		d := newRadioDaemon(t, radios)
		if out, ok := d.start(radios); ok || !strings.Contains(out, "90-niac.conf") {
			t.Errorf("start should name the file that prevents it:\n%s", out)
		}
		sameManagedHost(t, before)
	})

	t.Run("the package's file prevents it", func(t *testing.T) {
		root(t, "install", "-D", "-m", "0644", "../../deploy/networkmanager/90-niac.conf",
			"/usr/lib/NetworkManager/conf.d/90-niac.conf")
		root(t, "systemctl", "reload", "NetworkManager")
		before := managedHost(t)
		d := newRadioDaemon(t, radios)
		if out, ok := d.start(radios); !ok {
			t.Fatalf("start refused:\n%s", out)
		}
		// Longer than NetworkManager's first scans take to come round.
		time.Sleep(15 * time.Second)
		heard(t, radios)
		d.stop(t)
		sameManagedHost(t, before)

		if out, ok := d.start(radios); !ok {
			t.Fatalf("second start refused:\n%s", out)
		}
		d.crash()
		d.resume(t)
		heard(t, radios)
		d.stop(t)
		sameManagedHost(t, before)
	})
}

// managedHost is what NetworkManager and the kernel say about the adapters it
// manages. Channel and power are left out: its own scans move them.
func managedHost(t *testing.T) string {
	t.Helper()
	var state strings.Builder
	for _, host := range []string{"wlan0", "wlan1", "wlan2", "wlan3"} {
		state.WriteString(root(t, "nmcli", "-g", "GENERAL.DEVICE,GENERAL.STATE", "device", "show", host))
		state.WriteString(root(t, "ip", "-br", "link", "show", host))
		for line := range strings.Lines(root(t, "iw", "dev", host, "info")) {
			if strings.Contains(line, "type ") || strings.Contains(line, "addr ") {
				state.WriteString(line)
			}
		}
	}
	return state.String()
}

// sameManagedHost gives NetworkManager a moment to notice what was given back.
func sameManagedHost(t *testing.T, before string) {
	t.Helper()
	after := managedHost(t)
	for deadline := time.Now().Add(10 * time.Second); after != before && time.Now().Before(deadline); {
		time.Sleep(500 * time.Millisecond)
		after = managedHost(t)
	}
	if after != before {
		t.Errorf("the host's radios changed.\nbefore:\n%s\nafter:\n%s", before, after)
	}
}
