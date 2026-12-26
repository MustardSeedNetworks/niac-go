package api

import (
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

// What the device editor saves is a server that runs, with the lifetimes a
// file gets.
func TestDHCPv6RequestSavesARunningServer(t *testing.T) {
	pool := DHCPv6PoolRequest{RangeStart: "fd00::10", RangeEnd: "fd00::20"}
	device := &config.Device{}
	if err := applyDHCPv6Request(device, &DHCPv6Request{Enabled: true, Pools: []DHCPv6PoolRequest{pool}}); err != nil {
		t.Fatal(err)
	}
	got := device.DHCPv6Config
	if !got.Enabled || got.PreferredLifetime != config.DefaultDHCPv6PreferredLifetime ||
		got.ValidLifetime != config.DefaultDHCPv6ValidLifetime {
		t.Errorf("saved %+v", got)
	}

	short := &DHCPv6Request{Enabled: true, ValidLifetime: 3600}
	if err := applyDHCPv6Request(device, short); err != nil || device.DHCPv6Config.PreferredLifetime != 3600 {
		t.Errorf("a short valid lifetime alone gives %+v, %v", device.DHCPv6Config, err)
	}

	pool.RangeEnd = "fd00::1"
	if err := applyDHCPv6Request(device, &DHCPv6Request{Enabled: true, Pools: []DHCPv6PoolRequest{pool}}); err == nil {
		t.Error("a pool that ends before it starts was saved")
	}
}

// Settings that are switched off stay with the device.
func TestDHCPv6RequestKeepsSettingsThatAreOff(t *testing.T) {
	device := &config.Device{}
	off := &DHCPv6Request{DNSServers: []string{"fd00::53"}}
	if err := applyDHCPv6Request(device, off); err != nil || !device.DHCPv6Config.Silent() {
		t.Errorf("saved %+v, %v, want the settings with the server off", device.DHCPv6Config, err)
	}
	if err := applyDHCPv6Request(device, &DHCPv6Request{}); err != nil || device.DHCPv6Config != nil {
		t.Errorf("an empty block saved %+v, %v", device.DHCPv6Config, err)
	}
}
