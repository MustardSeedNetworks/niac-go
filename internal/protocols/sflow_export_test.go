package protocols

import (
	"errors"
	"math"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/sflow"
)

const sflowCollector = "192.0.2.50:6343"

func sampleTo(collectors ...string) *config.FlowExportConfig {
	return &config.FlowExportConfig{Enabled: true, Collectors: collectors, Format: config.FlowFormatSFlow5}
}

func sflowTestStack(export *config.FlowExportConfig) (*Stack, *config.Device, *recordingDatagramSender) {
	stack, device, sender := flowTestStack(export)
	stack.sampleExporter.sender = sender
	return stack, device, sender
}

func decodeSFlow(t *testing.T, payload []byte) layers.SFlowDatagram {
	t.Helper()
	var datagram layers.SFlowDatagram
	if err := datagram.DecodeFromBytes(payload, gopacket.NilDecodeFeedback); err != nil {
		t.Fatal(err)
	}
	return datagram
}

// exportFor lets the exporter tick for a time and hands over what it sent at
// each tick, before the clock goes on.
func exportFor(
	t *testing.T, stack *Stack, sender *recordingDatagramSender, during time.Duration, take func(layers.SFlowDatagram),
) {
	t.Helper()
	for range int(during/sampleTick) + 1 {
		stack.sampleExporter.export(t.Context())
		for _, sent := range sender.take() {
			take(decodeSFlow(t, sent.payload))
		}
		time.Sleep(sampleTick)
	}
}

// polled reads an interface's rows the way a poller does.
func polled(t *testing.T, agent *snmp.Agent, index string) map[string]uint64 {
	t.Helper()
	rows := make(map[string]uint64)
	for name, column := range map[string]string{
		"type": "2.2.1.3", "discards in": "2.2.1.13", "errors in": "2.2.1.14", "unknown": "2.2.1.15",
		"discards out": "2.2.1.19", "errors out": "2.2.1.20", "admin": "2.2.1.7", "oper": "2.2.1.8",
		"megabits": "31.1.1.1.15", "promiscuous": "31.1.1.1.16",
		"octets in": "31.1.1.1.6", "unicast in": "31.1.1.1.7", "multicast in": "31.1.1.1.8", "broadcast in": "31.1.1.1.9",
		"octets out": "31.1.1.1.10", "unicast out": "31.1.1.1.11", "multicast out": "31.1.1.1.12", "broadcast out": "31.1.1.1.13",
	} {
		value, err := agent.HandleGet("1.3.6.1.2.1." + column + "." + index)
		if err != nil {
			rows[name] = math.MaxUint64
			if name == "promiscuous" {
				rows[name] = 0 // no counter, and unknown is zero
			}
			continue
		}
		rows[name] = gosnmp.ToBigInt(value.Value).Uint64()
	}
	return rows
}

func sampled(counters layers.SFlowGenericInterfaceCounters) map[string]uint64 {
	status := func(bit uint32) uint64 { return 2 - uint64(counters.IfStatus>>bit&1) }
	return map[string]uint64{
		"type": uint64(
			counters.IfType,
		),
		"discards in":   uint64(counters.IfInDiscards),
		"errors in":     uint64(counters.IfInErrors),
		"unknown":       uint64(counters.IfInUnknownProtos),
		"discards out":  uint64(counters.IfOutDiscards),
		"errors out":    uint64(counters.IfOutErrors),
		"admin":         status(0),
		"oper":          status(1),
		"megabits":      counters.IfSpeed / 1e6,
		"promiscuous":   uint64(counters.IfPromiscuousMode),
		"octets in":     counters.IfInOctets,
		"unicast in":    uint64(counters.IfInUcastPkts),
		"multicast in":  uint64(counters.IfInMulticastPkts),
		"broadcast in":  uint64(counters.IfInBroadcastPkts),
		"octets out":    counters.IfOutOctets,
		"unicast out":   uint64(counters.IfOutUcastPkts),
		"multicast out": uint64(counters.IfOutMulticastPkts),
		"broadcast out": uint64(counters.IfOutBroadcastPkts),
	}
}

