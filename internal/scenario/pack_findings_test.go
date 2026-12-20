package scenario_test

import (
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

// Every pack but the stress bed ships its findings, because a map that renders
// uniformly healthy gives an engineer nothing to find and proves nothing about
// a discovery tool. enterprise-scale stays clean on purpose: it is a scale bed,
// and a fault there is noise in a 543-device sweep.
func TestEveryPackShipsItsFindings(t *testing.T) {
	t.Parallel()

	want := map[string][]string{
		"hospital":         {"high_utilization"},
		"warehouse":        {"poe_loss"},
		"manufacturing":    {"fcs_errors", "half_duplex"},
		"retail":           {"dhcp_no_offer"},
		"campus":           {"packet_discards"},
		"service-provider": {"latency"},
	}

	for _, pack := range scenario.Packs() {
		if pack.ID == "enterprise-scale" {
			if len(pack.Request.Faults) != 0 {
				t.Errorf("%s authors %d faults, want none: it is a stress bed",
					pack.ID, len(pack.Request.Faults))
			}

			continue
		}
		expected, known := want[pack.ID]
		if !known {
			t.Errorf("pack %q has no expected finding; add one or say why it ships clean", pack.ID)

			continue
		}
		authored := make(map[string]bool)
		for _, fault := range pack.Request.Faults {
			if !slices.Contains(expected, fault.Type) {
				t.Errorf("%s authors %s, want only %v", pack.ID, fault.Type, expected)
			}
			authored[fault.Type] = true
		}
		for _, finding := range expected {
			if !authored[finding] {
				t.Errorf("%s authors no %s finding", pack.ID, finding)
			}
		}
	}
}

// seed's snmp-half-duplex rule needs one up ethernet port that reports half
// duplex (seed S6-3). The finding is the port's configuration, so it is checked
// where the agent reads it: the generated config.
func TestManufacturingServesOneHalfDuplexPort(t *testing.T) {
	t.Parallel()

	result, err := scenario.Generate(packRequest(t, "manufacturing"))
	if err != nil {
		t.Fatalf("generate manufacturing: %v", err)
	}
	var half []string
	for _, device := range result.Config.Devices {
		for _, iface := range device.Interfaces {
			if iface.Duplex == "half" {
				half = append(half, device.Name+" "+iface.Name+" "+iface.OperStatus)
			}
		}
	}
	if want := []string{"PLT-ACC-SW01 GigabitEthernet1/0/10 up"}; !slices.Equal(half, want) {
		t.Errorf("half-duplex ports = %v, want %v", half, want)
	}
}

// The finding has to survive generation, not merely sit in the request: it is
// armed from the authored config, so a fault that never reaches the config is
// a fault the simulation never serves.
func testEachFindingReachesTheAuthoredConfig(t *testing.T, fixture *packFixture) {
	t.Parallel()

	for _, pack := range scenario.Packs() {
		if len(pack.Request.Faults) == 0 {
			continue
		}
		cfg := fixture.configByID(t, pack.ID)
		armed := 0
		for index := range cfg.Devices {
			armed += len(cfg.Devices[index].Faults)
			for _, iface := range cfg.Devices[index].Interfaces {
				armed += len(iface.Faults)
				if iface.Duplex == "half" {
					armed++
				}
			}
		}
		if armed != len(pack.Request.Faults) {
			t.Errorf("%s: %d faults authored, %d reached the config",
				pack.ID, len(pack.Request.Faults), armed)
		}
	}
}

// The manifest is the expected truth a consumer checks itself against, so a
// pack's finding belongs in it rather than being left for the consumer to
// infer from counters.
func testManifestCarriesTheAuthoredFindings(t *testing.T, fixture *packFixture) {
	t.Parallel()

	for _, pack := range scenario.Packs() {
		result := fixture.result(t, pack)
		got := len(result.Manifest.Interfaces.Faults)
		if got != len(pack.Request.Faults) {
			t.Errorf("%s: manifest carries %d faults, authored %d",
				pack.ID, got, len(pack.Request.Faults))
		}
	}
}

// A finding that names something the pack does not generate is a typo, and a
// typo that silently produces a healthy map is the worst outcome: the whole
// point is that an engineer finds the fault.
func TestAFindingMustNameSomethingReal(t *testing.T) {
	t.Parallel()

	cases := map[string]scenario.PackFault{
		"interface": {
			Device: "MED-ACC-SW02", Interface: "HundredGigabitEthernet9/9/9",
			Type: "high_utilization",
		},
		"device": {Device: "MED-NOPE-01", Type: "dhcp_no_offer"},
		"half duplex off ethernet": {
			Device: "MED-ACC-SW02", Interface: "Vlan200", Type: "half_duplex",
		},
	}

	for name, fault := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			request := packRequest(t, "hospital")
			request.Faults = append(request.Faults, fault)
			if _, err := scenario.Generate(request); err == nil {
				t.Error("a fault naming something that does not exist generated a fleet")
			}
		})
	}
}
