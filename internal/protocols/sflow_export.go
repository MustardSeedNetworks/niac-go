package protocols

import (
	"context"
	"log/slog"
	"net/netip"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
	"github.com/MustardSeedNetworks/niac-go/internal/sflow"
)

const (
	// sampleTick leaves room for a late tick before a sample gets too old.
	sampleTick       = 250 * time.Millisecond
	sampleSourcePort = 6343
	// sampleWait is how long a datagram waits for its collector's hardware
	// address. With the age it may already have, that makes a second.
	sampleWait = time.Second - sflow.MaxAge
)

// sampleExporter sends the samples of the devices that export sFlow. Flows
// describe a minute that is over; samples have to leave within a second, so
// they have a worker of their own. Devices are registered under reloadMu's
// write lock, and the worker holds its read lock while it uses them.
type sampleExporter struct {
	stack   *Stack
	sender  datagramSender
	devices []*samplingDevice
	// silent holds the collectors that could not be sent to, so each is
	// reported once.
	silent map[string]bool
	// raised and late are set once the log says that a sampling rate was
	// raised, and that samples were dropped.
	raised, late bool
}

type samplingDevice struct {
	device *config.Device
	vlan   int
	agent  *sflow.Agent
	ports  []exportingPort
	since  time.Time
	booted time.Time
}

func newSampleExporter(stack *Stack, sender datagramSender) *sampleExporter {
	return &sampleExporter{stack: stack, sender: sender, silent: make(map[string]bool)}
}

// Register takes a device whose configuration turns sFlow on.
func (e *sampleExporter) Register(device *config.Device, vlan int) {
	if exportsFlows(device) && device.FlowExportConfig.Format == config.FlowFormatSFlow5 {
		e.devices = append(e.devices, &samplingDevice{device: device, vlan: vlan})
	}
}

// Reset forgets every device, which a reload registers again.
func (e *sampleExporter) Reset() {
	e.devices = nil
	e.raised, e.late = false, false
}

// Run exports until ctx ends.
func (e *sampleExporter) Run(ctx context.Context) error {
	ticker := time.NewTicker(sampleTick)
	defer ticker.Stop()
	for {
		e.export(ctx)
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return nil
		}
	}
}

// export sends each device's samples before it reads the next device, so they
// do not age while the others are read.
func (e *sampleExporter) export(ctx context.Context) {
	for index := 0; ctx.Err() == nil; index++ {
		datagrams, more := e.collect(index)
		if !more {
			return
		}
		for _, datagram := range datagrams {
			for _, collector := range datagram.collectors {
				e.sendTo(ctx, datagram, collector)
			}
		}
	}
}

func (e *sampleExporter) sendTo(ctx context.Context, datagram flowDatagram, collector string) {
	key := datagram.device.Name + " " + collector
	err := e.sender.Send(datagram.device, datagram.vlan, collector, sampleSourcePort, datagram.payload)
	if err != nil && !e.silent[key] {
		slog.WarnContext(ctx, "sFlow samples cannot be sent to a collector",
			"device", datagram.device.Name, "collector", collector, "error", err)
	}
	e.silent[key] = err != nil
}

// collect samples what one device counted since the last tick. It reports
// whether there is such a device.
func (e *sampleExporter) collect(index int) ([]flowDatagram, bool) {
	e.stack.reloadMu.RLock()
	defer e.stack.reloadMu.RUnlock()
	if index >= len(e.devices) {
		return nil, false
	}
	exporting := e.devices[index]
	if exporting.agent == nil {
		slog.Info("sFlow export is on", "device", exporting.device.Name,
			"collectors", exporting.device.FlowExportConfig.Collectors, "sampling", samplingRate(exporting.device))
	}
	sharing := len(e.devices) + len(e.stack.flowExporter.devices)
	payloads := e.stack.collectSamples(exporting, time.Now(), float64(config.MaxFlowsPerSecond)/float64(sharing))
	if agent := exporting.agent; agent != nil {
		if !e.raised && agent.Rate() > samplingRate(exporting.device) {
			e.raised = true
			slog.Warn("sFlow has reached its limit, so a device samples fewer packets",
				"device", exporting.device.Name, "sampling", agent.Rate(), "limit", config.MaxFlowsPerSecond)
		}
		if !e.late && agent.Drops() > 0 {
			e.late = true
			slog.Warn("sFlow has fallen behind, so samples are dropped", "device", exporting.device.Name)
		}
	}
	result := make([]flowDatagram, 0, len(payloads))
	for _, payload := range payloads {
		result = append(result, flowDatagram{
			device: exporting.device, vlan: exporting.vlan,
			collectors: exporting.device.FlowExportConfig.Collectors, payload: payload,
		})
	}
	return result, true
}

