package protocols_test

import (
	"testing"

	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/mibfacts"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

const declarationSweepBudget = 200_000

// capturedAPValues are the two objects a simulated access point answers as the
// Cisco AIR-AP1200 it is modelled on did: vendor algorithm 129, and an energy
// threshold of 0 where 802.11 has -100..-70.
func capturedAPValues() map[string]any {
	return map[string]any{
		"IEEE802dot11-MIB::dot11AuthenticationAlgorithm": 129,
		"IEEE802dot11-MIB::dot11EDThreshold":             0,
	}
}

// What a manager reads from a pack device agrees with the MIBs, whether NIAC
// computed the value or replayed it. Each type and model is swept once: the
// code that answers is the same in every pack.
func TestPackDevicesMatchTheirMIBs(t *testing.T) {
	facts, err := mibfacts.Standard()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	t.Setenv("NIAC_LIBRARY_ROOT", root)
	if _, err = library.Open(root); err != nil {
		t.Fatal(err)
	}
	swept := map[string]bool{}
	for _, pack := range scenario.Packs() {
		generated, genErr := scenario.Generate(pack.Request)
		if genErr != nil {
			t.Fatal(genErr)
		}
		stack := protocols.NewStack(nil, generated.Config, logging.NewDebugConfig(0))
		for i := range generated.Config.Devices {
			device := &generated.Config.Devices[i]
			agent := stack.SNMPAgent(device)
			model := device.Type + "/" + device.Properties["model"]
			if agent == nil || swept[model] {
				continue
			}
			swept[model] = true
			t.Run(pack.ID+"/"+device.Name, func(t *testing.T) {
				bindings, fault := snmp.SweepGetNext(agent, declarationSweepBudget)
				if fault != "" {
					t.Fatal(fault)
				}
				assertDeclared(t, facts, bindings)
			})
		}
	}
}

func assertDeclared(t *testing.T, facts *mibfacts.Facts, bindings []gosnmp.SnmpPDU) {
	t.Helper()
	excused := capturedAPValues()
	checked := 0
	for _, binding := range bindings {
		findings, known := facts.Check(binding.Name, binding.Type, binding.Value)
		if known {
			checked++
		}
		for _, finding := range findings {
			captured, listed := excused[finding.Module+"::"+finding.Field]
			if !listed || captured != binding.Value {
				t.Error(finding)
			}
		}
	}
	if checked == 0 {
		t.Error("no binding was checked")
	}
}
