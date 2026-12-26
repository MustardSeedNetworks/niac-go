package protocols

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/MustardSeedNetworks/roots/pkg/supervise"

	"github.com/MustardSeedNetworks/niac-go/internal/behavior"
	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
)

const (
	// DefaultQueueBufferSize is the default buffer size for send/receive queues.
	// Increase this for high-traffic scenarios to prevent packet drops.
	// Decrease for memory-constrained environments.
	DefaultQueueBufferSize = 16384

	// Recommended sizes for different scenarios:
	// - Low traffic (< 100 pps): 500
	// - Normal traffic (100-1000 pps): 1000 (default)
	// - High traffic (1000-10000 pps): 5000
	// - Very high traffic (> 10000 pps): 10000.
)

// Stack internal constants.
const (
	stackReceiveBufferSize    = 65536 // Receive buffer size
	stackBabbleIntervalSec    = 15    // Babble traffic interval in seconds
	stackBabbleDelayMs        = 10    // Delay between babble packets
	stackNeighborCleanupSec   = 30    // Neighbor cleanup interval in seconds
	stackBabbleTargetIPOctet3 = 10    // Babble target IP octet (10.1.1.1)
)

// Multicast MAC address bytes for protocol detection.
const (
	macAddrLen       = 6    // MAC address length in bytes
	ipv4AddrLen      = 4    // IPv4 address length in bytes
	ethMACCount      = 2    // Number of MAC addresses in Ethernet header (src + dst)
	macMulticastIEEE = 0x01 // IEEE multicast first byte (STP, LLDP, CDP, FDP)
	macUnicastZero   = 0x00 // Unicast/EDP first byte
	macSecondByteSTP = 0x80 // Second byte for STP/LLDP multicast
	macSecondByteEDP = 0xE0 // Second byte for EDP/FDP multicast
	macThirdByteSTP  = 0xC2 // Third byte for STP/LLDP (01:80:C2:...)
	macThirdByteCDP  = 0x0C // Third byte for CDP (01:00:0C:...)
	macThirdByteEDP  = 0x2B // Third byte for EDP (00:E0:2B:...)
	macThirdByteFDP  = 0x52 // Third byte for FDP (01:E0:52:...)
	macByteLLDP      = 0x0E // Last byte for LLDP multicast
	macByteCC        = 0xCC // CC byte used in CDP/FDP patterns
)

// Debug level thresholds for consistent logging.
const (
	DebugLevelBasic   = 1 // Basic debug output
	DebugLevelInfo    = 2 // Info-level debug output
	DebugLevelVerbose = 3 // Verbose debug output
	DebugLevelTrace   = 4 // Trace-level debug output
)