func compareWithPolled(t *testing.T, counters layers.SFlowGenericInterfaceCounters, agent *snmp.Agent, index string) {
	t.Helper()
	got, want := sampled(counters), polled(t, agent, index)
	for name, value := range want {
		if name != "octets in" && name != "octets out" && name != "megabits" {
			value &= math.MaxUint32
		}
		if got[name] != value {
			t.Errorf("interface %s, %s: sFlow says %d, IF-MIB %d", index, name, got[name], value)
		}
	}
}

// Whatever SNMP answers at that moment is what the counter samples say: with
// load, with errors, with a dead link.
func TestCounterSamplesEqualIFMIB(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := &config.Config{
			Devices: []config.Device{flowTestDevice("edge-1", 1, "edge-2"), flowTestDevice("edge-2", 2, "edge-1")},
		}
		device := &cfg.Devices[0]
		device.FlowExportConfig = sampleTo(sflowCollector)
		// A port that only a cable mentions exports nothing, but it takes a number.
		device.TrunkPorts = append(device.TrunkPorts, config.TrunkPort{Interface: "Gi0/9"})
		stack := newStack(quietTransport{}, cfg, logging.NewDebugConfig(0))
		sender := &recordingDatagramSender{}
		stack.sampleExporter.sender = sender
		agent := stack.snmpAgents[device].baseAgent
		for _, fault := range []struct {
			kind  devicestate.FaultType
			value int
		}{{devicestate.FaultUtilization, 90}, {devicestate.FaultFCS, 50}, {devicestate.FaultLinkDown, 1}} {
			if err := stack.SetInterfaceFault("192.0.2.1", "Gi0/2", fault.kind, fault.value); err != nil {
				t.Fatal(err)
			}
			seen := map[string]int{}
			exportFor(t, stack, sender, sflow.CounterInterval, func(datagram layers.SFlowDatagram) {
				for _, sample := range datagram.CounterSamples {
					index := strconv.Itoa(int(sample.SourceIDIndex))
					compareWithPolled(t, sample.Records[0].(layers.SFlowGenericInterfaceCounters), agent, index)
					seen[index]++
				}
			})
			if len(seen) != len(stack.sampleExporter.devices[0].ports) || len(seen) < 2 {
				t.Errorf("%s: counters sent %v, want every interface", fault.kind, seen)
			}
		}
	})
}

func expectExpanded(t *testing.T, datagram layers.SFlowDatagram) {
	t.Helper()
	for _, sample := range datagram.FlowSamples {
		if sample.Format != layers.SFlowTypeExpandedFlowSample {
			t.Fatalf("flow sample format %d beside a high interface number", sample.Format)
		}
	}
	for _, sample := range datagram.CounterSamples {
		if sample.Format != layers.SFlowTypeExpandedCounterSample {
			t.Fatalf("counter sample format %d beside a high interface number", sample.Format)
		}
	}
}

