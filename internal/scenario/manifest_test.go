package scenario_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

func generateHospital(t *testing.T, fixture *packFixture) scenario.Manifest {
	t.Helper()
	result := fixture.result(t, hospitalPack(t))

	return result.Manifest
}

func testManifestDeclaresItsSchemaVersion(t *testing.T, fixture *packFixture) {
	if got := generateHospital(t, fixture).SchemaVersion; got != 7 {
		t.Errorf("schema version = %d, want 6", got)
	}
}

// Generation is deterministic, so the request digest is the seed: a consumer
// holding it can regenerate the same scenario byte for byte.
func testManifestIdentityIsTheReproducibleInput(t *testing.T, fixture *packFixture) {
	first := generateHospital(t, fixture)
	second := generateHospital(t, fixture)
	if first.Identity.RequestSHA256 != second.Identity.RequestSHA256 {
		t.Fatal("same request produced two identities")
	}
	if first.Identity.RequestSHA256 == "" {
		t.Fatal("identity carries no request digest")
	}

	changed := hospitalPack(t).Request
	changed.Domain = "somewhere.else"
	other, err := scenario.Generate(changed)
	if err != nil {
		t.Fatal(err)
	}
	if other.Manifest.Identity.RequestSHA256 == first.Identity.RequestSHA256 {
		t.Error("a different request kept the same identity")
	}
	if first.Identity.Domain == "" {
		t.Error("identity omits the authored domain")
	}
}

func testManifestRecordsInterfaceTruth(t *testing.T, fixture *packFixture) {
	manifest := generateHospital(t, fixture)
	if manifest.Interfaces.Count == 0 {
		t.Fatal("interface truth carries no interfaces")
	}
	if manifest.Interfaces.SHA256 == "" {
		t.Error("interface truth carries no digest")
	}
	// The guided hospital story saturates both uplinks of MED-ACC-SW02 and the
	// matching distribution ends, now as four armed high_utilization faults
	// rather than a static band, so the injection screen can clear them.
	if len(manifest.Interfaces.Faults) != 4 {
		t.Errorf("authored faults = %d, want 4: %+v",
			len(manifest.Interfaces.Faults), manifest.Interfaces.Faults)
	}
}

func testManifestExpectedObservationsFollowTheAuthoredConfig(t *testing.T, fixture *packFixture) {
	observations := generateHospital(t, fixture).Observations
	for _, collector := range []string{"sys_info", "if_table", "lldp", "cdp"} {
		observation, ok := observations[collector]
		if !ok {
			t.Errorf("no expectation for %s", collector)
			continue
		}
		if observation.Devices == 0 {
			t.Errorf("%s expects no devices", collector)
		}
	}
	if observations["if_table"].Rows == 0 {
		t.Error("if_table expectation carries no interface rows")
	}
	if observations["sys_info"].Devices > generateHospital(t, fixture).DeviceCount {
		t.Error("more devices answer sys_info than exist")
	}
}

// An absent collector means no agent serves a row of the table it reads. That
// is not the same claim as a count of zero, and a consumer that treats
// them alike will assert emptiness the scenario never promised.
func testManifestOmitsObservationsNothingServes(t *testing.T, fixture *packFixture) {
	observations := generateHospital(t, fixture).Observations
	for _, collector := range []string{"bgp4_mib", "host_resources", "fdp"} {
		if _, ok := observations[collector]; ok {
			t.Errorf("%s expectation exists but the hospital pack serves none", collector)
		}
	}
}

// Neighbour tables cannot be complete before every advertiser has transmitted
// once, so the tolerance follows the slowest authored advertisement interval
// rather than a number someone picked.
func testManifestTimingFollowsProtocolAdvertisementIntervals(t *testing.T, fixture *packFixture) {
	timing := generateHospital(t, fixture).Timing
	if timing.LLDPIntervalSeconds != 15 || timing.CDPIntervalSeconds != 15 {
		t.Errorf("intervals = %+v, want LLDP and CDP at 15s", timing)
	}
	if timing.FDPIntervalSeconds != 0 {
		t.Error("hospital authors no FDP but the manifest states an FDP interval")
	}
	if timing.NeighborsStableAfterSeconds != 30 {
		t.Errorf("stable-after = %ds, want 30 (two 15s cycles)",
			timing.NeighborsStableAfterSeconds)
	}
}