// Stack manages the network protocol stack.
type Stack struct {
	capture           PacketTransport
	config            *config.Config
	configMu          sync.RWMutex
	reloadMu          sync.RWMutex
	reloadLifecycleMu sync.Mutex
	devices           *DeviceTable
	fabric            *fabricRuntime
	// rejectFabric mirrors fabric for send's rejected path, which must not take
	// reloadMu: LLDP, CDP, EDP and FDP send while holding it for reading. That
	// path reads only attachmentNetwork and binding, fixed at construction.
	rejectFabric  atomic.Pointer[fabricRuntime]
	segmentTables map[int]*DeviceTable // multi-VLAN mode (ADR 0008): tag -> that segment's isolated device set; nil when running flat
	vlanMode      bool                 // any device is VLAN-tagged: ignore untagged frames (no native/default replay)
	serialNumber  int
	mu            sync.Mutex

	// Packet queues
	sendQueue chan *Packet
	recvQueue chan *Packet
	air       *airSide

	// Protocol handlers
	arpHandler         *ARPHandler
	ipHandler          *IPHandler
	icmpHandler        *ICMPHandler
	ipv6Handler        *IPv6Handler
	icmpv6Handler      *ICMPv6Handler
	udpHandler         *UDPHandler
	tcpHandler         *TCPHandler
	dnsHandler         *DNSHandler
	dhcpHandlers       map[*config.Device]*DHCPHandler
	dhcpv6Servers      map[*config.Device]*dhcpv6Server
	httpHandler        *HTTPHandler
	netbiosHandler     *NetBIOSHandler
	mdnsHandler        *MDNSHandler
	stpHandler         *STPHandler
	spanningTree       map[*config.Device]stpPosition
	cabling            *stackCabling
	joinedAPs          map[string][]*config.Device // wireless controller name -> the APs that joined it
	lldpHandler        *LLDPHandler
	cdpHandler         *CDPHandler
	edpHandler         *EDPHandler
	fdpHandler         *FDPHandler
	snmpHandler        *SNMPHandler
	healthCheckHandler *HealthCheckHandler
	neighbors          *neighborTable
	observedClients    *observedClientTable
	// receivedNotifications is what the simulated collectors heard from the
	// simulated devices that report to them.
	receivedNotifications *receivedNotificationLog

	// Statistics
	stats *Statistics

	// Control
	lifecycleMu sync.RWMutex
	started     bool
	running     atomic.Bool
	stopped     bool
	stopChan    chan struct{}
	// workers runs the stack's long-lived loops; workerFailure holds the
	// error that stopped them early, if one did.
	workers       *supervise.Group
	workerFailure atomic.Pointer[string]
	// receiveHealth and sendHealth say whether the host interface still
	// carries frames each way (transport_health.go).
	receiveHealth transportHealth
	sendHealth    transportHealth
	// wg tracks short-lived goroutines (upstream DNS queries, looped-packet
	// resends) that Stop waits for; they are not workers and are never
	// restarted. Add only while holding lifecycleMu with the stack not
	// stopped, so Stop's Wait never races an Add.
	wg sync.WaitGroup

	debugConfig     *logging.DebugConfig
	snmpAgents      map[*config.Device]*snmpAgentGroup
	walkRowsLeftOut atomic.Pointer[map[string]snmp.LeftOut]
	deviceStates    map[*config.Device]*devicestate.Store
	stateIPv4Mu     sync.RWMutex
	stateIPv4       map[*DeviceTable]map[netip.Addr][]*config.Device
	stateDeviceIPv4 map[*config.Device]deviceIPv4Index
	groupDevices    map[*DeviceTable]map[groupService][]*config.Device
	notifications   *stateNotificationManager
	flowExporter    *flowExporter
	sampleExporter  *sampleExporter
	behaviorMu      sync.RWMutex
	behaviorRunner  *behavior.Runner

	// observers receive every packet the stack sees (rx) or sends (tx).
	// The API server registers one to feed its SSE hub. Observers are
	// expected to be cheap; notifyObservers logs and removes an observer
	// that panics. Entries are pointers so removal never compares the
	// observers themselves, which may not be comparable.
	observerMu sync.RWMutex
	observers  []*registeredObserver
}

// PacketTransport is the packet I/O boundary used by one protocol stack.
type PacketTransport interface {
	ReadPacket([]byte) ([]byte, error)
	SendPacket([]byte) error
	SetFilter(string) error
	Filter() string
}

// TransportStats is implemented by transports whose link layer keeps its own
// counters. A libpcap capture does; a trunk VLAN slice sharing one handle
// does not, so the stack asks for it rather than requiring it.
type TransportStats interface {
	Stats() (capture.Stats, error)
}

// PacketObserver receives every packet the stack handles. Direction is
// "rx" for inbound (just decoded) or "tx" for outbound (about to send).
//
// Implementations MUST NOT block — the stack holds an RLock while
// iterating observers, and a slow observer would back-pressure the
// receive thread. Use a buffered channel or goroutine on the consumer
// side if any heavier processing is needed.
type PacketObserver interface {
	OnPacket(direction string, pkt *Packet)
}

// registeredObserver is one AddPacketObserver registration.
type registeredObserver struct {
	PacketObserver
}

