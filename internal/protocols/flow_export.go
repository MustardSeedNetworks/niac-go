package protocols

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/flows"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

const (
	// flowInterval is what one export covers, and flowTick how often a part of
	// it is sent: a collector gets a stream rather than a burst every minute.
	flowInterval = time.Minute
	flowTick     = time.Second

	flowSourcePort = 2055

	// maxHostsPerPort bounds the addresses kept for conversations. A port may
	// lead to thousands of devices.
	maxHostsPerPort = 256
)

// flowExporter sends the traffic of the devices with flow_export to the
// collectors they name. Devices are registered under reloadMu's write lock, and
// the worker holds its read lock while it uses them.
type flowExporter struct {
	stack   *Stack
	sender  datagramSender
	devices []*exportingDevice
	silent  silentCollectors
	// announced is set once the log says where the registered devices export
	// to, leftOut once it says that some interfaces are not reported, and late
	// once it says that flows were dropped.
	announced, leftOut, late bool
	// credit is how many flows may still go out now, and turn the device that
	// is first to use it.
	credit, turn int
}

type exportingDevice struct {
	device  *config.Device
	vlan    int
	domain  uint32
	encoder *flows.Encoder
	flows   flows.Device
	ports   []exportingPort
	since   time.Time
	booted  time.Time
	// waiting is the last interval's datagrams, sent over the next one.
	// The final newest of them are the last interval's; what is before them is
	// older still.
	waiting []flows.Datagram
	newest  int
	// dropped is how many flows were too late to send.
	dropped int
}

type exportingPort struct {
	name  string
	index uint32
	hosts []netip.Addr
	last  snmp.InterfaceTraffic
}

type flowDatagram struct {
	device     *config.Device
	vlan       int
	collectors []string
	payload    []byte
}

func newFlowExporter(stack *Stack, sender datagramSender) *flowExporter {
	return &flowExporter{stack: stack, sender: sender, silent: make(silentCollectors)}
}

// Register takes a device whose configuration turns flow export on.
func (e *flowExporter) Register(device *config.Device, vlan int) {
	export := device.FlowExportConfig
	if !exportsFlows(device) || export.Format == config.FlowFormatSFlow5 {
		return
	}
	domain := safeconv.Uint32FromInt64(int64(len(e.devices) + 1))
	e.devices = append(e.devices, &exportingDevice{
		device: device, vlan: vlan, domain: domain, encoder: newFlowEncoder(export, domain),
	})
}

func exportsFlows(device *config.Device) bool {
	export := device.FlowExportConfig
	return export != nil && export.Enabled && len(export.Collectors) > 0
}

// Reset forgets every device, which a reload registers again.
func (e *flowExporter) Reset() {
	e.devices = nil
	e.announced, e.leftOut, e.late = false, false, false
}

func newFlowEncoder(export *config.FlowExportConfig, domain uint32) *flows.Encoder {
	format := flows.NetFlow9
	if export.Format == config.FlowFormatIPFIX {
		format = flows.IPFIX
	}
	return flows.NewEncoder(format, domain)
}

// Run exports until ctx ends. What still waits then is dropped, as it is when
// a device loses power.
func (e *flowExporter) Run(ctx context.Context) error {
	ticker := time.NewTicker(flowTick)
	defer ticker.Stop()
	for {
		e.send(ctx, e.due(time.Now()))
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return nil
		}
	}
}

// announce says once per start or reload where each device exports to, and
// whether they ask for more flows than NIAC exports.
func (e *flowExporter) announce() {
	if e.announced {
		return
	}
	e.announced = true
	wanted := 0
	for _, exporting := range e.devices {
		slog.Info("flow export is on", "device", exporting.device.Name,
			"collectors", exporting.device.FlowExportConfig.Collectors)
		wanted += flowsPerSecond(exporting.device)
	}
	if wanted > config.MaxFlowsPerSecond {
		slog.Warn("flow export is limited, so its flows are fewer and larger",
			"flowsPerSecond", wanted, "limit", config.MaxFlowsPerSecond, "devices", len(e.devices))
	}
}

func flowsPerSecond(device *config.Device) int {
	if wanted := device.FlowExportConfig.FlowsPerSecond; wanted > 0 {
		return wanted
	}
	return config.DefaultFlowsPerSecond
}

