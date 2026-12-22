package protocols_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

const (
	ifOperStatusColumn = ".1.3.6.1.2.1.2.2.1.8."
	ifAliasColumn      = ".1.3.6.1.2.1.31.1.1.1.18."
	ifOperStatusUp     = "1"
)

// A described port is one somebody expects to be up, so a monitor raises it
// when it is down. A pack may only serve one where its own finding takes the
// link away, and a port nobody described must not claim a description.
func TestPacksServeADescribedPortDownOnlyWhereAFindingSaysSo(t *testing.T) {
	root := t.TempDir()
	t.Setenv("NIAC_LIBRARY_ROOT", root)
	if _, err := library.Open(root); err != nil {
		t.Fatal(err)
	}
	for _, pack := range scenario.Packs() {
		t.Run(pack.ID, func(t *testing.T) {
			generated, err := scenario.Generate(pack.Request)
			if err != nil {
				t.Fatal(err)
			}
			cut := portsThePackDeclaresDown(generated)
			stack := protocols.NewStack(nil, generated.Config, logging.NewDebugConfig(0))
			checked := 0
			for i := range generated.Config.Devices {
				device := &generated.Config.Devices[i]
				if agent := stack.SNMPAgent(device); agent != nil {
					checked += assertBaselinePorts(t, agent, device, cut)
				}
			}
			if checked == 0 {
				t.Error("no port was checked")
			}
		})
	}
}

// portsThePackDeclaresDown are the ports the manifest tells SEED to expect
// down, and every port of a device the findings leave silent.
func portsThePackDeclaresDown(result scenario.Result) map[string]bool {
	cut := map[string]bool{}
	for _, port := range result.Manifest.Down {
		cut[port.Device+" "+port.Interface] = true
	}
	for _, device := range result.Config.Devices {
		for _, port := range device.TrunkPorts {
			if slices.Contains(result.Manifest.Silent, device.Name) {
				cut[device.Name+" "+port.Interface] = true
			}
		}
	}

	return cut
}

func assertBaselinePorts(t *testing.T, agent *snmp.Agent, device *config.Device, cut map[string]bool) int {
	t.Helper()
	checked := 0
	for _, iface := range device.Interfaces {
		index, ok := agent.InterfaceIndex(iface.Name)
		if !ok {
			continue
		}
		checked++
		port := device.Name + " " + iface.Name
		alias := servedText(t, agent, ifAliasColumn, index)
		if alias != iface.Description {
			t.Errorf("%s serves ifAlias %q, described as %q", port, alias, iface.Description)
		}
		down := servedText(t, agent, ifOperStatusColumn, index) != ifOperStatusUp
		if down && alias != "" && !cut[port] {
			t.Errorf("%s, described as %q, is down and the manifest does not say so", port, alias)
		}
		if cut[port] && !down {
			t.Errorf("%s is up, though the manifest declares it down", port)
		}
	}

	return checked
}

func servedText(t *testing.T, agent *snmp.Agent, column string, index int) string {
	t.Helper()
	value, err := agent.HandleGet(fmt.Sprint(column, index))
	if err != nil {
		t.Fatalf("%s%d: %v", column, index, err)
	}

	return fmt.Sprint(value.Value)
}