// Statistics holds protocol statistics.
type Statistics struct {
	mu              sync.RWMutex
	PacketsReceived uint64
	PacketsSent     uint64
	ARPRequests     uint64
	ARPReplies      uint64
	ICMPRequests    uint64
	ICMPReplies     uint64
	DNSQueries      uint64
	DHCPRequests    uint64
	DHCPOffers      uint64
	DHCPAcks        uint64
	SNMPQueries     uint64
	Errors          uint64
	RejectedSends   uint64
	FabricForwarded uint64
	FabricDrops     uint64
	// FabricDropReasons splits FabricDrops by the rejection reason the frame
	// was traced with, so a climbing total says why it climbs.
	FabricDropReasons     map[string]uint64
	UDPProxyOverloadDrops uint64
	// UnlistedClientFrames counts frames from clients the full table of
	// attached clients did not take. They were handled like any other.
	UnlistedClientFrames uint64
	// AirOutsideRefused counts packets that were not passed on between a Wi-Fi
	// client and a real computer, in either direction.
	AirOutsideRefused uint64
	// UnlistedNeighborFrames counts frames from neighbors that a device had no
	// room to list.
	UnlistedNeighborFrames uint64

	// PacketsDropped and PacketsIfDropped are the link layer's own loss
	// counters, read from the transport at snapshot time rather than
	// incremented here: the stack never sees a frame libpcap discarded, so
	// without them PacketsReceived reads as a complete capture. Zero when
	// the transport keeps no such counters.
	PacketsDropped   uint64
	PacketsIfDropped uint64
}

// fabricDropLocked counts one fabric drop under reason. The first drop for a
// reason is logged, so the log says what the Drops counter is made of without
// a line per frame. Caller holds st.mu.
func (st *Statistics) fabricDropLocked(reason string) {
	st.FabricDrops++
	if st.FabricDropReasons == nil {
		st.FabricDropReasons = make(map[string]uint64)
	}
	st.FabricDropReasons[reason]++
	if st.FabricDropReasons[reason] == 1 {
		logging.Infof("Fabric drop: first frame dropped for %s (counted under the session's drop reasons)", reason)
	}
}

// configUsesVLANs reports whether any device is assigned a VLAN. When true the
// stack runs "VLAN mode" and ignores untagged frames, so it can never respond on
// the native/default VLAN — preventing a leak (e.g. a rogue DHCP offer) onto an
// untagged management network no matter how the upstream trunk is configured.
func configUsesVLANs(cfg *config.Config) bool {
	if cfg == nil {
		return false
	}

	return slices.ContainsFunc(cfg.Devices, func(d config.Device) bool {
		return d.VLAN > 0
	})
}

// NewStack builds the protocol stack for cfg: it wires every device's
// simulated interfaces into the shared Ethernet/ARP/IP handler pipeline and
// starts the packet capture engine that feeds observers and fault injection.
func NewStack(
	captureEngine *capture.Engine,
	cfg *config.Config,
	debugConfig *logging.DebugConfig,
) *Stack {
	if captureEngine == nil {
		return newStack(nil, cfg, debugConfig)
	}
	return newStack(captureEngine, cfg, debugConfig)
}

// NewStackWithTransport creates a stack on a session-isolated packet transport.
func NewStackWithTransport(
	transport PacketTransport,
	cfg *config.Config,
	debugConfig *logging.DebugConfig,
) *Stack {
	return newStack(transport, cfg, debugConfig)
}

