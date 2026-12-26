package capture

import (
	"testing"
	"time"

	"github.com/gopacket/gopacket/layers"
)

// Every row carries the same number of fraction digits, so the packet list's
// Time column can show one precision top to bottom as Wireshark does.
func TestPacketTimestampsKeepMicrosecondPrecision(t *testing.T) {
	base := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		offset time.Duration
		want   string
	}{
		{"whole second", 0, "2026-11-30T12:00:00.000000Z"},
		{"quarter second", 250 * time.Millisecond, "2026-11-30T12:00:00.250000Z"},
		{"microseconds", 1234567 * time.Microsecond, "2026-11-30T12:00:01.234567Z"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			packet := buildTCPPacket(t, 50000, 80, true, nil)
			packet.Metadata().Timestamp = base.Add(tc.offset)
			got := parsePacket(packet.Data(), packet.Metadata().CaptureInfo, 1, layers.LinkTypeEthernet).Timestamp
			if got != tc.want {
				t.Errorf("timestamp = %q, want %q", got, tc.want)
			}
		})
	}
}