// due reads the devices whose interval is over and returns what to send now.
func (e *flowExporter) due(now time.Time) []flowDatagram {
	e.stack.reloadMu.RLock()
	defer e.stack.reloadMu.RUnlock()
	e.announce()
	// A datagram is sent whole. What it takes beyond a second's flows is
	// missing from the next second's.
	e.credit = min(e.credit+config.MaxFlowsPerSecond, config.MaxFlowsPerSecond)
	e.turn++
	var result []flowDatagram
	for index := range e.devices {
		exporting := e.devices[(e.turn+index)%len(e.devices)]
		if leftOut := e.stack.collectFlows(
			exporting,
			now,
			len(e.devices)+len(e.stack.sampleExporter.devices),
		); leftOut > 0 &&
			!e.leftOut {
			e.leftOut = true
			slog.Warn("flow export has reached its limit, so the quietest interfaces are left out",
				"device", exporting.device.Name, "interfaces", leftOut, "limit", config.MaxFlowsPerSecond)
		}
		if exporting.dropped > 0 && !e.late {
			e.late = true
			slog.Warn("flow export has fallen behind, so its oldest flows are dropped",
				"device", exporting.device.Name, "flows", exporting.dropped)
		}
		for _, datagram := range exporting.next(now, &e.credit) {
			result = append(result, flowDatagram{
				device: exporting.device, vlan: exporting.vlan,
				collectors: exporting.device.FlowExportConfig.Collectors, payload: datagram.Data,
			})
		}
	}
	return result
}

// silentCollectors are those that a datagram could not be sent to. Each is
// reported once, and again only after it had worked.
type silentCollectors map[string]bool

func (s silentCollectors) report(ctx context.Context, message, device, collector string, err error) {
	if errors.Is(err, errNeighborQueueFull) || errors.Is(err, ErrStackStopped) {
		return
	}
	key := device + " " + collector
	if err != nil && !s[key] {
		slog.WarnContext(ctx, message, "device", device, "collector", collector, "error", err)
	}
	s[key] = err != nil
}

func (e *flowExporter) send(ctx context.Context, datagrams []flowDatagram) {
	for _, datagram := range datagrams {
		for _, collector := range datagram.collectors {
			if ctx.Err() != nil {
				return
			}
			err := e.sender.Send(datagram.device, datagram.vlan, collector, flowSourcePort, datagram.payload)
			e.silent.report(ctx, "flows cannot be sent to a collector", datagram.device.Name, collector, err)
		}
	}
}

// queue adds an interval's datagrams. A busy computer sends less than a full
// second's flows in some seconds, so what has waited for a whole interval by now
// goes, or the flows would arrive later and later.
func (d *exportingDevice) queue(datagrams []flows.Datagram) {
	late := max(len(d.waiting)-d.newest, 0)
	for _, datagram := range d.waiting[:late] {
		d.dropped += datagram.Flows
	}
	d.waiting = append(d.waiting[late:], datagrams...)
	d.newest = len(datagrams)
}

// next takes the datagrams whose turn it is, no more a tick than it takes to
// send them all within the interval, and none without credit.
func (d *exportingDevice) next(now time.Time, credit *int) []flows.Datagram {
	ticks := max(1, int(d.since.Add(flowInterval).Sub(now)/flowTick))
	wanted, count := (len(d.waiting)+ticks-1)/ticks, 0
	for count < wanted && *credit > 0 {
		*credit -= d.waiting[count].Flows
		count++
	}
	taken := d.waiting[:count]
	d.waiting = d.waiting[count:]
	return taken
}