func newStack(
	captureEngine PacketTransport,
	cfg *config.Config,
	debugConfig *logging.DebugConfig,
) *Stack {
	// FEATURE #124: Use configurable buffer size
	bufferSize := DefaultQueueBufferSize

	stack := &Stack{
		capture:               captureEngine,
		config:                cfg,
		devices:               NewDeviceTable(),
		sendQueue:             make(chan *Packet, bufferSize),
		recvQueue:             make(chan *Packet, bufferSize),
		air:                   newAirSide(),
		stats:                 &Statistics{},
		stopChan:              make(chan struct{}),
		workers:               supervise.New(nil),
		debugConfig:           debugConfig,
		snmpAgents:            make(map[*config.Device]*snmpAgentGroup),
		neighbors:             newNeighborTable(),
		observedClients:       newObservedClientTable(),
		receivedNotifications: newReceivedNotificationLog(),
		vlanMode:              configUsesVLANs(cfg),
	}
	stack.receiveHealth.direction = "receive"
	stack.sendHealth.direction = "transmit"
	stack.notifications = newStateNotificationManager(stack)
	sender := newStackDatagramSender(stack)
	stack.notifications.sender = sender
	stack.flowExporter = newFlowExporter(stack, flowDatagramSender{sender})
	stack.sampleExporter = newSampleExporter(stack, sampleDatagramSender{sender})

	// Create protocol handlers
	stack.arpHandler = NewARPHandler(stack)
	stack.ipHandler = NewIPHandler(stack)
	stack.icmpHandler = NewICMPHandler(stack)
	stack.ipv6Handler = NewIPv6Handler(stack, debugConfig.GetProtocolLevel(logging.ProtocolIPv6))
	stack.icmpv6Handler = NewICMPv6Handler(
		stack,
		debugConfig.GetProtocolLevel(logging.ProtocolICMPv6),
	)
	stack.udpHandler = NewUDPHandler(stack)
	stack.tcpHandler = NewTCPHandler(stack)
	stack.dnsHandler = NewDNSHandler(stack)
	stack.httpHandler = NewHTTPHandler(stack)
	stack.mdnsHandler = NewMDNSHandler(stack, debugConfig.GetProtocolLevel(logging.ProtocolDNS))
	stack.netbiosHandler = NewNetBIOSHandler(
		stack,
		debugConfig.GetProtocolLevel(logging.ProtocolNetBIOS),
	)
	stack.stpHandler = NewSTPHandler(stack, debugConfig.GetProtocolLevel(logging.ProtocolSTP))
	stack.lldpHandler = NewLLDPHandler(stack)
	stack.cdpHandler = NewCDPHandler(stack)
	stack.edpHandler = NewEDPHandler(stack)
	stack.fdpHandler = NewFDPHandler(stack)
	stack.snmpHandler = NewSNMPHandler(stack)
	stack.healthCheckHandler = NewHealthCheckHandler(stack)

	// Initialize device table from config (requires handlers for DHCP/SNMP setup)
	stack.initializeDevices(cfg)
	stack.configureDeviceStates(nil)
	stack.applyAuthoredFaults(cfg)
	stack.configureBehaviorTimelines(cfg)

	return stack
}

// ConfigureFabric installs the immutable routed topology before the stack starts.
func (s *Stack) ConfigureFabric(topology *fabric.Topology) {
	s.configureDeviceStates(topology)
	s.fabric = newFabricRuntime(topology, s.config)
	s.rejectFabric.Store(s.fabric)
	if s.fabric == nil {
		return
	}
	s.fabric.bindDeviceStates(s.deviceStates)
	s.fabric.bindCabling(s.cabling.Graph)
	s.configureRelayedDHCP()
}

func (s *Stack) replySourceMAC(pkt *Packet, device *config.Device) net.HardwareAddr {
	if len(pkt.fabricReplySourceMAC) == SizeOfMac {
		return cloneMAC(pkt.fabricReplySourceMAC)
	}
	if device != nil {
		return cloneMAC(device.MACAddress)
	}
	return nil
}

type replyEthernetIdentity struct {
	source      net.HardwareAddr
	destination net.HardwareAddr
	vlan        int
}

func (s *Stack) replyEthernet(pkt *Packet, device *config.Device) (replyEthernetIdentity, bool) {
	if pkt == nil {
		return replyEthernetIdentity{}, false
	}
	identity := replyEthernetIdentity{
		source:      s.replySourceMAC(pkt, device),
		destination: pkt.GetSourceMAC(),
		vlan:        pkt.VLAN,
	}
	return identity, len(identity.source) == SizeOfMac && len(identity.destination) == SizeOfMac
}

func (s *Stack) deviceOwnsIPv4(device *config.Device, ip net.IP) bool {
	address, ok := netip.AddrFromSlice(ip)
	if !ok || !address.Unmap().Is4() {
		return false
	}
	if owns, managed := s.stateDeviceOwnsIPv4(device, address.Unmap()); managed {
		return owns
	}
	if s.fabric != nil {
		return s.fabric.deviceOwnsIPv4(device, ip)
	}
	return slices.ContainsFunc(device.IPAddresses, func(candidate net.IP) bool {
		return candidate.Equal(ip)
	})
}

func (s *Stack) deviceOwnsIPv6(device *config.Device, ip net.IP) bool {
	if s.fabric != nil {
		return s.fabric.deviceOwnsIPv6(device, ip)
	}
	return slices.ContainsFunc(device.IPAddresses, ip.Equal)
}

func (s *Stack) allowDHCP() bool {
	return s.fabric == nil || len(s.fabric.attachmentDHCP) > 0
}

