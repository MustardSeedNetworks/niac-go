// SPDX-License-Identifier: BUSL-1.1

package dot11_test

import (
	"bytes"
	"net"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/protocols/dot11"
)

// The octets were read back with tshark, field by field.
func TestWiFi6IsDescribedOn6GHz(t *testing.T) {
	beacon := dot11.Beacon{
		SSID: "ward", BSSID: net.HardwareAddr{2, 0, 0, 0, 0, 1}, Band: dot11.Band6GHz, Channel: 37,
	}
	want := slices.Concat(
		// Capabilities: nothing optional, 20 MHz only, MCS 0 to 7 on one stream.
		[]byte{255, 22, 35}, make([]byte, 6+11), []byte{0xfc, 0xff, 0xfc, 0xff},
		// Operation: 16 µs extension, no send limit, 6 GHz information, no colour.
		[]byte{255, 12, 36, 0xf4, 0x3f, 0x03, 0x81, 0xfc, 0xff},
		// Channel 37, 20 MHz and indoor, its centre, no second segment, 6 Mbit/s.
		[]byte{37, 0, 37, 0, 6},
		// Band capabilities: no spatial power saving.
		[]byte{255, 3, 59, 0x00, 0x06},
	)
	_, tail, err := beacon.Frame()
	if err != nil || !bytes.Equal(tail, want) {
		t.Errorf("beacon ends with % x, %v\nwant % x", tail, err, want)
	}
	response, err := beacon.ProbeResponse(net.HardwareAddr{2, 0, 0, 0, 0, 2})
	if err != nil || !bytes.HasSuffix(response, want) {
		t.Errorf("probe response ends otherwise: % x, %v", response, err)
	}
}
