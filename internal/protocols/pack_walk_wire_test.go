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
// reads the recording's own objects under the pack's identity: what a tester
// polling the firewall, hypervisor host or rack PDU of a started pack sees.
func TestPackWalkBackedDevicesAnswerABulkWalkAsThemselves(t *testing.T) {
	root := t.TempDir()
	t.Setenv("NIAC_LIBRARY_ROOT", root)
	if _, err := library.Open(root); err != nil {
		t.Fatal(err)
	}
	var hospital scenario.Pack
	for _, pack := range scenario.Packs() {
		if pack.ID == "hospital" {
			hospital = pack
		}
	}
	generated, err := scenario.Generate(hospital.Request)
	if err != nil {
		t.Fatal(err)
	}
	stack := protocols.NewStack(nil, generated.Config, logging.NewDebugConfig(0))

	walked := map[string]bool{}
	for i := range generated.Config.Devices {
		device := &generated.Config.Devices[i]
		walk := device.SNMPConfig.WalkFile
		if walk == "" || walked[walk] {
			continue
		}
		walked[walk] = true
		t.Run(device.Name, func(t *testing.T) {
			served := bulkWalk(t, stack, device)
			want, contentErr := packwalks.Content(filepath.Base(walk))
			if contentErr != nil {
				t.Fatal(contentErr)
			}
			assertServesTheRecording(t, served, string(want))
			assertAnswersAsItself(t, served, device)
			t.Logf("%s: %d objects from %s", device.Name, len(served), walk)
		})
	}
	if len(walked) != len(packwalks.Names()) {
		t.Errorf("hospital replays %d of the %d shipped walks", len(walked), len(packwalks.Names()))
	}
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
