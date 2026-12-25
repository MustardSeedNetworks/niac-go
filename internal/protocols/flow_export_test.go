package protocols

import (
	"bytes"
	"encoding/binary"
	"errors"
	"log/slog"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
)

const flowCollector = "192.0.2.50:2055"

// quietTransport is a network on which nothing happens.
type quietTransport struct{}

func (quietTransport) ReadPacket([]byte) ([]byte, error) {
	time.Sleep(time.Second)
	return nil, nil
}
func (quietTransport) SendPacket([]byte) error { return nil }
func (quietTransport) SetFilter(string) error  { return nil }
func (quietTransport) Filter() string          { return "" }

func flowTestDevice(name string, host byte, peer string) config.Device {
	return config.Device{
		Name: name, Type: "switch", MACAddress: net.HardwareAddr{2, 0, 0, 0, 0, host},
		IPAddresses: []net.IP{net.IPv4(192, 0, 2, host)},
		SNMPConfig:  config.SNMPConfig{Community: "public"},
		Interfaces: []config.Interface{{
			Name: "Gi0/1", Speed: 1000, AdminStatus: "up", OperStatus: "up", InUtilization: 30, OutUtilization: 20,
		}, {
			Name: "Gi0/2", Speed: 1000, AdminStatus: "up", OperStatus: "up", InUtilization: 10, OutUtilization: 25,
		}},
		TrunkPorts: []config.TrunkPort{{Interface: "Gi0/1", RemoteDevice: peer, RemoteInterface: "Gi0/1"}},
	}
}

// flowTestStack has two switches cabled to each other; the first exports.
func flowTestStack(export *config.FlowExportConfig) (*Stack, *config.Device, *recordingDatagramSender) {
	cfg := &config.Config{Devices: []config.Device{
		flowTestDevice("edge-1", 1, "edge-2"), flowTestDevice("edge-2", 2, "edge-1"),
	}}
	cfg.Devices[0].FlowExportConfig = export
	stack := newStack(quietTransport{}, cfg, logging.NewDebugConfig(0))
	sender := &recordingDatagramSender{}
	stack.flowExporter.sender = sender
	return stack, &cfg.Devices[0], sender
}

func exportTo(collectors ...string) *config.FlowExportConfig {
	return &config.FlowExportConfig{Enabled: true, Collectors: collectors}
}

func (s *recordingDatagramSender) take() []recordedDatagram {
	s.mu.Lock()
	defer s.mu.Unlock()
	taken := s.datagrams
	s.datagrams = nil
	return taken
}

// flowPackets adds up the packets of the IPv4 flows in NetFlow v9 datagrams,
// by input interface.
func flowPackets(datagrams [][]byte) map[uint32]uint64 {
	const header, ipv4Set, record = 20, 256, 47
	order := binary.BigEndian
	packets := make(map[uint32]uint64)
	for _, datagram := range datagrams {
		for body := datagram[header:]; len(body) > 0; {
			length := int(order.Uint16(body[2:]))
			set := body[4:length]
			if order.Uint16(body) == ipv4Set {
				for ; len(set) >= record; set = set[record:] {
					packets[order.Uint32(set[8:])] += order.Uint64(set[16:])
				}
			}
			body = body[length:]
		}
	}
	return packets
}

// interval lets one interval pass and returns the datagrams it gave.
func (d *exportingDevice) interval(stack *Stack) [][]byte {
	time.Sleep(flowInterval)
	stack.collectFlows(d, time.Now(), flowsPerSecond(d.device))
	taken := d.waiting
	d.waiting = nil
	return taken
}