// A walk's rows have a baseline, its own interface numbers and gaps.
func TestCounterSamplesEqualAWalk(t *testing.T) {
	const high = "436207616"
	walk := filepath.Join(t.TempDir(), "switch.walk")
	rows := []string{
		".1.3.6.1.2.1.1.3.0 = Timeticks: (100) 0:00:01.00", ".1.3.6.1.2.1.2.1.0 = INTEGER: 1",
		".1.3.6.1.2.1.2.2.1.2." + high + " = STRING: Gi0/1", ".1.3.6.1.2.1.2.2.1.3." + high + " = INTEGER: 6",
		".1.3.6.1.2.1.2.2.1.5." + high + " = Gauge32: 1000000000", ".1.3.6.1.2.1.2.2.1.7." + high + " = INTEGER: 1",
		".1.3.6.1.2.1.2.2.1.8." + high + " = INTEGER: 1", ".1.3.6.1.2.1.31.1.1.1.1." + high + " = STRING: Gi0/1",
		".1.3.6.1.2.1.31.1.1.1.6." + high + " = Counter64: 5000000000",
		".1.3.6.1.2.1.31.1.1.1.7." + high + " = Counter64: 77", ".1.3.6.1.2.1.31.1.1.1.15." + high + " = Gauge32: 1000",
	}
	if err := os.WriteFile(walk, []byte(strings.Join(rows, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		device := flowTestDevice("walked", 1, "")
		device.SNMPConfig.WalkFile = walk
		device.FlowExportConfig = sampleTo(sflowCollector)
		cfg := &config.Config{Devices: []config.Device{device}}
		stack := newStack(quietTransport{}, cfg, logging.NewDebugConfig(0))
		sender := &recordingDatagramSender{}
		stack.sampleExporter.sender = sender
		agent, counters := stack.snmpAgents[&cfg.Devices[0]].baseAgent, 0
		exportFor(t, stack, sender, sflow.CounterInterval, func(datagram layers.SFlowDatagram) {
			expectExpanded(t, datagram)
			for _, sample := range datagram.CounterSamples {
				if sample.SourceIDIndex == 436_207_616 {
					counters++
					compareWithPolled(t, sample.Records[0].(layers.SFlowGenericInterfaceCounters), agent, high)
				}
			}
		})
		if counters == 0 {
			t.Error("no counters of the walk's interface")
		}
	})
}

// What a collector works out from the samples is what IF-MIB counted, within
// the bound that internal/sflow derives.
func TestSampledPacketsEstimateIFMIB(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stack, device, sender := sflowTestStack(sampleTo(sflowCollector))
		telemetry := stack.snmpAgents[device].telemetry
		stack.sampleExporter.export(t.Context())
		before := telemetry.InterfaceTraffic("Gi0/1").InPackets
		samples, estimate := 0.0, 0.0
		for range 4 * 60 {
			time.Sleep(sampleTick)
			stack.sampleExporter.export(t.Context())
			for _, sent := range sender.take() {
				for _, sample := range decodeSFlow(t, sent.payload).FlowSamples {
					if sample.InputInterface == 1 {
						samples++
						estimate += float64(sample.SamplingRate)
					}
				}
			}
		}
		counted := float64(telemetry.InterfaceTraffic("Gi0/1").InPackets - before)
		if off := math.Abs(estimate/counted - 1); samples < 1000 || off > 4/math.Sqrt(3*samples) {
			t.Errorf("%.0f samples stand for %.0f packets, IF-MIB counted %.0f", samples, estimate, counted)
		}
	})
}

// scenarioDestination checks a sample's VLANs and sender and returns where the
// packet went.
func scenarioDestination(t *testing.T, sample layers.SFlowFlowSample) net.IP {
	t.Helper()
	packet := sample.Records[0].(layers.SFlowRawPacketFlowRecord).Header
	ethernet := packet.Layer(layers.LayerTypeEthernet).(*layers.Ethernet)
	ip := packet.Layer(layers.LayerTypeIPv4).(*layers.IPv4)
	vlans := sample.Records[1].(layers.SFlowExtendedSwitchFlowRecord)
	if vlans.IncomingVLAN != 20 || vlans.OutgoingVLAN != 0 {
		t.Fatalf(
			"VLANs %d and %d, want 20 and, for a port with two, unknown",
			vlans.IncomingVLAN,
			vlans.OutgoingVLAN,
		)
	}
	if ip.SrcIP.String() != "192.0.2.2" || ethernet.SrcMAC.String() != "02:00:00:00:00:02" {
		t.Fatalf("from %s %s, want the device behind the port", ip.SrcIP, ethernet.SrcMAC)
	}
	return ip.DstIP
}

