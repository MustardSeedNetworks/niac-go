//go:build realdaemon && linux

package integration

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

// The trial of W2: a real wpa_supplicant joins with a passphrase, and one with
// another passphrase does not.
func TestWPATrial(t *testing.T) {
	useOnce(t)
	wire := managementWire(t)
	radios := threeRadios()[:1]
	const words, other = "made-up words", "wrong words"
	t.Setenv("NIAC_TRIAL_PASSPHRASE", words)
	d := newRadioDaemonOn(t, wire, radios)
	d.author(t, radios)
	laptop := newClient(t, "laptop", scannerRadio)
	root(t, "ip", "link", "set", "hwsim0", "up")
	bssid := radios[0].bssid
	eapol := overhear(t, "-i", "hwsim0", "-vv", "-X", "ether proto 0x888e")
	data := " and type data subtype data and (wlan addr1 " + bssid + " or wlan addr2 " + bssid + ")"
	protected := overhear(t, "-i", "hwsim0", "wlan[1] & 0x40 != 0"+data)
	broadcast := overhear(t, "-i", "hwsim0", "wlan[1] & 0x40 != 0 and wlan addr1 ff:ff:ff:ff:ff:ff"+data)
	open := overhear(t, "-i", "hwsim0", "-e", "wlan[1] & 0x40 = 0"+data)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("handshake on the air:\n%s", eapol.heard(t))
			out, _ := exec.Command("sudo", "dmesg").CombinedOutput()
			t.Logf("kernel:\n%s", out[max(0, len(out)-3000):])
		}
	})
	out, ok := d.start(radios)
	if !ok {
		t.Fatalf("start refused:\n%s", out)
	}
	t.Logf("the scan:\n%s", laptop.run(t, "iw", "dev", scannerRadio, "scan", "freq", "2412"))

	t.Run("the right passphrase", func(t *testing.T) {
		s := startSupplicantWith(t, laptop, scannerRadio, "ward", `key_mgmt=WPA-PSK
	psk="`+words+`"`)
		s.joined(t, bssid)
		status := s.ask(t, "status")
		t.Logf("status:\n%s", status)
		if !strings.Contains(status, "key_mgmt=WPA2-PSK") || !strings.Contains(status, "pairwise_cipher=CCMP") {
			t.Error("the client is not on WPA2 with CCMP")
		}
		address := laptop.lease(t, scannerRadio)
		laptop.reaches(t, "192.0.2.1")
		laptop.reaches(t, "198.51.100.10")
		time.Sleep(time.Second)
		if protected.heard(t) == "" {
			t.Error("nothing on the air was encrypted")
		}
		for line := range strings.Lines(open.heard(t)) {
			if !strings.Contains(line, "EAPOL") {
				t.Errorf("sent without encryption: %s", line)
			}
		}
		t.Logf("address %s; encrypted to everybody:\n%s", address, broadcast.heard(t))
	})

	t.Run("a wrong passphrase", func(t *testing.T) {
		s := startSupplicantWith(t, laptop, scannerRadio, "ward", `key_mgmt=WPA-PSK
	psk="`+other+`"`)
		eventually(t, "the refusal", func() (string, bool) {
			log := root(t, "cat", s.log)
			return log, strings.Contains(log, "WRONG_KEY") || strings.Contains(log, "pre-shared key may be incorrect")
		})
		if log := root(t, "cat", s.log); strings.Contains(log, "CTRL-EVENT-CONNECTED") {
			t.Errorf("it joined:\n%s", log)
		}
		if said, met := laptop.try("ping", "-c", "2", "-W", "1", "192.0.2.1"); met {
			t.Errorf("it reached the simulation:\n%s", said)
		}
		t.Logf("client log:\n%s", root(t, "cat", s.log))
	})
	d.stop(t)
}
