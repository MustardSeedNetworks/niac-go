//go:build (linux || darwin) && integration

package wiretest_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"
	"gopkg.in/yaml.v3"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

// Counter columns a consumer reads to see the findings that are counters.
const (
	oidIfDescr     = ".1.3.6.1.2.1.2.2.1.2"
	oidIfInErrors  = ".1.3.6.1.2.1.2.2.1.14"
	oidIfInDiscard = ".1.3.6.1.2.1.2.2.1.13"
	oidIfHCInOcts  = ".1.3.6.1.2.1.31.1.1.1.6"
	oidIfHighSpeed = ".1.3.6.1.2.1.31.1.1.1.15"
)

// Each pack ships one finding (P2-7). Authoring it is not enough: a finding a
// consumer cannot see on the wire is not a finding, so each counter-shaped one
// is polled here through SNMP exactly as a collector would.
//
// Only columns that read zero on a healthy interface belong here. "The counter
// moved" is vacuous for octets, which climb on every interface from its
// baseline utilization band whether or not anything is wrong — measured: with
// the hospital fault removed, ifHCInOctets still moved 537,145,210 to
// 9,297,379,472 and the assertion passed. Saturation is asserted as a rate
// instead, below.
//
// The device under test is site-internal, reachable only because the test end
// sits on the pack's attachment port and routes through its gateway, the way a
// real tester plugged in there does.
func TestEachPackFindingIsVisibleOnTheWire(t *testing.T) {
	cases := []struct {
		pack      string
		device    string
		iface     string
		column    string
		columnOID string
	}{
		{"manufacturing", "PLT-ACC-SW01", "HundredGigabitEthernet1/0/49", "ifInErrors", oidIfInErrors},
		{"campus", "NTH-ACC-SW01", "HundredGigabitEthernet1/0/49", "ifInDiscards", oidIfInDiscard},
	}

	for _, testCase := range cases {
		t.Run(testCase.pack, func(t *testing.T) {
			authored, _ := startPack(t, testCase.pack)
			client := dialDevice(t, authored, testCase.device)
			index := interfaceIndex(t, client, testCase.iface)

			first := counterAt(t, client, testCase.columnOID, index)
			// Two polls a second apart: a finding that is true at the first
			// poll still has to keep moving, and a static value would mean the
			// fault armed and then did nothing.
			time.Sleep(time.Second)
			second := counterAt(t, client, testCase.columnOID, index)

			if second <= first {
				t.Errorf("%s %s %s did not move between polls (%d then %d); the finding is not visible to a collector",
					testCase.device, testCase.iface, testCase.column, first, second)
			}
			t.Logf("%s: %s %s %s moved %d -> %d",
				testCase.pack, testCase.device, testCase.iface, testCase.column, first, second)
		})
	}
}

// startPack generates and starts one shipped pack the way the product does, so
// the thing under test is the artifact a customer runs, and puts the test end
// on the pack's attachment port. The generated YAML is the authored truth every
// assertion reads, so the thing under test and the thing compared against are
// one artifact; a hand-written config here would be an oracle, not the product.
func startPack(t *testing.T, id string, pins ...converter.AttachmentPin) (*config.Config, packAttachment) {
	t.Helper()
	authored, attachment, _ := startPackDaemon(t, id, pins...)
	return authored, attachment
}

