//go:build realdaemon && linux

package integration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
	env, connect      []string
	crash             func()
}

func newRadioDaemon(t *testing.T, radios []airRadio) *radioDaemon {
	t.Helper()
	home := t.TempDir()
	d := &radioDaemon{
		niac: niacBinary(t), home: home, env: privateEnv(home), certs: filepath.Join(home, "certs"),
	}
	var scenario strings.Builder
	scenario.WriteString("devices:\n")
	for index, radio := range radios {
		fmt.Fprintf(&scenario, `  - name: ap-%d
    type: ap
    mac: "02:00:00:00:01:%02x"
    ips: ["192.0.2.%d"]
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
	api, crash := launchRealDaemon(t, d.niac, d.env, d.certs, "lo", "wlan0", "wlan1", "wlan2", "wlan3")
	d.crash = crash
	d.connect = []string{"--api", api, "--cacert", filepath.Join(d.certs, "server.crt")}
}

// start returns what the command said and whether the scenario started.
func (d *radioDaemon) start(radios []airRadio) (string, bool) {
	args := []string{"simulation", "start", "-i", "lo", "--config", "air.yaml", "--session", "air"}
	for index, radio := range radios {
		args = append(args, "--radio", fmt.Sprintf("ap-%d/Dot11Radio0=%s", index, radio.host))
	}
	command := exec.Command(d.niac, append(args, d.connect...)...)
	command.Env = d.env
	out, err := command.CombinedOutput()
	return string(out), err == nil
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

// heard scans until every radio is heard as authored, or time runs out.
func heard(t *testing.T, radios []airRadio) {
	t.Helper()
	root(t, "ip", "link", "set", scannerRadio, "up")
	var scan string
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(time.Second) {
		out, err := exec.Command("sudo", "iw", "dev", scannerRadio, "scan").CombinedOutput()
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

// mixedHost leaves the radios in the states a host can have them in: one up,
// one down, one set to monitor, and one on which nothing was changed.
func mixedHost(t *testing.T) {
	t.Helper()
	root(t, "ip", "link", "set", "wlan0", "up")
	root(t, "ip", "link", "set", "wlan1", "down")
	root(t, "ip", "link", "set", "wlan2", "down")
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
	d.launch(t)
	heard(t, radios)
	d.stop(t)
	sameHost(t, before)
}

func TestVirtualRadio_InUseIsLeftAlone(t *testing.T) {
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

// What a host allows without a country set, which NIAC never sets itself.
func TestVirtualRadio_BandsWithoutACountry(t *testing.T) {
	t.Log(root(t, "iw", "reg", "get"))
	for _, radio := range []airRadio{
		{"wlan3", "00:0c:ce:88:23:d1", "5GHz", 36, 5180},
		{"wlan3", "00:0c:ce:88:23:d2", "5GHz", 100, 5500},
		{"wlan3", "00:0c:ce:88:23:d3", "5GHz", 149, 5745},
		{"wlan3", "00:0c:ce:88:23:d4", "6GHz", 5, 5975},
	} {
		t.Run(fmt.Sprintf("%s channel %d", radio.band, radio.channel), func(t *testing.T) {
			radios := []airRadio{radio}
			d := newRadioDaemon(t, radios)
			before := hostRadios(t)
			out, ok := d.start(radios)
			t.Logf("started %v: %s", ok, out)
			if ok {
				heard(t, radios)
				d.stop(t)
			}
			sameHost(t, before)
		})
	}
}