// A collector maps hosts by their hardware addresses and VLANs, so a sample has
// those of the scenario.
func TestSamplesShowTheScenariosHostsAndVLANs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := &config.Config{Devices: []config.Device{
			flowTestDevice("edge-1", 1, "edge-2"), flowTestDevice("edge-2", 2, "edge-1"),
		}}
		cfg.Devices[0].FlowExportConfig = sampleTo(sflowCollector)
		cfg.Devices[0].Interfaces[0].VLANs = []int{20}
		cfg.Devices[0].Interfaces[1].VLANs = []int{30, 40}
		stack := newStack(quietTransport{}, cfg, logging.NewDebugConfig(0))
		sender := &recordingDatagramSender{}
		stack.sampleExporter.sender = sender
		neighbors, broadcasts := 0, 0
		exportFor(t, stack, sender, time.Minute, func(datagram layers.SFlowDatagram) {
			for _, sample := range datagram.FlowSamples {
				if sample.InputInterface != 1 {
					continue
				}
				to := scenarioDestination(t, sample)
				neighbors++
				if to.Equal(net.IPv4bcast) {
					broadcasts++
				}
			}
		})
		if neighbors < 1000 || broadcasts == 0 {
			t.Errorf("%d samples, %d of a broadcast", neighbors, broadcasts)
		}
	})
}

// Each device is exported once, and both kinds share the one limit.
func TestFlowsAndSamplesShareTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := &config.Config{Devices: []config.Device{
			flowTestDevice("edge-1", 1, "edge-2"), flowTestDevice("edge-2", 2, "edge-1"),
		}}
		cfg.Devices[0].FlowExportConfig = sampleTo(sflowCollector)
		cfg.Devices[0].FlowExportConfig.Sampling = 1
		cfg.Devices[1].FlowExportConfig = exportTo(flowCollector)
		cfg.Devices[1].FlowExportConfig.FlowsPerSecond = config.MaxFlowsPerSecond
		stack := newStack(quietTransport{}, cfg, logging.NewDebugConfig(0))
		sender := &recordingDatagramSender{}
		stack.sampleExporter.sender = sender
		if flows, samples := len(
			stack.flowExporter.devices,
		), len(
			stack.sampleExporter.devices,
		); flows != 1 ||
			samples != 1 {
			t.Fatalf("%d devices export flows and %d samples, want one each", flows, samples)
		}
		stack.flowExporter.due(time.Now())
		samples := 0
		exportFor(
			t,
			stack,
			sender,
			time.Minute,
			func(datagram layers.SFlowDatagram) { samples += len(datagram.FlowSamples) },
		)
		stack.flowExporter.due(time.Now())
		flows := 0
		for _, datagram := range stack.flowExporter.devices[0].waiting {
			flows += datagram.Flows
		}
		// Rates double, so at least a quarter of the limit is used.
		if half := config.MaxFlowsPerSecond * 60 / 2; samples > half*11/10 || samples < half/2 || flows > half ||
			flows < half/2 {
			t.Errorf("%d samples and %d flows in a minute, want up to %d each", samples, flows, half)
		}
	})
}

func TestSamplesGoOnlyToTheirCollectorsAndEndWithTheSimulation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		collectors := []string{sflowCollector, "192.0.2.51:6343"}
		stack, device, sender := sflowTestStack(sampleTo(collectors...))
		if err := stack.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * sflow.CounterInterval)
		synctest.Wait()
		counts := make(map[string]int)
		for _, datagram := range sender.take() {
			if datagram.device != device || decodeSFlow(t, datagram.payload).DatagramVersion != 5 {
				t.Fatalf("%s sent something else", datagram.device.Name)
			}
			counts[datagram.address]++
		}
		if len(counts) != 2 || counts[collectors[0]] == 0 || counts[collectors[0]] != counts[collectors[1]] {
			t.Errorf("datagrams by collector: %v", counts)
		}
		if err := stack.ReloadConfig(&config.Config{
			Devices: []config.Device{flowTestDevice("edge-1", 1, "")},
		}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(sampleTick)
		sender.take()
		time.Sleep(2 * sflow.CounterInterval)
		if sent := sender.take(); len(sent) != 0 || stack.WorkerFailure() != "" {
			t.Errorf("%d datagrams without the setting, failure %q", len(sent), stack.WorkerFailure())
		}
		stack.Stop()
	})
}

