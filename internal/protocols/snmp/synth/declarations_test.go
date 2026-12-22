package synth_test

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp/synth"
)

// A synthesised walk has no device to excuse it, so it answers every object the
// way its MIB module declares.
func TestEveryModelMatchesItsMIBs(t *testing.T) {
	for _, model := range synth.AllModels() {
		t.Run(string(model.Vendor)+"/"+string(model.Model), func(t *testing.T) {
			profile, err := synth.PickModel(model.Vendor, model.Model)
			if err != nil {
				t.Fatal(err)
			}
			walk := synth.Build(profile, synth.DeviceInput{Hostname: "h1", IP: "10.0.0.1"}, synth.BuildOptions{})
			entries, err := snmp.ParseWalkContent(walk)
			if err != nil {
				t.Fatal(err)
			}
			findings, checked, err := snmp.CheckWalkDeclarations(entries)
			if err != nil {
				t.Fatal(err)
			}
			if checked == 0 {
				t.Fatal("no binding was checked")
			}
			for _, finding := range findings {
				t.Error(finding)
			}
		})
	}
}

// ifSpeed stops at 2^32-1 bit/s, and a faster port gives its rate in
// ifHighSpeed. Multiplying in 32 bits had 100G ports report 1.2G.
func TestFastPortsReportTheirRateInIfHighSpeed(t *testing.T) {
	entries := map[string]string{}
	for _, model := range synth.AllModels() {
		profile, err := synth.PickModel(model.Vendor, model.Model)
		if err != nil || profile.IfSpeedMbps < 10_000 {
			continue
		}
		walk, err := snmp.ParseWalkContent(
			synth.Build(profile, synth.DeviceInput{Hostname: "h1", IP: "10.0.0.1"}, synth.BuildOptions{}))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range walk {
			entries[entry.OID] = fmt.Sprint(entry.Value)
		}
		if got := entries[".1.3.6.1.2.1.2.2.1.5.1"]; got != "4294967295" {
			t.Errorf("%s ifSpeed = %v, want 4294967295", model.Model, got)
		}
		if got := entries[".1.3.6.1.2.1.31.1.1.1.15.1"]; got != strconv.Itoa(profile.IfSpeedMbps) {
			t.Errorf("%s ifHighSpeed = %v, want %d", model.Model, got, profile.IfSpeedMbps)
		}
	}
	if len(entries) == 0 {
		t.Fatal("no model is 10G or faster")
	}
}
