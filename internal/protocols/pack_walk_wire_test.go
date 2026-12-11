package protocols_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/packwalks"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

// A manager bulk-walking a pack's walk-backed devices through the running stack
// reads the recording's own objects under the pack's identity, and nothing
// the same device answers without its walk goes missing: what a tester
// polling a walk-backed device of a started pack sees. Each shipped walk is
// checked once, on the first pack device that replays it.
func TestPackWalkBackedDevicesAnswerABulkWalkAsThemselves(t *testing.T) {
	root := t.TempDir()
	t.Setenv("NIAC_LIBRARY_ROOT", root)
	if _, err := library.Open(root); err != nil {
		t.Fatal(err)
	}
	walked := map[string]bool{}
	for _, pack := range scenario.Packs() {
		generated, err := scenario.Generate(pack.Request)
		if err != nil {
			t.Fatal(err)
		}
		devices := firstDevicePerWalk(generated.Config, walked)
		if len(devices) == 0 {
			continue
		}
		bare := withoutWalks(generated.Config)
		stack := protocols.NewStack(nil, generated.Config, logging.NewDebugConfig(0))
		bareStack := protocols.NewStack(nil, bare, logging.NewDebugConfig(0))
		for _, index := range devices {
			device := &generated.Config.Devices[index]
			walk := device.SNMPConfig.WalkFile
			t.Run(pack.ID+"/"+device.Name, func(t *testing.T) {
				served := bulkWalk(t, stack, device)
				want, contentErr := packwalks.Content(filepath.Base(walk))
				if contentErr != nil {
					t.Fatal(contentErr)
				}
				assertServesTheRecording(t, served, string(want))
				assertAnswersAsItself(t, served, device)
				assertKeepsWhatItAnswersWithoutTheWalk(t, served, bulkWalk(t, bareStack, &bare.Devices[index]))
				t.Logf("%s: %d objects from %s", device.Name, len(served), walk)
			})
		}
	}
	for _, name := range packwalks.Names() {
		if !walked[name] {
			t.Errorf("no pack replays %s", name)
		}
	}
}

// firstDevicePerWalk returns the index of the first device replaying each
// walk not yet in walked, and records those walks.
func firstDevicePerWalk(cfg *config.Config, walked map[string]bool) []int {
	var devices []int
	for i := range cfg.Devices {
		walk := filepath.Base(cfg.Devices[i].SNMPConfig.WalkFile)
		if cfg.Devices[i].SNMPConfig.WalkFile == "" || walked[walk] {
			continue
		}
		walked[walk] = true
		devices = append(devices, i)
	}
	return devices
}

// withoutWalks copies cfg with every device's walk removed: the device the
// pack would generate if it had no recording to replay.
func withoutWalks(cfg *config.Config) *config.Config {
	bare := *cfg
	bare.Devices = slices.Clone(cfg.Devices)
	for i := range bare.Devices {
		bare.Devices[i].SNMPConfig.WalkFile = ""
		bare.Devices[i].SNMPConfig.WalkFiles = nil
	}
	return &bare
}

// tableDepth is how far down an OID identifies a table or scalar group
// rather than a row: deep enough to tell ifTable from ifXTable, shallow
// enough that the walk's own row indexes do not count as a difference.
const tableDepth = 10

// assertKeepsWhatItAnswersWithoutTheWalk fails when a table or group the
// generated device answers is missing once its walk is loaded.
func assertKeepsWhatItAnswersWithoutTheWalk(t *testing.T, served, bare map[string]gosnmp.SnmpPDU) {
	t.Helper()
	have := map[string]bool{}
	for oid := range served {
		have[tablePrefix(oid)] = true
	}
	var lost []string
	for oid := range bare {
		if prefix := tablePrefix(oid); !have[prefix] && !slices.Contains(lost, prefix) {
			lost = append(lost, prefix)
		}
	}
	slices.Sort(lost)
	if len(lost) > 0 {
		t.Errorf("the walk loses %d table(s) the generated device answers: %v", len(lost), lost)
	}
}