// slowSender takes its time for every datagram and notes how old it is, as the
// uptime in it was read with its samples.
type slowSender struct {
	t      *testing.T
	stack  *Stack
	oldest time.Duration
	sent   int
}

func (s *slowSender) Send(device *config.Device, _ int, _ string, _ uint16, payload []byte) error {
	time.Sleep(time.Millisecond)
	datagram := decodeSFlow(s.t, payload)
	if len(datagram.FlowSamples) > 0 {
		s.sent++
		uptime := s.stack.snmpAgents[device].baseAgent.UptimeTicks()
		s.oldest = max(s.oldest, time.Duration(uptime*10-datagram.AgentUptime)*time.Millisecond)
	}
	return nil
}

// With so many devices that a round takes much longer than a tick, each still
// sends what it just read, and what got too old meanwhile is dropped.
func TestManyDevicesSendNothingOld(t *testing.T) {
	logs := recordLogs(t)
	synctest.Test(t, func(t *testing.T) {
		const devices = 1500
		cfg := &config.Config{}
		for index := range devices {
			device := flowTestDevice("edge", 1, "")
			device.Name += "-" + net.IPv4(10, 1, byte(index>>8), byte(index)).String()
			device.IPAddresses = []net.IP{net.IPv4(10, 1, byte(index>>8), byte(index))}
			device.FlowExportConfig = sampleTo(sflowCollector)
			device.FlowExportConfig.Sampling = 1
			cfg.Devices = append(cfg.Devices, device)
		}
		stack := newStack(quietTransport{}, cfg, logging.NewDebugConfig(0))
		sender := &slowSender{t: t, stack: stack}
		stack.sampleExporter.sender = sender
		for range 40 {
			stack.sampleExporter.export(t.Context())
			time.Sleep(sampleTick)
		}
		if sender.sent < devices {
			t.Fatalf("only %d datagrams", sender.sent)
		}
		if sender.oldest == 0 || sender.oldest > sampleWait {
			t.Errorf("a datagram left %s after its samples were read, want at most %s", sender.oldest, sampleWait)
		}
	})
	if reports := strings.Count(logs.String(), "samples are dropped"); reports != 1 {
		t.Errorf("falling behind was reported %d times, want once", reports)
	}
	if reports := strings.Count(logs.String(), "samples fewer packets"); reports != 1 {
		t.Errorf("the limit was reported %d times, want once", reports)
	}
}

func TestARebootedDeviceSamplesFromTheStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		export := sampleTo(sflowCollector)
		export.Sampling = 1
		stack, device, sender := sflowTestStack(export)
		run := func(ticks int) []layers.SFlowDatagram {
			var result []layers.SFlowDatagram
			for range ticks {
				time.Sleep(sampleTick)
				stack.sampleExporter.export(t.Context())
			}
			for _, sent := range sender.take() {
				result = append(result, decodeSFlow(t, sent.payload))
			}
			return result
		}
		stack.sampleExporter.export(t.Context())
		run(8)
		if rate := stack.sampleExporter.devices[0].agent.Rate(); rate == 1 {
			t.Fatal("the load does not reach the limit")
		}
		if _, err := stack.deviceStates[device].ExecuteDeviceAction(devicestate.ActionReboot, "reboot"); err != nil {
			t.Fatal(err)
		}
		if sent := run(1); len(sent) != 0 || stack.sampleExporter.devices[0].agent.Rate() != 1 {
			t.Fatalf(
				"%d datagrams right after the reboot, rate %d",
				len(sent),
				stack.sampleExporter.devices[0].agent.Rate(),
			)
		}
		first := run(1)[0]
		if first.SequenceNumber != 1 || first.FlowSamples[0].SequenceNumber != 1 || first.AgentUptime > 1000 {
			t.Errorf("after the reboot: datagram %d, sample %d, uptime %d",
				first.SequenceNumber, first.FlowSamples[0].SequenceNumber, first.AgentUptime)
		}
	})
}