// A collector has to add up to what a poller of IF-MIB saw, through a phase,
// its end and a dead link.
func TestExportedFlowsMatchTheInterfaceCounters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stack, device, _ := flowTestStack(exportTo(flowCollector))
		exporting := stack.flowExporter.devices[0]
		stack.collectFlows(exporting, time.Now(), 10)
		telemetry := stack.snmpAgents[device].telemetry
		ports := map[uint32]string{1: "Gi0/1", 2: "Gi0/2"}
		for _, step := range []struct {
			name  string
			fault devicestate.FaultType
			value int
			quiet bool
		}{
			{"baseline", devicestate.FaultUtilization, 0, false},
			{"a busy phase", devicestate.FaultUtilization, 90, false},
			{"its end", devicestate.FaultUtilization, 0, false},
			{"a dead link", devicestate.FaultLinkDown, 1, true},
		} {
			if err := stack.SetInterfaceFault("192.0.2.1", "Gi0/2", step.fault, step.value); err != nil {
				t.Fatal(err)
			}
			before := make(map[uint32]snmp.InterfaceTraffic)
			for index, name := range ports {
				before[index] = telemetry.InterfaceTraffic(name)
			}
			got := flowPackets(exporting.interval(stack))
			for index, name := range ports {
				want := telemetry.InterfaceTraffic(name).InUnicast - before[index].InUnicast
				if got[index] != want || (want == 0) != (step.quiet && index == 2) {
					t.Errorf("%s, %s: flows carry %d packets, IF-MIB counted %d", step.name, name, got[index], want)
				}
			}
		}
	})
}

func TestFlowsAreOffUntilTheyAreTurnedOn(t *testing.T) {
	for name, export := range map[string]*config.FlowExportConfig{
		"not set": nil,
		"off":     {Collectors: []string{flowCollector}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				stack, _, sender := flowTestStack(export)
				if err := stack.Start(); err != nil {
					t.Fatal(err)
				}
				time.Sleep(5 * flowInterval)
				if failure := stack.WorkerFailure(); failure != "" {
					t.Fatal(failure)
				}
				stack.Stop()
				if sent := sender.take(); len(sent) != 0 {
					t.Errorf("sent %d datagrams", len(sent))
				}
			})
		})
	}
}

func TestFlowsGoOnlyToTheirCollectorsAndEndWithTheSimulation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		collectors := []string{flowCollector, "192.0.2.51:4739"}
		stack, device, sender := flowTestStack(exportTo(collectors...))
		if err := stack.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(flowInterval + 5*flowTick)
		synctest.Wait()
		sent := sender.take()
		counts := make(map[string]int)
		for _, datagram := range sent {
			if datagram.device != device {
				t.Fatalf("%s sent flows without the setting", datagram.device.Name)
			}
			counts[datagram.address]++
		}
		if len(counts) != 2 || counts[collectors[0]] == 0 || counts[collectors[0]] != counts[collectors[1]] {
			t.Errorf("datagrams by collector: %v", counts)
		}
		if len(stack.flowExporter.devices[0].waiting) == 0 {
			t.Error("nothing was left to send, so stopping proves nothing")
		}

		stack.Stop()
		sender.take()
		time.Sleep(5 * flowInterval)
		if late := sender.take(); len(late) != 0 {
			t.Errorf("%d datagrams after the simulation stopped", len(late))
		}
	})
}

func TestAReloadTakesTheNewSetting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stack, _, sender := flowTestStack(exportTo(flowCollector))
		if err := stack.Start(); err != nil {
			t.Fatal(err)
		}
		defer stack.Stop()
		time.Sleep(flowInterval + 5*flowTick)
		if len(sender.take()) == 0 {
			t.Fatal("no flows before the reload")
		}
		if err := stack.ReloadConfig(&config.Config{
			Devices: []config.Device{flowTestDevice("edge-1", 1, "")},
		}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(flowTick)
		sender.take()
		time.Sleep(5 * flowInterval)
		if failure := stack.WorkerFailure(); failure != "" {
			t.Fatal(failure)
		}
		if sent := sender.take(); len(sent) != 0 {
			t.Errorf("%d datagrams after the setting was removed", len(sent))
		}
	})
}

func TestARebootedDeviceNumbersFromTheStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stack, device, _ := flowTestStack(exportTo(flowCollector))
		exporting := stack.flowExporter.devices[0]
		stack.collectFlows(exporting, time.Now(), 10)
		exporting.interval(stack)
		sequence := func(datagram []byte) uint32 { return binary.BigEndian.Uint32(datagram[12:]) }
		if again := exporting.interval(stack); sequence(again[0]) == 0 {
			t.Fatal("the second interval starts at 0")
		}

		exporting.waiting = [][]byte{{1}}
		time.Sleep(flowInterval / 2)
		if _, err := stack.deviceStates[device].ExecuteDeviceAction(devicestate.ActionReboot, "reboot"); err != nil {
			t.Fatal(err)
		}
		stack.collectFlows(exporting, time.Now(), 10)
		if len(exporting.waiting) != 0 {
			t.Error("what waited before the reboot is still sent")
		}
		time.Sleep(flowInterval / 2)
		stack.collectFlows(exporting, time.Now(), 10)
		first := exporting.waiting[0]
		uptime := time.Duration(binary.BigEndian.Uint32(first[4:])) * time.Millisecond
		if sequence(first) != 0 || uptime != flowInterval/2 {
			t.Errorf("after the reboot: sequence %d, uptime %s", sequence(first), uptime)
		}
	})
}

// failingSender is a network without a way to any collector.
type failingSender struct{ tried int }

func (s *failingSender) Send(*config.Device, int, string, uint16, []byte) error {
	s.tried++
	return errors.New("no route")
}

func recordLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logs
}

func TestACollectorOutOfReachIsReportedOnce(t *testing.T) {
	logs := recordLogs(t)
	stack, device, recorder := flowTestStack(exportTo(flowCollector))
	exporter := stack.flowExporter
	failing := &failingSender{}
	datagrams := []flowDatagram{
		{device: device, collectors: []string{flowCollector}}, {device: device, collectors: []string{flowCollector}},
	}
	reports := func() int { return strings.Count(logs.String(), "flows cannot be sent to a collector") }

	exporter.sender = failing
	exporter.send(t.Context(), datagrams)
	exporter.send(t.Context(), datagrams)
	if failing.tried != 4 || reports() != 1 {
		t.Fatalf("%d tries gave %d reports, want one", failing.tried, reports())
	}
	exporter.sender = recorder
	exporter.send(t.Context(), datagrams)
	exporter.sender = failing
	exporter.send(t.Context(), datagrams)
	if reports() != 2 {
		t.Errorf("%d reports, want a second one after it had worked again", reports())
	}
}

func TestTheSimulationSharesTheFlowLimit(t *testing.T) {
	logs := recordLogs(t)
	cfg := &config.Config{Devices: make([]config.Device, 0, 4)}
	for host := range byte(4) {
		device := flowTestDevice("edge-"+string('a'+rune(host)), host+1, "")
		device.FlowExportConfig = exportTo(flowCollector)
		device.FlowExportConfig.FlowsPerSecond = 500
		cfg.Devices = append(cfg.Devices, device)
	}
	stack := NewStack(nil, cfg, logging.NewDebugConfig(0))
	now := time.Now()
	stack.flowExporter.due(now)
	stack.flowExporter.due(now.Add(flowTick))
	if share := stack.flowExporter.share(&cfg.Devices[0]); share != 250 {
		t.Errorf("each device may send %d flows a second, want 250", share)
	}
	if reports := strings.Count(logs.String(), "flow export is limited"); reports != 1 {
		t.Errorf("the limit was reported %d times, want once", reports)
	}
}

func TestAnIntervalIsSpreadOverTheNext(t *testing.T) {
	start := time.Now()
	exporting := &exportingDevice{since: start, waiting: make([][]byte, 150)}
	for second := range 60 {
		taken := len(exporting.next(start.Add(time.Duration(second) * flowTick)))
		if taken < 2 || taken > 3 {
			t.Fatalf("second %d sends %d of 150 datagrams", second, taken)
		}
	}
	if len(exporting.waiting) != 0 {
		t.Errorf("%d datagrams left after the interval", len(exporting.waiting))
	}
}