// startPackDaemon is startPack for a test that also drives the daemon running
// the pack, under the session ID packSession names.
func startPackDaemon(
	t *testing.T, id string, pins ...converter.AttachmentPin,
) (*config.Config, packAttachment, *daemon.Daemon) {
	t.Helper()
	requireWire(t)

	var pack scenario.Pack
	for _, candidate := range scenario.Packs() {
		if candidate.ID == id {
			pack = candidate

			break
		}
	}
	if pack.ID == "" {
		t.Fatalf("no pack with id %q; scenario.Packs() no longer ships it", id)
	}

	result, err := scenario.Generate(pack.Request)
	if err != nil {
		t.Fatalf("scenario.Generate(%s): %v", id, err)
	}
	if len(pins) > 0 {
		result.YAML = pinClients(t, result.YAML, pins)
	}
	authored, err := config.LoadYAMLBytes(result.YAML)
	if err != nil {
		t.Fatalf("loading the generated %s YAML: %v", id, err)
	}

	attachment := resolveAttachment(t, authored, pack.Request.AttachmentName)
	attachment.join(t)

	// Without this the daemon persists the inline config into the invoking
	// user's real ~/.niac/configs.
	t.Setenv("NIAC_CONFIGS_DIR", t.TempDir())
	d, err := daemon.NewDaemon(daemon.Config{
		StoragePath: "disabled",
		AttachmentPolicies: []fabric.PhysicalAttachmentPolicy{{
			Interface: simIface, Mode: fabric.ModeAccess, AccessVLAN: accessVLAN,
		}},
	})
	if err != nil {
		t.Fatalf("daemon.NewDaemon: %v", err)
	}
	if startErr := d.StartSimulation(api.SimulationRequest{
		SessionID:      packSession(id),
		Interface:      simIface,
		Attachment:     pack.Request.AttachmentName,
		AttachmentMode: fabric.ModeAccess,
		AccessVLAN:     accessVLAN,
		ConfigData:     string(result.YAML),
	}); startErr != nil {
		t.Fatalf("StartSimulation(%s) on %s: %v", id, simIface, startErr)
	}
	t.Cleanup(func() {
		if stopErr := d.StopSimulation(""); stopErr != nil {
			t.Errorf("StopSimulation: %v", stopErr)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = d.Shutdown(ctx)
	})

	return authored, attachment, d
}

func packSession(id string) string { return "wiretest-" + id }

// pinClients adds pins to the pack's one attachment, as an operator fixing a
// tester to a port would.
func pinClients(t *testing.T, data []byte, pins []converter.AttachmentPin) []byte {
	t.Helper()
	var doc converter.Config
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("reading the generated pack: %v", err)
	}
	doc.Attachments[0].Pins = append(doc.Attachments[0].Pins, pins...)
	pinned, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatalf("writing the pinned pack: %v", err)
	}
	return pinned
}

func dialDevice(t *testing.T, authored *config.Config, name string) *gosnmp.GoSNMP {
	t.Helper()
	for index := range authored.Devices {
		device := &authored.Devices[index]
		if device.Name != name || len(device.IPAddresses) == 0 {
			continue
		}
		client := &gosnmp.GoSNMP{
			Target:    device.IPAddresses[0].String(),
			Port:      161,
			Community: device.SNMPConfig.Community,
			Version:   gosnmp.Version2c,
			Timeout:   3 * time.Second,
			Retries:   4,
		}
		if err := client.Connect(); err != nil {
			t.Fatalf("connecting to %s (%s): %v", name, client.Target, err)
		}
		t.Cleanup(func() { _ = client.Conn.Close() })

		return client
	}
	t.Fatalf("no device named %q with an address in the generated pack", name)

	return nil
}

// interfaceIndex resolves ifIndex by walking ifDescr, because the index is
// assigned by the agent and hard-coding one would pin a number rather than the
// interface a finding names.
func interfaceIndex(t *testing.T, client *gosnmp.GoSNMP, name string) string {
	t.Helper()
	rows, err := client.WalkAll(oidIfDescr)
	if err != nil {
		t.Fatalf("walking ifDescr on %s: %v", client.Target, err)
	}
	for _, row := range rows {
		octets, ok := row.Value.([]byte)
		if !ok || string(octets) != name {
			continue
		}

		return strings.TrimPrefix(row.Name, oidIfDescr+".")
	}
	t.Fatalf("no interface named %q on %s; the pack no longer generates it", name, client.Target)

	return ""
}

