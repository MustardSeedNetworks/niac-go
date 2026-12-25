//go:build realdaemon && linux

package integration

import (
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/hostradio"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/dot11"
	"github.com/MustardSeedNetworks/niac-go/internal/signon"
)

type noLedger struct{}

func (noLedger) Lowered(hostradio.Link) error { return nil }
func (noLedger) Raised(hostradio.Link) error  { return nil }

type noModel struct{}

func (noModel) RadioOnAir(string, string, func([]byte) error) {}
func (noModel) RadioOffAir(string, string)                    {}
func (noModel) ReceiveOnAir(string, string, []byte)           {}

func (noModel) StationJoined(string, devicestate.Station) error         { return nil }
func (noModel) StationLeft(string, string, devicestate.EventKind) error { return nil }

// TestSleepingClientAnswers is what removing silent clients rests on: the
// kernel counts a client's answer to the question as heard, and hears nothing
// from one out of range. It drives the radio directly, because a daemon asks
// after five minutes only, and so it runs as root.
func TestSleepingClientAnswers(t *testing.T) {
	if os.Getuid() != 0 {
		t.Fatal("run it as root: go test -exec sudo")
	}
	useOnce(t)
	bssid := net.HardwareAddr{0x00, 0x0c, 0xce, 0x88, 0x23, 0xc1}
	beacon := dot11.Beacon{SSID: "ward-0", BSSID: bssid, Band: dot11.Band24GHz, Channel: 1}
	head, tail, err := beacon.Frame()
	if err != nil {
		t.Fatal(err)
	}
	radio, err := hostradio.Start(t.Context(), hostradio.AccessPoint{
		Host: "wlan0", SSID: beacon.SSID, BSSID: bssid, FrequencyMHz: 2412, TxPowerDBM: 17,
		BeaconHead: head, BeaconTail: tail, BeaconInterval: dot11.BeaconInterval,
	}, noLedger{})
	if err != nil {
		t.Fatal(err)
	}
	desk := signon.Open(noModel{}, nil, []signon.Post{{
		Device: "ap-0", Interface: "Dot11Radio0", Beacon: beacon, Radio: radio,
	}})
	defer func() {
		desk.Close()
		if closeErr := radio.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		desk.Wait()
	}()

	startSupplicant(t, beacon.SSID).joined(t, bssid.String())
	address := strings.TrimSpace(root(t, "cat", "/sys/class/net/"+scannerRadio+"/address"))
	client, err := net.ParseMAC(address)
	if err != nil {
		t.Fatal(err)
	}
	silence := func() time.Duration {
		silent, silentErr := radio.Silent()
		since, listed := silent[address]
		if silentErr != nil || !listed {
			t.Fatalf("silent = %v, %v, want %s in it", silent, silentErr, address)
		}
		return since
	}
	const quiet = 3 * time.Second
	askWhenQuiet := func() time.Duration {
		eventually(t, "the client to be quiet", func() (string, bool) {
			since := silence()
			return since.String(), since > quiet
		})
		if err = radio.Ask(client); err != nil {
			t.Fatal(err)
		}
		time.Sleep(500 * time.Millisecond)
		return silence()
	}
	if since := askWhenQuiet(); since > time.Second {
		t.Errorf("an idle client that was asked counts as silent for %s", since)
	}

	// Radios in different groups do not hear each other.
	phy := strings.TrimSpace(root(t, "cat", "/sys/class/net/"+scannerRadio+"/phy80211/name"))
	group := "/sys/kernel/debug/ieee80211/" + phy + "/hwsim/group"
	inGroup := func(number string) {
		if writeErr := os.WriteFile(group, []byte(number), 0); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	inGroup("2")
	defer inGroup("1")
	if since := askWhenQuiet(); since < quiet {
		t.Errorf("a client out of range counts as heard %s ago", since)
	}
}
