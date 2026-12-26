package protocols

import (
	"bytes"
	"encoding/binary"
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/flows"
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
func flowPackets(datagrams []flows.Datagram) map[uint32]uint64 {
	const header, ipv4Set, record = 20, 256, 47
	order := binary.BigEndian
	packets := make(map[uint32]uint64)
	for _, datagram := range datagrams {
		for body := datagram.Data[header:]; len(body) > 0; {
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
func (d *exportingDevice) interval(stack *Stack) []flows.Datagram {
	return d.intervalAmong(stack, 1)
}

// intervalAmong is interval for a device that shares the limit with others.
func (d *exportingDevice) intervalAmong(stack *Stack, sharing int) []flows.Datagram {
	time.Sleep(flowInterval)
	stack.collectFlows(d, time.Now(), sharing)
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
		stack.collectFlows(exporting, time.Now(), 1)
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
		stack.collectFlows(exporting, time.Now(), 1)
		exporting.interval(stack)
		sequence := func(datagram []byte) uint32 { return binary.BigEndian.Uint32(datagram[12:]) }
		if again := exporting.interval(stack); sequence(again[0].Data) == 0 {
			t.Fatal("the second interval starts at 0")
		}

		exporting.waiting = []flows.Datagram{{Data: []byte{1}}}
		time.Sleep(flowInterval / 2)
		if _, err := stack.deviceStates[device].ExecuteDeviceAction(devicestate.ActionReboot, "reboot"); err != nil {
			t.Fatal(err)
		}
		stack.collectFlows(exporting, time.Now(), 1)
		if len(exporting.waiting) != 0 {
			t.Error("what waited before the reboot is still sent")
		}
		before := stack.snmpAgents[device].telemetry.InterfaceTraffic("Gi0/1").InUnicast
		time.Sleep(flowInterval / 2)
		stack.collectFlows(exporting, time.Now(), 1)
		first := exporting.waiting[0].Data
		since := stack.snmpAgents[device].telemetry.InterfaceTraffic("Gi0/1").InUnicast - before
		if got := flowPackets(exporting.waiting)[1]; got != since || since == 0 {
			t.Errorf("flows carry %d packets, IF-MIB counted %d since the reboot", got, since)
		}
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

// A counter that starts again must not become a flow of 2^64 packets.
func TestACounterThatFellStartsFromWhereItIs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stack, device, _ := flowTestStack(exportTo(flowCollector))
		exporting := stack.flowExporter.devices[0]
		stack.collectFlows(exporting, time.Now(), 1)
		for index := range exporting.ports {
			exporting.ports[index].last = snmp.InterfaceTraffic{
				InOctets: 1 << 62, InPackets: 1 << 62, InUnicast: 1 << 62, OutOctets: 1 << 62,
			}
		}
		if got := flowPackets(exporting.interval(stack)); len(got) != 0 {
			t.Errorf("the interval of the fall reports %v", got)
		}
		before := stack.snmpAgents[device].telemetry.InterfaceTraffic("Gi0/1").InUnicast
		got := flowPackets(exporting.interval(stack))[1]
		if want := stack.snmpAgents[device].telemetry.InterfaceTraffic("Gi0/1").InUnicast - before; got != want {
			t.Errorf("the next interval reports %d packets, IF-MIB counted %d", got, want)
		}
	})
}

func TestTheSimulationSharesTheFlowLimit(t *testing.T) {
	logs := recordLogs(t)
	synctest.Test(t, func(t *testing.T) {
		stack, _, _ := flowTestStack(exportTo(flowCollector))
		exporter := stack.flowExporter
		exporter.devices[0].device.FlowExportConfig.FlowsPerSecond = config.MaxFlowsPerSecond
		for sharing, want := range map[int]int{1: 60000, 4: 15000, 1000: 60} {
			exporter.devices[0].since = time.Time{}
			stack.collectFlows(exporter.devices[0], time.Now(), sharing)
			total := 0
			for _, datagram := range exporter.devices[0].intervalAmong(stack, sharing) {
				total += datagram.Flows
			}
			if total > want || total < want/4 {
				t.Errorf("one of %d devices exports %d flows a minute, want up to %d", sharing, total, want)
			}
		}

		// So many devices that each may export a single flow for its two ports.
		one := exporter.devices[0]
		one.since = time.Time{}
		exporter.devices = slices.Repeat([]*exportingDevice{one}, 60000)
		exporter.announced = true
		for range 3 {
			exporter.due(time.Now())
			time.Sleep(flowInterval)
		}
	})
	if reports := strings.Count(logs.String(), "quietest interfaces are left out"); reports != 1 {
		t.Errorf("the interfaces left out were reported %d times, want once", reports)
	}
}

// Every device's interval ends in the same second.
func TestManyDevicesDoNotSendAtOnce(t *testing.T) {
	stack, _, _ := flowTestStack(nil)
	exporter, now := stack.flowExporter, time.Now()
	const devices, each = 300, 28
	for range devices {
		exporter.devices = append(exporter.devices, &exportingDevice{
			device: &config.Device{FlowExportConfig: exportTo(flowCollector)}, since: now,
			waiting: []flows.Datagram{{Flows: each}},
		})
	}
	total := 0
	for second := 1; total < devices*each; second++ {
		total += len(exporter.due(now)) * each
		if total >= second*config.MaxFlowsPerSecond+each {
			t.Fatalf("%d flows within %d seconds", total, second)
		}
		if second > 60 {
			t.Fatalf("only %d of %d flows sent", total, devices*each)
		}
	}
}

// Every other tick gets lost, for half an hour at the limit.
func TestLostTicksDoNotPileUpFlows(t *testing.T) {
	logs := recordLogs(t)
	exporter := newFlowExporter(&Stack{sampleExporter: &sampleExporter{}}, nil)
	const each = 25
	minute := slices.Repeat([]flows.Datagram{{Flows: each}}, config.MaxFlowsPerSecond*60/each)
	exporting := &exportingDevice{device: &config.Device{FlowExportConfig: exportTo(flowCollector)}}
	exporter.devices = []*exportingDevice{exporting}
	now := time.Now()
	sent := 0
	for range 30 {
		exporting.queue(minute)
		exporting.since = now
		for range 30 {
			now = now.Add(2 * flowTick)
			sent += len(exporter.due(now))
		}
		if len(exporting.waiting) > 2*len(minute) {
			t.Fatalf("%d datagrams wait, more than two intervals of %d", len(exporting.waiting), len(minute))
		}
	}
	total := sent + len(exporting.waiting) + exporting.dropped/each
	if total != 30*len(minute) || exporting.dropped == 0 {
		t.Errorf("%d datagrams sent, waiting or dropped, want %d", total, 30*len(minute))
	}
	if reports := strings.Count(logs.String(), "its oldest flows are dropped"); reports != 1 {
		t.Errorf("reported %d times, want once", reports)
	}
}

func TestTheLogSaysWhereFlowsGo(t *testing.T) {
	logs := recordLogs(t)
	stack, _, _ := flowTestStack(exportTo(flowCollector, "192.0.2.51:4739"))
	announced := func() int {
		return strings.Count(logs.String(), "device=edge-1 collectors=\"["+flowCollector+" 192.0.2.51:4739]\"")
	}
	stack.flowExporter.due(time.Now())
	stack.flowExporter.due(time.Now())
	if announced() != 1 {
		t.Fatalf("announced %d times, want once:\n%s", announced(), logs)
	}
	stack.flowExporter.Reset()
	device := flowTestDevice("edge-1", 1, "")
	device.FlowExportConfig = exportTo(flowCollector, "192.0.2.51:4739")
	stack.flowExporter.Register(&device, 0)
	stack.flowExporter.due(time.Now())
	if announced() != 2 {
		t.Errorf("announced %d times, want again after a reload", announced())
	}
}

func TestAPortKeepsNoMoreHostsThanItsLimit(t *testing.T) {
	cfg := &config.Config{Devices: []config.Device{
		flowTestDevice("edge-1", 1, "edge-2"), flowTestDevice("edge-2", 2, "edge-1"),
	}}
	cfg.Devices[0].FlowExportConfig = exportTo(flowCollector)
	for host := range 2 * maxHostsPerPort {
		address := net.IPv4(10, 0, byte(host>>8), byte(host))
		cfg.Devices[1].IPAddresses = append(cfg.Devices[1].IPAddresses, address, address)
	}
	stack := newStack(quietTransport{}, cfg, logging.NewDebugConfig(0))
	exporting := stack.flowExporter.devices[0]
	stack.collectFlows(exporting, time.Now(), 1)
	hosts := exporting.ports[0].hosts
	unique := make(map[netip.Addr]bool)
	for _, host := range hosts {
		unique[host] = true
	}
	if len(hosts) != maxHostsPerPort || len(unique) != maxHostsPerPort {
		t.Errorf("%d hosts, %d of them different, want %d", len(hosts), len(unique), maxHostsPerPort)
	}
}

// Silent collectors fill the queue for unresolved neighbors with flows, and a
// trap to another silent receiver still finds room.
func TestFlowsLeaveTheRoomOfTraps(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stack, device, _ := flowTestStack(nil)
		notifications := stack.notifications.sender.(*stackDatagramSender)
		flowSender := flowDatagramSender{notifications}
		receiver := func(host int) string { return "192.0.2." + strconv.Itoa(host) + ":2055" }
		fill := func(sender datagramSender, first int) error {
			for index := range maxPendingNeighborTotal {
				host := first + index/maxPendingNeighborDatagrams
				if err := sender.Send(device, 0, receiver(host), flowSourcePort, []byte{1}); err != nil {
					return err
				}
			}
			return nil
		}
		if err := fill(flowSender, 100); err != nil {
			t.Fatal(err)
		}
		if err := flowSender.Send(device, 0, receiver(150), flowSourcePort, []byte{1}); err == nil {
			t.Error("flows have no limit")
		}
		// The same four receivers: their flows take none of the traps' room.
		if err := fill(notifications, 100); err != nil {
			t.Errorf("a trap found no room: %v", err)
		}
		if err := notifications.Send(device, 0, receiver(150), flowSourcePort, []byte{1}); err == nil {
			t.Error("traps have no limit")
		}
		stack.Stop()
	})
}