func counterAt(t *testing.T, client *gosnmp.GoSNMP, column, index string) uint64 {
	t.Helper()
	oid := fmt.Sprintf("%s.%s", column, index)
	result, err := client.Get([]string{oid})
	if err != nil {
		t.Fatalf("GET %s on %s: %v", oid, client.Target, err)
	}
	if len(result.Variables) == 0 {
		t.Fatalf("GET %s returned no varbind", oid)
	}

	return gosnmp.ToBigInt(result.Variables[0].Value).Uint64()
}

// Saturation is a rate, not a count. The hospital's imaging uplinks are meant
// to read above the line where Link-Live raises an interface warning, and the
// rest of the same switch is meant to stay under it — a map that is amber
// everywhere teaches an engineer as little as one that is green everywhere.
func TestHospitalSaturationReadsAboveTheWarningLine(t *testing.T) {
	const (
		warningPercent = 80.0
		sampleWindow   = 2 * time.Second
		saturated      = "HundredGigabitEthernet1/0/49"
	)

	authored, _ := startPack(t, "hospital")
	client := dialDevice(t, authored, "MED-ACC-SW02")
	// Discovered rather than named: both of this switch's uplinks carry the
	// finding, so the comparison port has to be whatever else the pack
	// generated, and hard-coding one only pins a name that can move.
	healthy := anyOtherPhysicalInterface(t, client, saturated)

	hot := utilizationPercent(t, client, saturated, sampleWindow)
	if hot < warningPercent {
		t.Errorf("%s utilization = %.1f%%, want at least %.0f%%: the authored finding is invisible",
			saturated, hot, warningPercent)
	}
	// An interface cannot carry more than its own line rate, and asserting only
	// a floor passes on nonsense: this read 158.0% until the generated band was
	// authored away from under the saturation fault, because the runtime adds a
	// fault's rate to whatever the interface already carries.
	if hot > 100 {
		t.Errorf("%s utilization = %.1f%%, which no interface can report", saturated, hot)
	}

	calm := utilizationPercent(t, client, healthy, sampleWindow)
	if calm >= warningPercent {
		t.Errorf("%s utilization = %.1f%%, want below %.0f%%: an amber map everywhere hides the finding",
			healthy, calm, warningPercent)
	}
	t.Logf("MED-ACC-SW02: %s at %.1f%%, %s at %.1f%%", saturated, hot, healthy, calm)
}

// utilizationPercent derives the inbound rate the way a collector does, from
// two octet samples and the interface's reported speed.
func utilizationPercent(
	t *testing.T, client *gosnmp.GoSNMP, name string, window time.Duration,
) float64 {
	t.Helper()
	index := interfaceIndex(t, client, name)
	speedMbps := counterAt(t, client, oidIfHighSpeed, index)
	if speedMbps == 0 {
		t.Fatalf("%s reports ifHighSpeed 0; a rate cannot be derived", name)
	}

	first := counterAt(t, client, oidIfHCInOcts, index)
	start := time.Now()
	time.Sleep(window)
	second := counterAt(t, client, oidIfHCInOcts, index)
	elapsed := time.Since(start).Seconds()

	return float64(second-first) * 8 / elapsed / (float64(speedMbps) * 1_000_000) * 100
}

// anyOtherPhysicalInterface returns a generated interface that is neither the
// one under test nor a VLAN pseudo-interface, so the healthy comparison is made
// against a real port.
func anyOtherPhysicalInterface(t *testing.T, client *gosnmp.GoSNMP, exclude string) string {
	t.Helper()
	rows, err := client.WalkAll(oidIfDescr)
	if err != nil {
		t.Fatalf("walking ifDescr on %s: %v", client.Target, err)
	}
	for _, row := range rows {
		octets, ok := row.Value.([]byte)
		if !ok {
			continue
		}
		name := string(octets)
		// 1/0/50 is this switch's other uplink and carries the finding too.
		if name == exclude || strings.HasPrefix(name, "Vlan") ||
			strings.HasSuffix(name, "1/0/50") {
			continue
		}

		return name
	}
	t.Fatalf("%s generated no interface to compare against", client.Target)

	return ""
}
