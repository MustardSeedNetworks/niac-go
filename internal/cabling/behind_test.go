package cabling_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/cabling"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

func TestBehindNamesEachDeviceUnderItsNearestPort(t *testing.T) {
	trunk := func(port, peer, peerPort string) config.TrunkPort {
		return config.TrunkPort{Interface: port, RemoteDevice: peer, RemoteInterface: peerPort}
	}
	// core and dist are joined by a two-port bundle, and access is wired to
	// both of them.
	cfg := &config.Config{Devices: []config.Device{
		{
			Name:         "core",
			PortChannels: []config.PortChannel{{ID: 1, Members: []string{"Gi1", "Gi2"}}},
			TrunkPorts: []config.TrunkPort{
				trunk("Port-channel1", "dist", "Port-channel1"),
				trunk("Gi3", "access", "Gi1"),
			},
		},
		{
			Name:         "dist",
			PortChannels: []config.PortChannel{{ID: 1, Members: []string{"Gi1", "Gi2"}}},
			TrunkPorts:   []config.TrunkPort{trunk("Gi3", "access", "Gi2"), trunk("Gi4", "server", "eth0")},
		},
		{Name: "access", TrunkPorts: []config.TrunkPort{trunk("Gi5", "client", "eth0")}},
		{Name: "server"},
		{Name: "client"},
		{Name: "alone"},
	}}
	graph := cabling.New(cfg)
	tests := map[string]map[string][]string{
		"core":   {"Gi1": {"dist", "server"}, "Gi3": {"access", "client"}},
		"access": {"Gi1": {"core"}, "Gi2": {"dist", "server"}, "Gi5": {"client"}},
		"client": {"eth0": {"access", "core", "dist", "server"}},
		"alone":  {},
	}
	for index := range cfg.Devices {
		device := &cfg.Devices[index]
		want, checked := tests[device.Name]
		if !checked {
			continue
		}
		got := make(map[string][]string)
		for port, devices := range graph.Behind(device) {
			for _, behind := range devices {
				got[port] = append(got[port], behind.Name)
			}
			slices.Sort(got[port])
		}
		if !maps.EqualFunc(got, want, slices.Equal) {
			t.Errorf("behind %s: %v, want %v", device.Name, got, want)
		}
	}
}
