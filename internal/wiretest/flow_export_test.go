//go:build (linux || darwin) && integration

package wiretest_test

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

const (
	flowSourceAddress = "10.254.200.1"
	ipfixAddress      = "10.254.200.2"
	flowExportTime    = time.Minute
)

// The whole way: two simulated routers export to nfcapd at the other end of
// the wire, and nfdump has to see the load that SNMP reports.
func TestFlowsReachACollectorOnTheWire(t *testing.T) {
	requireWire(t)
	for _, tool := range []string{"nfcapd", "nfdump"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("NIAC_REQUIRE_NFDUMP") != "" {
				t.Fatal(err)
			}
			t.Skip(err)
		}
	}
	netflow, ipfix := startNfcapd(t, "2055"), startNfcapd(t, "4739")
	startFlowSimulation(t)

	before := map[string]map[int]uint64{}
	started := time.Now()
	for _, address := range []string{flowSourceAddress, ipfixAddress} {
		before[address] = unicastCounters(t, address)
	}
	// One interval, and the few seconds in which its datagrams go out.
	time.Sleep(flowExportTime + 10*time.Second)
	for address, collector := range map[string]func() string{flowSourceAddress: netflow, ipfixAddress: ipfix} {
		after, seconds := unicastCounters(t, address), time.Since(started).Seconds()
		got := nfdumpPackets(t, collector(), address)
		for index, first := range before[address] {
			rate := float64(after[index]-first) / seconds
			exported := float64(got[index]) / flowExportTime.Seconds()
			delete(got, index)
			if rate < 1000 {
				continue // the management interface: this test's own requests
			}
			t.Logf("%s interface %d: nfdump %.0f packets a second, SNMP %.0f, difference %+.2f%%",
				address, index, exported, rate, (exported/rate-1)*100)
			if math.Abs(exported-rate) > rate/20 {
				t.Errorf("%s interface %d: flows carry %.0f packets a second, SNMP counts %.0f",
					address, index, exported, rate)
			}
		}
		if len(before[address]) < 2 || len(got) != 0 {
			t.Errorf("%s: SNMP counts %v; flows on other interfaces: %v", address, before[address], got)
		}
	}
}

func startFlowSimulation(t *testing.T) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "flow-export.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("NIAC_CONFIGS_DIR", t.TempDir())
	d, err := daemon.NewDaemon(daemon.Config{
		StoragePath: "disabled",
		AttachmentPolicies: []fabric.PhysicalAttachmentPolicy{{
			Interface: simIface, Mode: fabric.ModeAccess, AccessVLAN: accessVLAN,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { shutdownSyslogDaemon(t, d) })
	if err = d.StartSimulation(api.SimulationRequest{
		SessionID: "wiretest-flows", Interface: simIface, Attachment: "tester",
		AttachmentMode: fabric.ModeAccess, AccessVLAN: accessVLAN, ConfigData: string(data),
	}); err != nil {
		t.Fatal(err)
	}
}

// startNfcapd returns the function that ends the collector and names its file.
func startNfcapd(t *testing.T, port string) func() string {
	t.Helper()
	directory := t.TempDir()
	collector := exec.CommandContext(t.Context(), "nfcapd", "-b", faultClientAddr, "-p", port, "-w", directory)
	if err := collector.Start(); err != nil {
		t.Fatal(err)
	}
	return func() string {
		_ = collector.Process.Signal(os.Interrupt)
		_ = collector.Wait()
		files, _ := filepath.Glob(filepath.Join(directory, "nfcapd.*"))
		if len(files) == 0 {
			t.Fatalf("nfcapd on port %s wrote nothing", port)
		}
		return directory
	}
}

// nfdumpPackets adds up the packets by input interface, and checks who sent
// them.
func nfdumpPackets(t *testing.T, directory, exporter string) map[int]uint64 {
	t.Helper()
	output, err := exec.CommandContext(t.Context(), "nfdump", "-R", directory, "-q", "-N",
		"-o", "fmt:%ra,%in,%pkt").Output()
	if err != nil {
		t.Fatalf("nfdump: %v", err)
	}
	packets := make(map[int]uint64)
	for line := range strings.Lines(string(output)) {
		fields := strings.Split(line, ",")
		if len(fields) != 3 || strings.TrimSpace(fields[0]) != exporter {
			t.Fatalf("unexpected flow %q, want one from %s", line, exporter)
		}
		index, indexErr := strconv.Atoi(strings.TrimSpace(fields[1]))
		count, countErr := strconv.ParseUint(strings.TrimSpace(fields[2]), 10, 64)
		if indexErr != nil || countErr != nil {
			t.Fatalf("unreadable flow %q", line)
		}
		packets[index] += count
	}
	return packets
}

func unicastCounters(t *testing.T, address string) map[int]uint64 {
	t.Helper()
	const ifHCInUcastPkts = ".1.3.6.1.2.1.31.1.1.1.7"
	client := &gosnmp.GoSNMP{
		Target: address, Port: 161, Community: "wire_public", Version: gosnmp.Version2c,
		Timeout: 2 * time.Second, Retries: 3,
	}
	if err := client.Connect(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Conn.Close() }()
	rows, err := client.WalkAll(ifHCInUcastPkts)
	if err != nil {
		t.Fatalf("walk %s: %v", address, err)
	}
	counters := make(map[int]uint64)
	for _, row := range rows {
		index, indexErr := strconv.Atoi(strings.TrimPrefix(row.Name, ifHCInUcastPkts+"."))
		if indexErr != nil {
			t.Fatal(indexErr)
		}
		counters[index] = gosnmp.ToBigInt(row.Value).Uint64()
	}
	return counters
}