// Stop permanently transitions the protocol stack out of service.
func (s *Stack) Stop() {
	s.lifecycleMu.Lock()
	if !s.running.Load() {
		s.lifecycleMu.Unlock()
		return
	}
	s.running.Store(false)
	s.stopped = true
	s.lifecycleMu.Unlock()

	s.udpHandler.Stop()
	s.stopBehaviorTimelines()

	close(s.stopChan)
	s.notifications.Reset()
	// Unbounded, like the wait below: every worker returns on cancellation,
	// and a session stop that left one running would leak it.
	_ = s.workers.Stop(context.Background())
	s.wg.Wait()

	// The table describes who was attached to this session; the session is
	// over. Unlike the neighbour table it deliberately survives a config
	// reload, which changes the scenario but not who is plugged into it.
	s.observedClients.reset()
	s.receivedNotifications.reset()
	if s.fabric != nil && s.fabric.placement != nil {
		s.unplugPoolClients()
	}

	if s.debugConfig.GetGlobal() >= DebugLevelBasic {
		logging.Debugf("Protocol stack stopped")
	}
}

// Send enqueues pkt for transmission and reports whether it was accepted.
// It swallows the underlying error; callers that need the reason should use
// the internal send instead.
func (s *Stack) Send(pkt *Packet) bool {
	return s.send(pkt) == nil
}

func (s *Stack) send(pkt *Packet) error {
	s.lifecycleMu.RLock()
	if s.stopped {
		s.lifecycleMu.RUnlock()
		s.rejectSend(pkt, fabricRejectionStackStopped)
		return ErrStackStopped
	}
	select {
	case s.sendQueue <- pkt:
		s.lifecycleMu.RUnlock()
		return nil
	default:
		s.lifecycleMu.RUnlock()
		s.rejectSend(pkt, fabricRejectionSendQueueFull)
		if s.debugConfig.GetGlobal() >= DebugLevelInfo {
			logging.Debugf("Send queue full, dropping packet")
		}
		return ErrSendQueueFull
	}
}

// rejectSend counts a send that never reached the queue and, on a fabric
// stack, reports it to observers as a drop.
func (s *Stack) rejectSend(pkt *Packet, reason string) {
	rt := s.rejectFabric.Load()
	s.stats.mu.Lock()
	s.stats.RejectedSends++
	if rt != nil {
		s.stats.fabricDropLocked(reason)
	}
	s.stats.mu.Unlock()
	if rt == nil || pkt == nil {
		return
	}
	pkt.fabricTrace.IngressNetwork = rt.attachmentNetwork
	pkt.fabricTrace.PhysicalVLAN = rt.binding.AccessVLAN
	pkt.fabricTrace.RouteDecision = fabricRouteDecisionDropped
	pkt.fabricTrace.RejectionReason = reason
	s.notifyObservers("tx", pkt)
}

// SendRawPacket queues raw bytes as a packet for sending (untagged).
func (s *Stack) SendRawPacket(data []byte) error {
	return s.SendRawPacketVLAN(data, 0)
}

// SendRawPacketVLAN queues raw bytes as a packet, tagging it onto vlan (1..4094)
// so the reply lands on the same VLAN the request arrived on. vlan <= 0 sends
// untagged.
func (s *Stack) SendRawPacketVLAN(data []byte, vlan int) error {
	return s.sendRaw(data, vlan, false)
}

func (s *Stack) sendRaw(data []byte, vlan int, wiredOnly bool) error {
	s.mu.Lock()
	s.serialNumber++
	serialNum := s.serialNumber
	s.mu.Unlock()

	pkt := &Packet{
		Buffer:       data,
		Length:       len(data),
		SerialNumber: serialNum,
		VLAN:         vlan,
		wiredOnly:    wiredOnly,
	}

	return s.send(pkt)
}

// Config returns the configuration the stack is currently running.
//
// ReloadConfig replaces it, so this is the live view — unlike a config pointer
// captured when the session started, which goes stale the moment a device is
// added or removed (D13). Safe on a nil receiver so status paths can call it
// before a stack exists.
func (s *Stack) Config() *config.Config {
	if s == nil {
		return nil
	}
	s.configMu.RLock()
	defer s.configMu.RUnlock()

	return s.config
}

// GetDevices returns the device table.
func (s *Stack) GetDevices() *DeviceTable {
	return s.devices
}

