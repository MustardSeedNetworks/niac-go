package protocols

import (
	"context"
	"maps"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// Each device keeps its own interval on the wire, authored or not, whichever
// protocol it speaks.
func TestDevicesAdvertiseAtTheirOwnInterval(t *testing.T) {
	const listen = 121 * time.Second
	for protocol, tt := range map[string]struct {
		author   func(device *config.Device, seconds int)
		run      func(stack *Stack, ctx context.Context) error
		standard int
	}{
		"LLDP": {
			author:   func(d *config.Device, s int) { d.LLDPConfig = &config.LLDPConfig{Enabled: true, AdvertiseInterval: s} },
			run:      func(s *Stack, ctx context.Context) error { return s.lldpHandler.advertise(ctx) },
			standard: 9,
		},
		"CDP": {
			author:   func(d *config.Device, s int) { d.CDPConfig = &config.CDPConfig{Enabled: true, AdvertiseInterval: s} },
			run:      func(s *Stack, ctx context.Context) error { return s.cdpHandler.advertise(ctx) },
			standard: 9,
		},
		"EDP": {
			author:   func(d *config.Device, s int) { d.EDPConfig = &config.EDPConfig{Enabled: true, AdvertiseInterval: s} },
			run:      func(s *Stack, ctx context.Context) error { return s.edpHandler.advertise(ctx) },
			standard: 5,
		},
		"FDP": {
			author:   func(d *config.Device, s int) { d.FDPConfig = &config.FDPConfig{Enabled: true, AdvertiseInterval: s} },
			run:      func(s *Stack, ctx context.Context) error { return s.fdpHandler.advertise(ctx) },
			standard: 3,
		},
	} {
		t.Run(protocol, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				devices := []config.Device{
					{Name: "standard", Type: "switch", MACAddress: []byte{2, 0, 0, 0, 0, 1}},
					{Name: "fast", Type: "switch", MACAddress: []byte{2, 0, 0, 0, 0, 2}},
					{Name: "slow", Type: "switch", MACAddress: []byte{2, 0, 0, 0, 0, 3}},
				}
				for i, seconds := range []int{0, 5, 100} {
					tt.author(&devices[i], seconds)
				}
				sent := &discoveryCapture{}
				stack := newStack(sent, &config.Config{Devices: devices}, logging.NewDebugConfig(0))

				ctx, cancel := context.WithTimeout(t.Context(), listen)
				defer cancel()
				if err := tt.run(stack, ctx); err != nil {
					t.Fatal(err)
				}
				drainDiscoveryPackets(stack)
				// 121 s, each counted from a frame at once.
				want := map[string]int{
					"02:00:00:00:00:01": tt.standard, "02:00:00:00:00:02": 25, "02:00:00:00:00:03": 2,
				}
				frames := map[string]int{}
				for _, source := range sent.sources {
					frames[source]++
				}
				if !maps.Equal(frames, want) {
					t.Errorf("frames by device = %v, want %v", frames, want)
				}
			})
		})
	}
}