// Physical interface and VLAN are deployment identity. A pack is portable and
// must stay silent about where it happens to be attached.
func testManifestNeverCarriesPhysicalBinding(t *testing.T, fixture *packFixture) {
	encoded, err := json.Marshal(generateHospital(t, fixture))
	if err != nil {
		t.Fatal(err)
	}
	// Logical interface names are pack content and appear in congestion. What
	// must never appear is where the pack is attached: a physical VLAN, an
	// access VLAN, an attachment mode, or a host NIC.
	for _, forbidden := range []string{
		"physicalVlan", "accessVlan", "attachmentMode", "eth0",
	} {
		if strings.Contains(string(encoded), forbidden) {
			t.Errorf("manifest leaks physical binding %q:\n%s", forbidden, encoded)
		}
	}
}

// The version 4 additions are derived, not frozen, so a pack still pins only
// the parity subset. This asserts the packs endpoint's shape is unchanged by
// the bump — consumers reading pack.manifest.deviceCount are unaffected.
func TestPackManifestKeepsItsPublishedShape(t *testing.T) {
	encoded, err := json.Marshal(hospitalPack(t))
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		ManifestVersion int                        `json:"manifestVersion"`
		Manifest        map[string]json.RawMessage `json:"manifest"`
	}
	if err = json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.ManifestVersion != 7 {
		t.Errorf("manifestVersion = %d, want 7", decoded.ManifestVersion)
	}
	want := []string{
		"deviceCount", "networkCount", "linkCount",
		"deviceNamesSha256", "networksSha256", "linksSha256", "interfacesSha256",
		"protocolConfigSha256",
	}
	if len(decoded.Manifest) != len(want) {
		t.Fatalf("pack manifest keys = %v, want exactly %v", decoded.Manifest, want)
	}
	for _, key := range want {
		if _, ok := decoded.Manifest[key]; !ok {
			t.Errorf("pack manifest lost %s", key)
		}
	}
}

// Every pack with a VMware host carries the recording's four datastores past
// SEED's threshold, and a pack without one declares an empty list rather than
// omitting the key: an absent key would read as "no claim", not "raise nothing".
// Only the warehouse holds a port down, and its unpowered AP answers nothing.
func testManifestDeclaresTheRecordedDatastoresAsBaseline(t *testing.T, fixture *packFixture) {
	for _, pack := range scenario.Packs() {
		t.Run(pack.ID, func(t *testing.T) {
			manifest := fixture.result(t, pack).Manifest
			encoded, err := json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(encoded), `"baselineConditions":[`) {
				t.Fatalf("manifest has no baselineConditions list: %s", encoded)
			}
			want := recordedDatastores(fixture.config(t, pack))
			down, silent := []scenario.InterfaceRef{}, []string{}
			if pack.ID == "warehouse" {
				down = []scenario.InterfaceRef{{Device: "FUL-ACC-SW01", Interface: "TenGigabitEthernet1/0/1"}}
				silent = []string{"FUL-WAP-B01-F01-01"}
			}
			if !slices.Equal(manifest.Down, down) {
				t.Errorf("downInterfaces = %+v, want %+v", manifest.Down, down)
			}
			if !slices.Equal(manifest.Silent, silent) {
				t.Errorf("silentDevices = %v, want %v", manifest.Silent, silent)
			}
			if !slices.Equal(manifest.Baseline, want) {
				t.Errorf("baselineConditions = %+v, want %+v", manifest.Baseline, want)
			}
		})
	}
}

// recordedDatastores is what a pack's VMware host serves past SEED's
// threshold: datastores 6 to 9 of the recording, or nothing without one.
func recordedDatastores(cfg *config.Config) []scenario.BaselineCondition {
	var want []scenario.BaselineCondition
	for _, device := range cfg.Devices {
		if !strings.HasSuffix(device.SNMPConfig.WalkFile, "pack-hypervisor-vmware-esxi.walk") {
			continue
		}
		for index := 6; index <= 9; index++ {
			want = append(want, scenario.BaselineCondition{
				Rule: scenario.RuleHighDisk, Device: device.Name, StorageIndex: index,
				StorageDescr: fmt.Sprintf("/vmfs/volumes/datastore-%02d", index),
			})
		}
	}
	return want
}