// devicesFor returns the device table that should answer traffic tagged with
// vlan. In flat/untagged mode (segmentTables nil) every VLAN shares the one
// global table, exactly as before multi-VLAN segments existed. In segment
// mode each VLAN tag is its own isolated "demo": an untagged frame (vlan <= 0)
// normalizes to config.UntaggedTag so it can still match an explicit untagged
// segment, and a tag with no bound segment returns nil — callers (via the
// nil-safe DeviceTable methods) and decodePacket's confinement check both
// treat a nil table as "no devices for this VLAN".
func (s *Stack) devicesFor(vlan int) *DeviceTable {
	if s.segmentTables == nil {
		return s.devices
	}

	return s.segmentTables[segmentTag(vlan)]
}

// segmentTag is the segment a frame on vlan belongs to: an untagged frame
// decodes as a negative VLAN and belongs to the untagged segment, which a
// device carries as config.UntaggedTag.
func segmentTag(vlan int) int {
	if vlan < 0 {
		return config.UntaggedTag
	}
	return vlan
}

// AllDevices returns every device the stack knows about across all VLAN
// segments (or the single flat set when not running in segment mode). Used
// by discovery-protocol emitters, which advertise every device regardless of
// which segment it belongs to — each advertisement is already scoped to its
// own device's VLAN by the sender.
func (s *Stack) AllDevices() []*config.Device {
	if s.segmentTables == nil {
		return s.devices.GetAll()
	}

	all := make([]*config.Device, 0, len(s.segmentTables))
	for _, table := range s.segmentTables {
		all = append(all, table.GetAll()...)
	}

	return all
}

// ReloadConfig applies a new configuration to the running stack.
func (s *Stack) ReloadConfig(cfg *config.Config) error {
	if cfg == nil {
		return ErrNilConfig
	}
	s.reloadLifecycleMu.Lock()
	defer s.reloadLifecycleMu.Unlock()

	s.reloadMu.RLock()
	var replacementTopology *fabric.Topology
	if s.fabric != nil {
		report := fabric.Compile(cfg, s.fabric.binding.Binding)
		if !report.Safe {
			s.reloadMu.RUnlock()
			return fmt.Errorf("%w: %v", ErrUnsafeFabricReload, report.Diagnostics)
		}
		replacementTopology = &report.Topology
	}
	s.reloadMu.RUnlock()
	if err := ValidateConfiguredBehaviorTargets(cfg, replacementTopology); err != nil {
		return err
	}
	s.stopBehaviorTimelines()
	s.replaceConfig(cfg, replacementTopology)
	// After replaceConfig releases reloadMu: the runner applies the phases due
	// at the start through the public fault setters, which take it for reading.
	s.startBehaviorTimelines()

	return nil
}

// replaceConfig swaps in cfg under the reload write lock.
func (s *Stack) replaceConfig(cfg *config.Config, replacementTopology *fabric.Topology) {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()

	// A delayed answer belongs to a device of the old scenario.
	s.udpHandler.replies.clear()
	s.initializeDevices(cfg)
	s.vlanMode = configUsesVLANs(cfg)
	if replacementTopology != nil {
		s.configureDeviceStates(replacementTopology)
		s.fabric = newFabricRuntime(replacementTopology, cfg)
		s.rejectFabric.Store(s.fabric)
		s.fabric.bindDeviceStates(s.deviceStates)
		s.fabric.bindCabling(s.cabling.Graph)
		s.configureRelayedDHCP()
	} else {
		s.configureDeviceStates(nil)
	}

	// A reload rebuilds every device store from scratch, so the authored
	// conditions have to be re-armed or the running scenario would quietly
	// stop matching its own configuration.
	s.applyAuthoredFaults(cfg)

	if s.neighbors != nil {
		s.neighbors.reset()
	}

	if s.debugConfig.GetGlobal() >= DebugLevelBasic {
		logging.Debugf("Protocol stack reloaded (%d devices)", len(cfg.Devices))
	}
	s.configureBehaviorTimelines(cfg)
}