// The hardware address of a collector may take two seconds to find out, and a
// sample may not be older than one.
func TestASampleDoesNotWaitLongForItsCollector(t *testing.T) {
	for _, kind := range []string{"switch", "router", "server"} {
		t.Run(kind, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				stack, device, _ := sflowTestStack(nil)
				device.Type = kind
				datagrams := stack.notifications.sender.(*stackDatagramSender)
				samples := sampleDatagramSender{datagrams}
				if got := sentAfter(t, stack, samples, sampleWait-time.Millisecond, 60); got != 1 {
					t.Errorf("%d datagrams within the time, want 1", got)
				}
				if got := sentAfter(t, stack, samples, sampleWait+time.Millisecond, 61); got != 0 {
					t.Errorf("%d datagrams too late, want none", got)
				}
				flows := flowDatagramSender{datagrams}
				if got := sentAfter(t, stack, flows, sampleWait+time.Millisecond, 62); got != 1 {
					t.Errorf("%d flow datagrams, which may be older, want 1", got)
				}
				stack.Stop()
			})
		})
	}
}

// sentAfter counts what goes out when a collector's address becomes known a
// while after a datagram for it.
func sentAfter(t *testing.T, stack *Stack, sender datagramSender, wait time.Duration, host byte) int {
	t.Helper()
	collector := netip.AddrFrom4([4]byte{192, 0, 2, host})
	device := &stack.config.Devices[0]
	target := netip.AddrPortFrom(collector, 6343).String()
	if err := sender.Send(device, 0, target, sampleSourcePort, []byte{1}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(wait)
	for len(stack.sendQueue) > 0 {
		<-stack.sendQueue // the question for the address
	}
	stack.notifications.observeNeighbor(0, collector, net.HardwareAddr{2, 0, 0, 0, 0, host})
	return len(stack.sendQueue)
}

// Many devices fill the room to wait for a collector that is not there.
func TestASilentCollectorIsReportedOnceForManyDevices(t *testing.T) {
	logs := recordLogs(t)
	synctest.Test(t, func(t *testing.T) {
		cfg := &config.Config{}
		for index := range 20 {
			device := flowTestDevice("edge-"+strconv.Itoa(index), byte(index+1), "")
			device.FlowExportConfig = sampleTo(sflowCollector)
			cfg.Devices = append(cfg.Devices, device)
		}
		stack := newStack(quietTransport{}, cfg, logging.NewDebugConfig(0))
		if err := stack.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		stack.Stop()
	})
	if warnings := strings.Count(
		logs.String(),
		"192.0.2.50",
	) - strings.Count(
		logs.String(),
		"sFlow export is on",
	); warnings != 1 {
		t.Errorf("a silent collector was named in %d warnings, want 1:\n%s", warnings, logs)
	}
}

func TestTheLogSaysWhereSamplesGo(t *testing.T) {
	logs := recordLogs(t)
	stack, _, _ := sflowTestStack(sampleTo(sflowCollector))
	for range 3 {
		stack.sampleExporter.export(t.Context())
	}
	if said := strings.Count(logs.String(), "device=edge-1 collectors=["+sflowCollector+"] sampling=1000"); said != 1 {
		t.Errorf("announced %d times, want once:\n%s", said, logs)
	}
}

func TestAnUnreachableSFlowCollectorIsReportedOnce(t *testing.T) {
	logs := recordLogs(t)
	stack, device, _ := sflowTestStack(sampleTo(sflowCollector))
	stack.sampleExporter.sender = &failingSender{}
	for range 3 {
		stack.sampleExporter.sendTo(t.Context(), flowDatagram{device: device}, sflowCollector)
	}
	if reports := strings.Count(logs.String(), errors.New("no route").Error()); reports != 1 {
		t.Errorf("reported %d times, want once", reports)
	}
}
