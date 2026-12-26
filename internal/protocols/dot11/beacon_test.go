// SPDX-License-Identifier: BUSL-1.1

package dot11_test

import (
	"encoding/binary"
	"errors"
	"net"
	"strings"
	"testing"

	reader "github.com/MustardSeedNetworks/roots/pkg/dot11"

	"github.com/MustardSeedNetworks/niac-go/internal/protocols/dot11"
)

// headerOctets is an 802.11 management header, and fixedOctets the timestamp,
// interval and capability that open a beacon's body.
const (
	headerOctets = 24
	fixedOctets  = 12
)

// The frame is read back by roots' decoder, which shares no code with the
// builder and is the one Seed and Trellis read real access points with.
func TestBeaconSaysWhatWasAuthored(t *testing.T) {
	bssid := net.HardwareAddr{0x00, 0x0c, 0xce, 0x88, 0x23, 0xc7}
	for name, want := range map[string]struct {
		band    dot11.Band
		channel int
		mhz     uint32
	}{
		"2.4 GHz":         {dot11.Band24GHz, 6, 2437},
		"2.4 GHz Japan":   {dot11.Band24GHz, 14, 2484},
		"5 GHz":           {dot11.Band5GHz, 149, 5745},
		"5 GHz lowest":    {dot11.Band5GHz, 36, 5180},
		"2.4 GHz channel": {dot11.Band24GHz, 1, 2412},
		"6 GHz":           {dot11.Band6GHz, 37, 6135},
		"6 GHz lowest":    {dot11.Band6GHz, 1, 5955},
		"6 GHz highest":   {dot11.Band6GHz, 233, 7115},
	} {
		t.Run(name, func(t *testing.T) {
			head, tail, err := dot11.Beacon{
				SSID: "clinic-corp", BSSID: bssid, Band: want.band, Channel: want.channel,
			}.Frame()
			if err != nil {
				t.Fatal(err)
			}
			mhz, err := dot11.FrequencyMHz(want.band, want.channel)
			if err != nil || mhz != want.mhz {
				t.Fatalf("frequency = %d, %v, want %d", mhz, err, want.mhz)
			}
			checkHeader(t, head, bssid)
			capability := binary.LittleEndian.Uint16(head[headerOctets+10:])
			elements := append(append([]byte{}, head[headerOctets+fixedOctets:]...), tail...)
			bss := reader.ParseBSS(elements, capability, int(mhz))
			checkNetwork(t, bss, want.band, want.channel)
			if _, channel := reader.BandAndChannel(int(mhz)); channel != want.channel {
				t.Errorf("channel read back = %d, want %d", channel, want.channel)
			}
			if capability&0x0010 != 0 {
				t.Error("an open network must not announce encryption")
			}
		})
	}
}

// checkNetwork compares what the elements state with what was authored.
func checkNetwork(t *testing.T, bss reader.BSS, band dot11.Band, channel int) {
	t.Helper()
	if bss.SSID != "clinic-corp" {
		t.Errorf("SSID = %q", bss.SSID)
	}
	if band == dot11.Band6GHz && (bss.Standard != reader.Standard80211ax || bss.Channel != channel) {
		t.Errorf("the beacon states %v on channel %d", bss.Standard, bss.Channel)
	}
	if bss.ChannelWidthMHz != 20 {
		t.Errorf("width = %d MHz", bss.ChannelWidthMHz)
	}
}

// checkHeader reads the frame's type, addresses and beacon interval.
func checkHeader(t *testing.T, head []byte, bssid net.HardwareAddr) {
	t.Helper()
	if got := head[:2]; got[0] != 0x80 || got[1] != 0 {
		t.Errorf("frame control = % x, want a beacon", got)
	}
	for field, at := range map[string]int{"sender": 10, "network": 16} {
		if got := net.HardwareAddr(head[at : at+6]); got.String() != bssid.String() {
			t.Errorf("%s = %s, want %s", field, got, bssid)
		}
	}
	if got := binary.LittleEndian.Uint16(head[headerOctets+8:]); got != dot11.BeaconInterval {
		t.Errorf("interval = %d", got)
	}
}

func TestBeaconRefusesWhatCannotBeSent(t *testing.T) {
	good := dot11.Beacon{
		SSID: "a", BSSID: net.HardwareAddr{2, 0, 0, 0, 0, 1}, Band: dot11.Band24GHz, Channel: 6,
	}
	for name, test := range map[string]struct {
		change func(*dot11.Beacon)
		want   error
	}{
		"no SSID":       {func(b *dot11.Beacon) { b.SSID = "" }, dot11.ErrBeaconInvalid},
		"long SSID":     {func(b *dot11.Beacon) { b.SSID = strings.Repeat("x", 33) }, dot11.ErrBeaconInvalid},
		"short BSSID":   {func(b *dot11.Beacon) { b.BSSID = b.BSSID[:5] }, dot11.ErrBeaconInvalid},
		"wrong channel": {func(b *dot11.Beacon) { b.Channel = 36 }, dot11.ErrChannelUnknown},
		"unknown band":  {func(b *dot11.Beacon) { b.Band = "60GHz" }, dot11.ErrChannelUnknown},
		"6 GHz between two channels": {
			func(b *dot11.Beacon) { b.Band, b.Channel = dot11.Band6GHz, 39 }, dot11.ErrChannelUnknown,
		},
		"above 6 GHz": {
			func(b *dot11.Beacon) { b.Band, b.Channel = dot11.Band6GHz, 237 }, dot11.ErrChannelUnknown,
		},
	} {
		t.Run(name, func(t *testing.T) {
			beacon := good
			test.change(&beacon)
			if _, _, err := beacon.Frame(); !errors.Is(err, test.want) {
				t.Errorf("error = %v, want %v", err, test.want)
			}
		})
	}
}