func TestASilentReceiverIsReportedUntilItAnswers(t *testing.T) {
	logs := recordLogs(t)
	synctest.Test(t, func(t *testing.T) {
		stack, device, _ := flowTestStack(nil)
		sender := stack.notifications.sender.(*stackDatagramSender)
		attempt := func(want int, when string) {
			t.Helper()
			if err := sender.Send(device, 0, flowCollector, flowSourcePort, []byte{1}); err != nil {
				t.Fatal(err)
			}
			time.Sleep((notificationNeighborRetries + 1) * notificationNeighborRetry)
			synctest.Wait()
			if got := strings.Count(logs.String(), "neighbor resolution timed out"); got != want {
				t.Errorf("%s: %d reports, want %d", when, got, want)
			}
		}
		attempt(1, "the first time")
		attempt(1, "again")
		sender.observeNeighbor(0, netip.MustParseAddr("192.0.2.50"), net.HardwareAddr{2, 0, 0, 0, 0, 50})
		time.Sleep(notificationNeighborTTL + time.Second)
		attempt(2, "after it had answered")
		stack.Stop()
	})
}

func TestAnIntervalIsSpreadOverTheNext(t *testing.T) {
	start := time.Now()
	exporting := &exportingDevice{since: start, waiting: make([]flows.Datagram, 150)}
	credit := 1
	for second := range 60 {
		taken := len(exporting.next(start.Add(time.Duration(second)*flowTick), &credit))
		if taken < 2 || taken > 3 {
			t.Fatalf("second %d sends %d of 150 datagrams", second, taken)
		}
	}
	if len(exporting.waiting) != 0 {
		t.Errorf("%d datagrams left after the interval", len(exporting.waiting))
	}
}