// GetStats returns current statistics (copy without mutex), including the
// transport's link-layer loss counters when it reports any.
func (s *Stack) GetStats() Statistics {
	dropped, ifDropped := s.transportDrops()

	s.stats.mu.RLock()
	defer s.stats.mu.RUnlock()

	// Return copy of data without mutex
	return Statistics{
		PacketsDropped:         dropped,
		PacketsIfDropped:       ifDropped,
		PacketsReceived:        s.stats.PacketsReceived,
		PacketsSent:            s.stats.PacketsSent,
		ARPRequests:            s.stats.ARPRequests,
		ARPReplies:             s.stats.ARPReplies,
		ICMPRequests:           s.stats.ICMPRequests,
		ICMPReplies:            s.stats.ICMPReplies,
		DNSQueries:             s.stats.DNSQueries,
		DHCPRequests:           s.stats.DHCPRequests,
		DHCPOffers:             s.stats.DHCPOffers,
		DHCPAcks:               s.stats.DHCPAcks,
		SNMPQueries:            s.stats.SNMPQueries,
		Errors:                 s.stats.Errors,
		RejectedSends:          s.stats.RejectedSends,
		FabricForwarded:        s.stats.FabricForwarded,
		FabricDrops:            s.stats.FabricDrops,
		FabricDropReasons:      maps.Clone(s.stats.FabricDropReasons),
		UDPProxyOverloadDrops:  s.stats.UDPProxyOverloadDrops,
		UnlistedNeighborFrames: s.stats.UnlistedNeighborFrames,
		UnlistedClientFrames:   s.stats.UnlistedClientFrames,
		AirOutsideRefused:      s.stats.AirOutsideRefused,
	}
}

// transportDrops reads the link layer's loss counters. A transport that keeps
// none, or one whose handle has already closed, contributes zero — a stats
// read must not fail because the counters are unavailable.
func (s *Stack) transportDrops() (uint64, uint64) {
	reporter, ok := s.capture.(TransportStats)
	if !ok {
		return 0, 0
	}

	stats, err := reporter.Stats()
	if err != nil {
		return 0, 0
	}

	return stats.PacketsDropped, stats.PacketsIfDropped
}

func (s *Stack) recordUDPProxyOverloadDrop() {
	s.stats.mu.Lock()
	s.stats.UDPProxyOverloadDrops++
	s.stats.mu.Unlock()
}

// IncrementStat bumps the named counter (one of "arp_requests",
// "arp_replies", "icmp_requests", "icmp_replies", "dns_queries",
// "dhcp_requests", "dhcp_offers", or "dhcp_acks") in the stack's Statistics snapshot. Unrecognized names
// are silently ignored.
func (s *Stack) IncrementStat(stat string) {
	s.stats.mu.Lock()
	defer s.stats.mu.Unlock()

	switch stat {
	case "arp_requests":
		s.stats.ARPRequests++
	case "arp_replies":
		s.stats.ARPReplies++
	case "icmp_requests":
		s.stats.ICMPRequests++
	case "icmp_replies":
		s.stats.ICMPReplies++
	case "dns_queries":
		s.stats.DNSQueries++
	case "dhcp_requests":
		s.stats.DHCPRequests++
	case "dhcp_offers":
		s.stats.DHCPOffers++
	case "dhcp_acks":
		s.stats.DHCPAcks++
	}
}

// GetDebugLevel returns the current global debug level.
func (s *Stack) GetDebugLevel() int {
	return s.debugConfig.GetGlobal()
}

// GetProtocolDebugLevel returns the debug level for a specific protocol.
func (s *Stack) GetProtocolDebugLevel(protocol string) int {
	return s.debugConfig.GetProtocolLevel(protocol)
}

// GetDebugConfig returns the debug configuration.
func (s *Stack) GetDebugConfig() *logging.DebugConfig {
	return s.debugConfig
}

// GetDNSHandler returns the DNS handler for configuration.
func (s *Stack) GetDNSHandler() *DNSHandler {
	return s.dnsHandler
}

func (s *Stack) currentConfig() *config.Config {
	s.configMu.RLock()
	defer s.configMu.RUnlock()

	return s.config
}

// GetNeighbors returns a snapshot of the current neighbor table.
func (s *Stack) GetNeighbors() []NeighborRecord {
	if s.neighbors == nil {
		return nil
	}

	return s.neighbors.list()
}

// SetCaptureFilter sets a BPF filter on the underlying capture engine.
func (s *Stack) SetCaptureFilter(filter string) error {
	if s.capture == nil {
		return errors.New("capture engine not initialized")
	}

	return s.capture.SetFilter(filter)
}

// CaptureFilter returns the currently active BPF filter expression.
func (s *Stack) CaptureFilter() string {
	if s.capture == nil {
		return ""
	}

	return s.capture.Filter()
}