func samplingRate(device *config.Device) uint32 {
	if wanted := device.FlowExportConfig.Sampling; wanted > 0 {
		return wanted
	}
	return config.DefaultSampling
}

// collectSamples returns the datagrams for what a device's interfaces counted
// since the last call, with at most limit samples a second.
func (s *Stack) collectSamples(exporting *samplingDevice, now time.Time, limit float64) [][]byte {
	group, store := s.snmpAgents[exporting.device], s.deviceStates[exporting.device]
	if group == nil || group.baseAgent == nil || store == nil {
		return nil
	}
	s.advanceDeviceFaultTelemetry(exporting.device, now)
	// A device that rebooted starts again, and its first reading only says
	// what it counts from.
	booted := store.DeviceTelemetry().RebootedAt
	if exporting.agent == nil || !booted.Equal(exporting.booted) {
		exporting.booted, exporting.since = booted, now
		exporting.ports = s.exportingPorts(exporting.device, group.baseAgent, store)
		exporting.agent = s.newSampler(exporting, store)
		exporting.countedSince(group.telemetry)
		return nil
	}
	passed := now.Sub(exporting.since)
	if passed <= 0 {
		return nil
	}
	exporting.since = now
	exporting.agent.Sample(exporting.countedSince(group.telemetry), passed, limit)
	for _, port := range exporting.agent.DueCounters(passed) {
		exporting.agent.AddCounters(port, group.baseAgent.SFlowCounters(int(exporting.ports[port].index)))
	}
	uptime := uint64(group.baseAgent.UptimeTicks()) * uint64(snmpCentisecond/time.Millisecond)
	return exporting.agent.Datagrams(uptime)
}

func (s *Stack) newSampler(exporting *samplingDevice, store *devicestate.Store) *sflow.Agent {
	device := exporting.device
	sampler := sflow.Device{
		Name: device.Name, Addresses: s.conversationAddresses(device, maxHostsPerPort),
		Sampling: samplingRate(device), MACs: make(map[netip.Addr][6]byte),
	}
	known := func(owner *config.Device) {
		if len(owner.MACAddress) != SizeOfMac {
			return
		}
		for _, address := range s.conversationAddresses(owner, maxHostsPerPort) {
			sampler.MACs[address] = [SizeOfMac]byte(owner.MACAddress)
		}
	}
	known(device)
	for _, neighbors := range s.cabling.Behind(device) {
		for _, neighbor := range neighbors {
			known(neighbor)
		}
	}
	vlans := make(map[string]uint16)
	for _, iface := range store.Snapshot().Network.Interfaces {
		if len(iface.VLANs) == 1 {
			vlans[iface.Name] = safeconv.Uint16(iface.VLANs[0])
		}
	}
	for _, port := range exporting.ports {
		sampler.Ports = append(sampler.Ports, sflow.Port{Index: port.index, VLAN: vlans[port.name]})
	}
	return sflow.NewAgent(sampler, device.Name+exporting.booted.String())
}

func (d *samplingDevice) countedSince(telemetry *snmp.ProtocolTelemetry) []sflow.Counted {
	counted := make([]sflow.Counted, 0, len(d.ports))
	for index := range d.ports {
		port, before := d.ports[index].countedSince(telemetry)
		counted = append(counted, sflow.Counted{
			Port: port, InBroadcast: grown(before.InBroadcast, d.ports[index].last.InBroadcast),
		})
	}
	return counted
}
