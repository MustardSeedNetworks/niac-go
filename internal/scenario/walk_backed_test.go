package scenario_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/packwalks"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

const sysLocationOID = "1.3.6.1.2.1.1.6.0"

// A walk-backed device answers its recording's objects as itself: the pack's
// name, description, location, interfaces and chassis, with nothing of the
// recorded unit's identity left for the walk to contribute. Every walk NIAC
// ships backs at least one device, so none is dead weight.
func testWalkBackedDevicesServeTheirWalkAsThemselves(t *testing.T, fixture *packFixture) {
	replayed := make(map[string]bool)
	walkDir := t.TempDir()
	for _, name := range packwalks.Names() {
		content, err := packwalks.Content(name)
		if err != nil {
			t.Fatal(err)
		}
		if writeErr := os.WriteFile(filepath.Join(walkDir, name), content, 0o600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}

	for _, pack := range scenario.Packs() {
		t.Run(pack.ID, func(t *testing.T) {
			cfg := fixture.config(t, pack)
			for i := range cfg.Devices {
				device := &cfg.Devices[i]
				if device.SNMPConfig.WalkFile == "" {
					continue
				}
				walk := filepath.Base(device.SNMPConfig.WalkFile)
				if !packwalks.Has(walk) {
					t.Errorf("%s replays %s, which NIAC does not ship", device.Name, walk)
					continue
				}
				replayed[walk] = true
				assertServesWalkAsItself(t, device, filepath.Join(walkDir, walk))
			}
		})
	}

	if missing := slices.DeleteFunc(
		packwalks.Names(),
		func(name string) bool { return replayed[name] },
	); len(
		missing,
	) > 0 {
		t.Errorf("shipped walks no pack device replays: %v", missing)
	}
}

func assertServesWalkAsItself(t *testing.T, device *config.Device, walkPath string) {
	t.Helper()
	agent := snmp.NewAgent(device, 0)
	if err := agent.LoadWalkFile(walkPath); err != nil {
		t.Fatalf("%s load %s: %v", device.Name, walkPath, err)
	}
	for _, mib := range device.SNMPConfig.AddMibs {
		if err := agent.AddMib(mib.OID, mib.Type, mib.Value); err != nil {
			t.Fatalf("%s add_mibs %s: %v", device.Name, mib.OID, err)
		}
	}

	content, err := os.ReadFile(walkPath)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := snmp.ParseWalkContent(content)
	if err != nil || len(entries) == 0 {
		t.Fatalf("%s: walk %s parses to %d entries: %v", device.Name, walkPath, len(entries), err)
	}
	for _, entry := range []snmp.WalkEntry{entries[0], entries[len(entries)/2], entries[len(entries)-1]} {
		oid := entry.OID
		if oid[0] == '.' {
			oid = oid[1:]
		}
		if _, ok := agentValue(agent, oid); !ok {
			t.Errorf("%s does not answer %s from its walk", device.Name, oid)
		}
	}

	wantValue(t, agent, sysNameOID, device.Name)
	wantValue(t, agent, sysDescrOID, device.SNMPConfig.SysDescr)
	wantValue(t, agent, sysLocationOID, device.SNMPConfig.SysLocation)
	assertIfDescrsAreTheAuthoredInterfaces(t, agent, device)
	if isChassisDevice(device.Type) {
		wantValue(t, agent, entPhysicalName, device.Name)
		wantValue(t, agent, entPhysicalModel, device.Properties["model"])
	}
}