func tablePrefix(oid string) string {
	parts := strings.Split(strings.TrimPrefix(oid, "."), ".")
	return strings.Join(parts[:min(tableDepth, len(parts))], ".")
}

// bulkWalk follows GETBULK from the root to the end of the MIB view, each
// response marshalled and decoded the way a net-snmp client would.
func bulkWalk(t *testing.T, stack *protocols.Stack, device *config.Device) map[string]gosnmp.SnmpPDU {
	t.Helper()
	agent := stack.SNMPAgent(device)
	if agent == nil {
		t.Fatalf("%s runs no SNMP agent", device.Name)
	}
	served := map[string]gosnmp.SnmpPDU{}
	for current := ".1"; ; {
		vars := getBulk(t, agent, current)
		if len(vars) == 0 {
			return served
		}
		for _, v := range vars {
			if v.Type == gosnmp.EndOfMibView || v.Type == gosnmp.NoSuchObject {
				return served
			}
			served[v.Name] = v
			current = v.Name
		}
	}
}

// getBulk answers one GETBULK and decodes the response off the wire encoding.
func getBulk(t *testing.T, agent *snmp.Agent, from string) []gosnmp.SnmpPDU {
	t.Helper()
	const maxRepetitions = 25
	response := &gosnmp.SnmpPacket{
		Version: gosnmp.Version2c, Community: "public", PDUType: gosnmp.GetResponse, RequestID: 1,
		Variables: agent.ProcessPDU(gosnmp.GetBulkRequest, []gosnmp.SnmpPDU{{Name: from}}, 0, maxRepetitions),
	}
	raw, err := response.MarshalMsg()
	if err != nil {
		t.Fatalf("marshal GETBULK %s: %v", from, err)
	}
	client := gosnmp.GoSNMP{Version: gosnmp.Version2c, Community: "public", MaxOids: gosnmp.MaxOids}
	decoded, err := client.SnmpDecodePacket(raw)
	if err != nil {
		t.Fatalf("decode GETBULK %s: %v", from, err)
	}
	return decoded.Variables
}

func assertServesTheRecording(t *testing.T, served map[string]gosnmp.SnmpPDU, walk string) {
	t.Helper()
	missing := 0
	recorded := 0
	for line := range strings.Lines(walk) {
		oid, _, found := strings.Cut(line, " = ")
		if !found || strings.HasPrefix(oid, "#") {
			continue
		}
		recorded++
		if _, ok := served[oid]; !ok {
			missing++
		}
	}
	if recorded == 0 || missing > 0 {
		t.Errorf("%d of the recording's %d objects are not served", missing, recorded)
	}
}

func assertAnswersAsItself(t *testing.T, served map[string]gosnmp.SnmpPDU, device *config.Device) {
	t.Helper()
	text := func(oid string) string {
		value, _ := served[oid].Value.([]byte)
		return string(value)
	}
	for oid, want := range map[string]string{
		".1.3.6.1.2.1.1.1.0": device.SNMPConfig.SysDescr,
		".1.3.6.1.2.1.1.5.0": device.Name,
		".1.3.6.1.2.1.1.6.0": device.SNMPConfig.SysLocation,
	} {
		if got := text(oid); got != want {
			t.Errorf("%s = %q, want %q", oid, got, want)
		}
	}
	var descrs, authored []string
	for oid := range served {
		if strings.HasPrefix(oid, ".1.3.6.1.2.1.2.2.1.2.") {
			descrs = append(descrs, text(oid))
		}
	}
	for _, iface := range device.Interfaces {
		authored = append(authored, iface.Name)
	}
	slices.Sort(descrs)
	slices.Sort(authored)
	if !slices.Equal(descrs, authored) {
		t.Errorf("ifDescr = %v, want the authored interfaces %v", descrs, authored)
	}
}
