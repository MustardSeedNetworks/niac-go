package protocols

import (
	"fmt"
	"maps"
	"net"
	"net/netip"
	"runtime/debug"
	"slices"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// AddPacketObserver registers obs to receive every packet the stack sends or
// receives, via notifyObservers. A nil obs is ignored.
func (s *Stack) AddPacketObserver(obs PacketObserver) {
	if obs == nil {
		return
	}
	s.observerMu.Lock()
	s.observers = append(s.observers, &registeredObserver{obs})
	s.observerMu.Unlock()
}

// notifyObservers fans a packet event out to every registered observer.
// A panicking observer is logged once, with its type and stack, and removed:
// the stack's job is to forward packets, not to keep buggy observers safe.
func (s *Stack) notifyObservers(direction string, pkt *Packet) {
	s.observerMu.RLock()
	observers := s.observers
	s.observerMu.RUnlock()
	for _, o := range observers {
		s.deliverToObserver(o, direction, pkt)
	}
}

func (s *Stack) deliverToObserver(o *registeredObserver, direction string, pkt *Packet) {
	defer func() {
		if r := recover(); r != nil {
			s.dropObserver(o, r, debug.Stack())
		}
	}()
	o.OnPacket(direction, pkt)
}

// dropObserver removes o and logs why. Concurrent deliveries can panic the
// same observer, so only the call that actually removes it logs.
func (s *Stack) dropObserver(o *registeredObserver, panicValue any, stack []byte) {
	s.observerMu.Lock()
	idx := slices.Index(s.observers, o)
	if idx >= 0 {
		// A fresh slice: notifyObservers iterates snapshots of the old one.
		s.observers = slices.Concat(s.observers[:idx], s.observers[idx+1:])
	}
	s.observerMu.Unlock()
	if idx < 0 {
		return
	}
	logging.Errorf("packet observer %T panicked and was removed: %s\n%s",
		o.PacketObserver, fmt.Sprint(panicValue), stack)
}

// initializeDevices repopulates device-dependent state from the provided config.
//
// A config with explicit Segments (ADR 0008 multi-VLAN) builds one isolated
// DeviceTable per VLAN tag instead of the single flat table, so two (or more)
// independent "demos" can run at once — even reusing the same IPs — and get
// demultiplexed by devicesFor at packet-routing time. A flat config (no
// Segments) takes the path with one table.
func (s *Stack) initializeDevices(cfg *config.Config) {
	if cfg == nil {
		return
	}

	s.resetDeviceState()
	s.joinedAPs = joinedAccessPoints(cfg)
	s.cabling = newStackCabling(cfg)
	release := s.cabling.hold()
	defer release()

	if len(cfg.Segments) > 0 {
		s.initializeSegments(cfg)
	} else {
		s.spanningTree = electSpanningTree(cfg.Devices)
		for i := range cfg.Devices {
			device := &cfg.Devices[i]
			s.registerDevice(device)
		}

		s.applySNMPAddrMappings(cfg.Devices, s.devices)
	}
	s.bindWirelessControllers()
	s.cabling.agents = maps.Clone(s.snmpAgents)
	s.noteWalkRowsLeftOut()

	s.configMu.Lock()
	s.config = cfg
	s.configMu.Unlock()

	if s.debugConfig.GetGlobal() >= DebugLevelBasic {
		// Through the logging package, not straight to os.Stdout: a library
		// writing to stdout corrupts any machine-readable output the caller
		// prints there, which is exactly what `niac daemon --once` emits.
		logging.Infof("Initialized %d devices from configuration", cfg.DeviceCount())
	}
}

// initializeSegments builds one isolated DeviceTable per VLAN segment
// (ADR 0008 slice 2). Each segment's inline Devices get their own table so
// devicesFor can route a frame to the correct "demo" by VLAN tag, even when
// two segments reuse the same IP addresses.
//
// Duplicate tags are omitted as defense in depth; configuration validation
// rejects them before normal stack construction.
func (s *Stack) initializeSegments(cfg *config.Config) {
	s.segmentTables = make(map[int]*DeviceTable)
	s.spanningTree = make(map[*config.Device]stpPosition)
	segments := cfg.NormalizedSegments()
	duplicateTags := config.DuplicateSegmentTags(segments)

	for _, seg := range segments {
		if _, duplicate := duplicateTags[seg.Tag]; duplicate {
			continue
		}

		segTable := NewDeviceTable()
		maps.Copy(s.spanningTree, electSpanningTree(seg.Devices))

		for i := range seg.Devices {
			device := &seg.Devices[i]
			s.registerSegmentDevice(device, segTable, seg.Tag)
		}

		s.applySNMPAddrMappings(seg.Devices, segTable)

		s.segmentTables[seg.Tag] = segTable
	}
}

// resetDeviceState resets all device-related state.
func (s *Stack) resetDeviceState() {
	if s.notifications != nil {
		s.notifications.Reset()
	}
	if s.flowExporter != nil {
		s.flowExporter.Reset()
	}
	if s.sampleExporter != nil {
		s.sampleExporter.Reset()
	}
	if s.devices == nil {
		s.devices = NewDeviceTable()
	} else {
		s.devices.Reset()
	}

	// Cleared unconditionally: a reload that drops Segments from a
	// previously-segmented config must fall back to flat mode, and
	// initializeSegments rebuilds this map from scratch whenever segments
	// are present.
	s.segmentTables = nil

	s.snmpAgents = make(map[*config.Device]*snmpAgentGroup)
	for _, store := range s.deviceStates {
		store.SetChangeObserver(nil)
	}
	s.deviceStates = make(map[*config.Device]*devicestate.Store)
	s.stateIPv4Mu.Lock()
	s.stateIPv4 = make(map[*DeviceTable]map[netip.Addr][]*config.Device)
	s.stateDeviceIPv4 = make(map[*config.Device]deviceIPv4Index)
	s.stateIPv4Mu.Unlock()
	s.groupDevices = make(map[*DeviceTable]map[groupService][]*config.Device)

	s.dhcpHandlers = make(map[*config.Device]*DHCPHandler)
	s.dhcpv6Servers = make(map[*config.Device]*dhcpv6Server)

	if s.dnsHandler != nil {
		s.dnsHandler.Reset()
	}
	if s.mdnsHandler != nil {
		s.mdnsHandler.Reset()
	}
	if s.tcpHandler != nil {
		s.tcpHandler.ssh.Reset()
		for _, sessions := range s.tcpHandler.sessionTables() {
			sessions.Reset()
		}
	}
}

// registerDevice registers a single device with all relevant handlers,
// targeting the stack's single flat device table (the no-segments path).
func (s *Stack) registerDevice(device *config.Device) {
	s.configureDHCPServer(device, s.devices)
	s.configureDHCPv6Server(device)
	s.registerDeviceState(device, s.devices)
	s.registerDeviceAddresses(device, s.devices)
	s.registerDeviceFeatures(device, s.devices)
	s.registerGroupServices(device, s.devices)
	s.initSNMPAgent(device)
	s.notifications.Register(device, s.deviceStates[device], s.interfaceIndexResolver(device), device.VLAN)
	s.flowExporter.Register(device, device.VLAN)
	s.sampleExporter.Register(device, device.VLAN)

	if device.DNSConfig != nil {
		s.dnsHandler.LoadDeviceDNSConfig(device)
	}
}

// registerSegmentDevice registers a single device the same way registerDevice
// does, except its table-scoped state (addresses, TTL, FDB) goes into the
// given segment's own table instead of the flat s.devices — devicesFor(vlan)
// only ever returns segment tables in segment mode, so TTL-timeout routing
// (ip.go's handleTTLTimeout) would silently never find a registration left
// behind in s.devices. The remaining handler state (DHCP, SNMP, DNS) is keyed
// by *config.Device pointer, not by table, so it coexists safely across
// segments even when two segments reuse the same IP.
func (s *Stack) registerSegmentDevice(device *config.Device, table *DeviceTable, vlan int) {
	s.configureDHCPServer(device, table)
	s.configureDHCPv6Server(device)
	s.registerDeviceState(device, table)
	s.registerDeviceAddresses(device, table)
	s.registerDeviceFeatures(device, table)
	s.registerGroupServices(device, table)
	s.initSNMPAgent(device)
	s.notifications.Register(device, s.deviceStates[device], s.interfaceIndexResolver(device), vlan)
	s.flowExporter.Register(device, vlan)
	s.sampleExporter.Register(device, vlan)

	if device.DNSConfig != nil {
		s.dnsHandler.LoadDeviceDNSConfig(device)
	}
}

// registerDeviceAddresses registers device MAC and IP addresses into table.
func (s *Stack) registerDeviceAddresses(device *config.Device, table *DeviceTable) {
	if len(device.MACAddress) > 0 {
		table.AddByMAC(device.MACAddress, device)
	}

	for _, ip := range device.IPAddresses {
		table.AddByIP(ip, device)
	}
}

// registerDeviceFeatures registers TTL and forwarding device features into
// table. Like addresses, TTL/FDB state lives on the DeviceTable itself
// (DeviceTable.ttlDevices / .forwardingDevices), so it must land in the same
// table devicesFor(vlan) will look it up from.
func (s *Stack) registerDeviceFeatures(device *config.Device, table *DeviceTable) {
	if device.TTLConfig != nil {
		table.RegisterTTL(device)
	}

	if device.SNMPConfig.Dot1DFdbTable != nil || device.SNMPConfig.Dot1QFdbTable != nil {
		table.RegisterForwardingDevice(device)
	}
}

// configureDHCPServer configures DHCP server for a device if it has DHCP config.
func (s *Stack) configureDHCPServer(device *config.Device, table *DeviceTable) {
	if device.DHCPConfig == nil {
		return
	}
	handler := NewDHCPHandler(s)
	handler.deviceTable = table
	if len(device.DHCPConfig.SubnetMask) > 0 {
		handler.subnetMask = net.IP(device.DHCPConfig.SubnetMask)
	}
	handler.nextServerIP = device.DHCPConfig.NextServerIP
	s.dhcpHandlers[device] = handler

	if device.DHCPConfig.PoolStart != nil && device.DHCPConfig.PoolEnd != nil {
		handler.SetPool(device.DHCPConfig.PoolStart, device.DHCPConfig.PoolEnd)
	}

	serverIP := device.DHCPConfig.ServerIdentifier
	if serverIP == nil && len(device.IPAddresses) > 0 {
		serverIP = device.IPAddresses[0]
	}

	handler.setServerConfig(
		device,
		serverIP,
		device.DHCPConfig.Router,
		device.DHCPConfig.DomainNameServers,
		device.DHCPConfig.DomainName,
	)

	handler.SetAdvancedOptions(
		device.DHCPConfig.NTPServers,
		device.DHCPConfig.DomainSearch,
		device.DHCPConfig.TFTPServerName,
		device.DHCPConfig.BootfileName,
		device.DHCPConfig.VendorSpecific,
	)
	handler.SetStaticLeases(device.DHCPConfig.ClientLeases)

	if s.debugConfig.GetGlobal() >= DebugLevelBasic {
		logging.Debugf("Configured DHCP server for device %s", device.Name)
	}
}

// applySNMPAddrMappings applies SNMP agent sharing mappings for devices,
// resolving each device's SnmpAddr against table. The flat path calls this
// with (cfg.Devices, s.devices); segment mode calls it once per segment with
// that segment's own (Devices, table) so an snmp_addr reference resolves
// within the same isolated demo instead of leaking across segments.
func (s *Stack) applySNMPAddrMappings(devices []config.Device, table *DeviceTable) {
	for i := range devices {
		device := &devices[i]
		if device.SNMPConfig.SnmpAddr == nil {
			continue
		}

		targets := table.GetByIP(device.SNMPConfig.SnmpAddr)
		if len(targets) == 0 {
			continue
		}

		if group, ok := s.snmpAgents[targets[0]]; ok {
			s.snmpAgents[device] = group
			// The target's agents now show this device's learned clients too.
			if config.SNMPv2Enabled(device.SNMPConfig) {
				group.ensureLearnedClientAgents(device, s.debugConfig.GetProtocolLevel(logging.ProtocolSNMP))
			}
		}
	}
}

// Start starts the protocol stack processing.
