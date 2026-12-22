package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

const discoveryDefaultsYAML = `discovery_protocols:
  lldp: {enabled: false}
  cdp: {enabled: true, interval: 90}
  edp: {enabled: true}
devices:
  - name: plain
    type: switch
    mac: "02:00:00:00:00:01"
    ips: ["192.0.2.1"]
  - name: own
    type: switch
    mac: "02:00:00:00:00:02"
    ips: ["192.0.2.2"]
    lldp: {enabled: true}
    cdp: {enabled: false}
`

func TestDiscoveryDefaultsReachDevicesWithoutTheirOwnBlock(t *testing.T) {
	cfg, err := config.LoadYAMLBytes([]byte(discoveryDefaultsYAML))
	if err != nil {
		t.Fatal(err)
	}
	plain, own := cfg.Devices[0], cfg.Devices[1]

	if plain.LLDPConfig == nil || plain.LLDPConfig.Enabled {
		t.Errorf("plain LLDP = %+v, want the fleet's off", plain.LLDPConfig)
	}
	// 180 s of hold would expire a neighbour that speaks every 90 s after one
	// lost frame, and 255 is the most CDP's one byte holds.
	if cdp := plain.CDPConfig; cdp == nil || !cdp.Enabled || cdp.AdvertiseInterval != 90 || cdp.Holdtime != 255 {
		t.Errorf("plain CDP = %+v, want on every 90 s, held 255 s", cdp)
	}
	if edp := plain.EDPConfig; edp == nil || !edp.Enabled ||
		edp.AdvertiseInterval != config.DefaultEDPAdvertiseInterval {
		t.Errorf("plain EDP = %+v, want on at the default interval", edp)
	}
	if plain.FDPConfig != nil {
		t.Errorf("plain FDP = %+v, want none: the fleet states none", plain.FDPConfig)
	}
	if !own.LLDPConfig.Enabled || own.CDPConfig.Enabled {
		t.Errorf("own LLDP = %+v, CDP = %+v; want its own block to win both ways", own.LLDPConfig, own.CDPConfig)
	}
}

// A save keeps the default in one place, so that changing it later still
// reaches the devices.
func TestSavingDoesNotCopyDiscoveryDefaultsIntoDevices(t *testing.T) {
	cfg, err := config.LoadYAMLBytes([]byte(discoveryDefaultsYAML))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := config.MarshalConfigYAML(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for protocol, want := range map[string]int{"edp:": 1, "cdp:": 2, "lldp:": 2} {
		if got := strings.Count(string(saved), " "+protocol); got != want {
			t.Errorf("%q appears %d times, want %d:\n%s", protocol, got, want, saved)
		}
	}

	cfg.DiscoveryProtocols.CDP = nil
	cfg.ApplyDiscoveryDefaults()
	if cfg.Devices[0].CDPConfig != nil {
		t.Errorf("CDP = %+v after the default is gone, want none", cfg.Devices[0].CDPConfig)
	}
	if cfg.Devices[1].CDPConfig == nil {
		t.Error("the device's own CDP block went with the default")
	}
}

func TestDiscoveryIntervalOutOfRangeIsRefused(t *testing.T) {
	for name, line := range map[string]string{
		"fleet negative":  "interval: 90}",
		"device too long": "lldp: {enabled: true}",
	} {
		replacement := map[string]string{
			"fleet negative": "interval: -1}", "device too long": "lldp: {enabled: true, advertise_interval: 3601}",
		}[name]
		t.Run(name, func(t *testing.T) {
			if _, err := config.LoadYAMLBytes(
				[]byte(strings.Replace(discoveryDefaultsYAML, line, replacement, 1))); err == nil {
				t.Fatal("the interval was accepted")
			}
		})
	}
}

func TestSegmentsBesideARoutedFabricAreRefused(t *testing.T) {
	const segments = `segments:
  - tag: 200
    devices:
      - name: r1
        type: router
        mac: "02:00:00:00:00:01"
        ips: ["192.0.2.1"]
`
	for name, fabric := range map[string]string{
		"networks":    "networks:\n  - {name: lab, subnet: 192.0.2.0/24}\n",
		"attachments": "attachments:\n  - {name: tester, connect: lab}\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := config.LoadYAMLBytes([]byte(fabric + segments))
			if !errors.Is(err, config.ErrSegmentsAndNetworks) {
				t.Fatalf("error = %v, want ErrSegmentsAndNetworks", err)
			}
		})
	}
	if _, err := config.LoadYAMLBytes([]byte(segments)); err != nil {
		t.Fatalf("segments alone: %v", err)
	}
}
