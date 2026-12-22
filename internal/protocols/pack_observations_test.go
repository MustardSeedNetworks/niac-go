package protocols_test

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

// The tables SEED's collectors walk (seed internal/polling/snmp/collectors).
const (
	ifTablePrefix         = "1.3.6.1.2.1.2.2.1"
	ifXTablePrefix        = "1.3.6.1.2.1.31.1.1.1"
	ipCidrRouteTable      = "1.3.6.1.2.1.4.24.4.1"
	ipRouteTable          = "1.3.6.1.2.1.4.21.1"
	dot1qTpFdbTable       = "1.3.6.1.2.1.17.7.1.2.2.1"
	dot1qTpFdbPortColumn  = "2"
	lldpRemTable          = "1.0.8802.1.1.2.1.4.1.1"
	cdpCacheTable         = "1.3.6.1.4.1.9.9.23.1.2.1.1"
	foundryFDPCacheTable  = "1.3.6.1.4.1.1991.1.1.3.2.2.1"
	pethPsePortTable      = "1.3.6.1.2.1.105.1.1.1"
	hrStorageEntry        = "1.3.6.1.2.1.25.2.3.1"
	tableIndexAfterColumn = 2
)

// TestShippedPacks runs every check that reads the served MIB of a shipped
// pack over one generation of each: generating and loading the seven packs is
// most of what each check costs, and several times that under the race
// detector.
func TestShippedPacks(t *testing.T) {
	for _, pack := range scenario.Packs() {
		t.Run(pack.ID, func(t *testing.T) {
			shipped := loadShippedPack(t, pack)
			t.Run("sites elect their primary core", func(t *testing.T) {
				checkPackSitesElectTheirPrimaryCore(t, shipped)
			})
			t.Run("manifest observations match the served tables", func(t *testing.T) {
				checkManifestObservationsMatchTheServedTables(t, shipped)
			})
			t.Run("manifest baseline conditions match the served storage table", func(t *testing.T) {
				checkManifestBaselineMatchesTheServedStorage(t, shipped)
			})
			t.Run("site resolvers answer internet names", func(t *testing.T) {
				checkPackSiteResolversAnswerInternetNames(t, shipped)
			})
			t.Run("DHCP offers a primary and secondary resolver that agree", func(t *testing.T) {
				checkPackDHCPOffersAgreeingResolverPair(t, shipped)
			})
			t.Run("resolver names fit the tester's lookup name", func(t *testing.T) {
				checkPackResolverNamesFitTheTester(t, shipped)
			})
		})
	}
}

// shippedPack is one generated pack and the stack serving it.
type shippedPack struct {
	cfg      *config.Config
	manifest scenario.Manifest
	stack    *protocols.Stack
}

// loadShippedPack generates a pack and binds its stack to the compiled fabric,
// as the daemon runs one: an unbound stack serves routes the daemon never would.
func loadShippedPack(t *testing.T, pack scenario.Pack) shippedPack {
	t.Helper()
	// A pack's walk-backed devices replay the walks the daemon installs in
	// its content library when it opens it.
	root := t.TempDir()
	t.Setenv("NIAC_LIBRARY_ROOT", root)
	if _, err := library.Open(root); err != nil {
		t.Fatal(err)
	}
	result, err := scenario.Generate(pack.Request)
	if err != nil {
		t.Fatal(err)
	}
	report := fabric.CompileConfig(result.Config)
	if !report.Safe {
		t.Fatalf("compile fabric: %v", report.Diagnostics)
	}
	stack := protocols.NewStack(nil, result.Config, logging.NewDebugConfig(0))
	stack.ConfigureFabric(&report.Topology)

	return shippedPack{cfg: result.Config, manifest: result.Manifest, stack: stack}
}

// A pack's expectedObservations is a promise to SEED's SNMP acceptance, which
// polls every agent of the running pack and fails on any count that differs.
// The manifest is built from the scenario's config, so this derives each count
// the other way -- from the tables the agents actually serve -- the way SEED's
// collectors read them (niac-go#2353).
func checkManifestObservationsMatchTheServedTables(t *testing.T, pack shippedPack) {
	t.Helper()
	served := servedObservations(pack)
	promised := pack.manifest.Observations
	for _, collector := range slices.Sorted(maps.Keys(served)) {
		if got, want := served[collector], promised[collector]; got != want {
			t.Errorf("%s: served %+v, manifest promises %+v", collector, got, want)
		}
	}
	for _, collector := range slices.Sorted(maps.Keys(promised)) {
		if _, ok := served[collector]; !ok {
			t.Errorf("%s: manifest promises %+v, no agent serves a row", collector, promised[collector])
		}
	}
}