// collectFlows turns what the device's interfaces counted since its last
// interval into datagrams, once that interval is over. The limit is shared
// evenly by the given number of devices. It returns how many interfaces with
// traffic found no room within it.
func (s *Stack) collectFlows(exporting *exportingDevice, now time.Time, sharing int) int {
	group, store := s.snmpAgents[exporting.device], s.deviceStates[exporting.device]
	if group == nil || group.baseAgent == nil || store == nil {
		return 0
	}
	first := exporting.since.IsZero()
	if first {
		exporting.ports = s.exportingPorts(exporting.device, group.baseAgent, store)
		exporting.flows = flows.Device{
			Name: exporting.device.Name, Addresses: s.conversationAddresses(exporting.device, maxHostsPerPort),
		}
	}
	// A device that rebooted starts its numbering again, and what it had not
	// sent yet is gone. Its simulated counters go on, so it counts from what
	// they show now.
	if booted := store.DeviceTelemetry().RebootedAt; !booted.Equal(exporting.booted) {
		exporting.booted = booted
		if !first {
			exporting.encoder = newFlowEncoder(exporting.device.FlowExportConfig, exporting.domain)
			exporting.waiting = nil
			s.advanceDeviceFaultTelemetry(exporting.device, now)
			exporting.countedSince(group.telemetry)
		}
	}
	if !first && now.Sub(exporting.since) < flowInterval {
		return 0
	}
	s.advanceDeviceFaultTelemetry(exporting.device, now)
	counted := exporting.countedSince(group.telemetry)
	start := exporting.since
	exporting.since = now
	if first {
		return 0
	}
	boot := now.Add(-time.Duration(group.baseAgent.UptimeTicks()) * snmpCentisecond)
	if start.Before(boot) {
		start = boot
	}
	seconds := min(now.Sub(start), flowInterval).Seconds()
	active := flows.ActivePorts(counted)
	limit := int(config.MaxFlowsPerSecond*seconds) / sharing
	count := min(max(int(float64(flowsPerSecond(exporting.device))*seconds), active), limit)
	exporting.queue(exporting.encoder.Encode(
		flows.Split(exporting.flows, counted, count), flows.Interval{Boot: boot, Start: start, End: now},
	))
	return max(active-limit, 0)
}

// grown is how much a counter rose, and nothing if it started again.
func grown(before, now uint64) uint64 {
	return now - min(before, now)
}

func (d *exportingDevice) countedSince(telemetry *snmp.ProtocolTelemetry) []flows.Port {
	counted := make([]flows.Port, 0, len(d.ports))
	for index := range d.ports {
		port, _ := d.ports[index].countedSince(telemetry)
		counted = append(counted, port)
	}
	return counted
}

// countedSince is what the port counted since the last call, and what its
// counters showed then.
func (p *exportingPort) countedSince(telemetry *snmp.ProtocolTelemetry) (flows.Port, snmp.InterfaceTraffic) {
	before, traffic := p.last, telemetry.InterfaceTraffic(p.name)
	p.last = traffic
	return flows.Port{
		Index: p.index, Hosts: p.hosts,
		InOctets:  grown(before.InOctets, traffic.InOctets),
		InPackets: grown(before.InPackets, traffic.InPackets),
		InUnicast: grown(before.InUnicast, traffic.InUnicast),
		OutOctets: grown(before.OutOctets, traffic.OutOctets),
	}, before
}

// exportingPorts are the device's interfaces under their IF-MIB numbers. A
// port channel counts the traffic of its members again, so only they are taken.
func (s *Stack) exportingPorts(
	device *config.Device,
	agent *snmp.Agent,
	store *devicestate.Store,
) []exportingPort {
	behind := s.cabling.Behind(device)
	var ports []exportingPort
	for _, iface := range store.Snapshot().Network.Interfaces {
		index, known := agent.InterfaceIndex(iface.Name)
		if channel, bundled := config.PortChannelFor(
			device,
			iface.Name,
		); !known ||
			bundled && len(channel.Members) > 0 {
			continue
		}
		port := exportingPort{name: iface.Name, index: safeconv.Uint32FromInt64(int64(index))}
		for _, neighbor := range behind[iface.Name] {
			room := maxHostsPerPort - len(port.hosts)
			if room == 0 {
				break
			}
			port.hosts = append(port.hosts, s.conversationAddresses(neighbor, room)...)
		}
		ports = append(ports, port)
	}
	return ports
}

// conversationAddresses are the addresses a device talks from, at most limit.
func (s *Stack) conversationAddresses(device *config.Device, limit int) []netip.Addr {
	var result []netip.Addr
	seen := make(map[netip.Addr]bool)
	add := func(address netip.Addr) {
		address = address.Unmap()
		if len(result) < limit && address.IsGlobalUnicast() && !seen[address] {
			seen[address] = true
			result = append(result, address)
		}
	}
	for _, ip := range device.IPAddresses {
		if address, ok := netip.AddrFromSlice(ip); ok {
			add(address)
		}
	}
	for index := range device.Interfaces {
		if prefix, err := netip.ParsePrefix(device.Interfaces[index].AddressV6); err == nil {
			add(prefix.Addr())
		}
	}
	if store := s.deviceStates[device]; store != nil {
		for _, iface := range store.Snapshot().Network.Interfaces {
			add(iface.Address.Addr())
		}
	}
	return result
}