// servedObservations tallies what each collector finds across every agent: a
// device counts when the collector finds at least one row there. Collectors
// that report only a device count (sys_info and the neighbour tables) carry no
// rows, matching the manifest's shape.
func servedObservations(pack shippedPack) map[string]scenario.Observation {
	stack, cfg := pack.stack, pack.cfg
	observations := map[string]scenario.Observation{}
	tally := func(collector string, rows int, withRows bool) {
		if rows == 0 {
			return
		}
		observation := observations[collector]
		observation.Devices++
		if withRows {
			observation.Rows += rows
		}
		observations[collector] = observation
	}

	for i := range cfg.Devices {
		device := &cfg.Devices[i]
		walk := func(prefix string) []string {
			oids, _ := stack.SNMPWalk(device, prefix)
			return oids
		}
		if _, ok := stack.SNMPWalk(device, ifTablePrefix); !ok || slices.Contains(pack.manifest.Silent, device.Name) {
			continue
		}

		tally(scenario.CollectorSysInfo, 1, false)
		interfaces := tableRows(ifTablePrefix, walk(ifTablePrefix))
		maps.Copy(interfaces, tableRows(ifXTablePrefix, walk(ifXTablePrefix)))
		tally(scenario.CollectorIfTable, len(interfaces), true)
		routes := tableRows(ipCidrRouteTable, walk(ipCidrRouteTable))
		if len(routes) == 0 {
			routes = tableRows(ipRouteTable, walk(ipRouteTable))
		}
		tally(scenario.CollectorRouting, len(routes), true)
		tally(scenario.CollectorFDB, fdbPorts(stack, device), true)
		tally(scenario.CollectorLLDP, len(tableRows(lldpRemTable, walk(lldpRemTable))), false)
		tally(scenario.CollectorCDP, len(tableRows(cdpCacheTable, walk(cdpCacheTable))), false)
		tally(scenario.CollectorFDP, len(tableRows(foundryFDPCacheTable, walk(foundryFDPCacheTable))), false)
		tally(scenario.CollectorPoE, len(tableRows(pethPsePortTable, walk(pethPsePortTable))), true)
	}

	return observations
}

// tableRows returns the distinct row indexes a table walk covers. ifTable and
// ifXTable share an index, so merging theirs gives one row per interface, as
// SEED's iftable collector merges them.
func tableRows(prefix string, oids []string) map[string]bool {
	rows := map[string]bool{}
	for _, oid := range oids {
		parts := strings.SplitN(strings.TrimPrefix(oid, prefix+"."), ".", tableIndexAfterColumn)
		if len(parts) == tableIndexAfterColumn {
			rows[parts[1]] = true
		}
	}

	return rows
}

// fdbPorts counts the distinct bridge ports dot1qTpFdbTable places a MAC on:
// SEED counts the switch ports an endpoint is learned on, not MAC entries.
func fdbPorts(stack *protocols.Stack, device *config.Device) int {
	ports := map[any]bool{}
	column := dot1qTpFdbTable + "." + dot1qTpFdbPortColumn + "."
	oids, _ := stack.SNMPWalk(device, dot1qTpFdbTable)
	for _, oid := range oids {
		if !strings.HasPrefix(oid, column) {
			continue
		}
		value, err := stack.SNMPGet(device, oid)
		if err == nil && value != nil {
			ports[value.Value] = true
		}
	}

	return len(ports)
}

// A pack's baselineConditions tell SEED which high-disk findings its first
// poll must raise and that it must raise no other. The manifest derives them
// from the walks; this derives them from what each agent serves, the way
// SEED's host-resources collector and high-disk rule read it, so a walk
// substitution, a resource fault or an add_mibs overlay that moves a volume
// fails here rather than in SEED's nightly run.
func checkManifestBaselineMatchesTheServedStorage(t *testing.T, pack shippedPack) {
	t.Helper()
	volumeTypes := []string{
		"1.3.6.1.2.1.25.2.1.4", "1.3.6.1.2.1.25.2.1.8", "1.3.6.1.2.1.25.2.1.9", "1.3.6.1.2.1.25.2.1.10",
	}
	served := []scenario.BaselineCondition{}
	for i := range pack.cfg.Devices {
		device := &pack.cfg.Devices[i]
		oids, ok := pack.stack.SNMPWalk(device, hrStorageEntry)
		if !ok {
			continue
		}
		column := func(name, index string) string {
			value, err := pack.stack.SNMPGet(device, hrStorageEntry+"."+name+"."+index)
			if err != nil || value == nil {
				return ""
			}
			return strings.TrimPrefix(fmt.Sprint(value.Value), ".")
		}
		for _, index := range slices.Sorted(maps.Keys(tableRows(hrStorageEntry, oids))) {
			size, sizeErr := strconv.ParseInt(column("5", index), 10, 64)
			used, usedErr := strconv.ParseInt(column("6", index), 10, 64)
			if sizeErr != nil || usedErr != nil || size == 0 ||
				!slices.Contains(volumeTypes, column("2", index)) || used*100 < size*scenario.HighStoragePercent {
				continue
			}
			n, err := strconv.Atoi(index)
			if err != nil {
				t.Fatalf("%s: hrStorage index %q: %v", device.Name, index, err)
			}
			served = append(served, scenario.BaselineCondition{
				Rule: scenario.RuleHighDisk, Device: device.Name, StorageIndex: n, StorageDescr: column("3", index),
			})
		}
	}
	slices.SortFunc(served, func(a, b scenario.BaselineCondition) int {
		return cmp.Or(cmp.Compare(a.Device, b.Device), cmp.Compare(a.StorageIndex, b.StorageIndex))
	})
	if !slices.Equal(served, pack.manifest.Baseline) {
		t.Errorf("served storage raises %+v, manifest declares %+v", served, pack.manifest.Baseline)
	}
}
