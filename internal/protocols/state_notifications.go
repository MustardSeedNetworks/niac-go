package protocols

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

const (
	snmpCentisecond             = 10 * time.Millisecond
	syslogPort                  = 514
	maxPendingNeighborDatagrams = 64
	maxPendingNeighborTotal     = 256
	notificationNeighborRetries = 4
	notificationNeighborRetry   = 500 * time.Millisecond
	notificationNeighborTTL     = 5 * time.Minute
)

// errNeighborQueueFull says that too much waits for an address already. The log
// names a receiver that does not answer for its address.
var errNeighborQueueFull = errors.New("no room to wait for the hardware address")

type datagramSender interface {
	Send(device *config.Device, vlan int, address string, sourcePort uint16, payload []byte) error
}

type notificationNeighborKey struct {
	vlan    int
	address netip.Addr
}

type notificationNeighbor struct {
	mac       net.HardwareAddr
	expiresAt time.Time
}

type pendingNotification struct {
	originDevice                   *config.Device
	originInterface, originNetwork string
	egressDevice                   *config.Device
	// ttl is the origin device's IPv4 TTL, kept because a routed
	// notification forgets its origin before it is emitted. Fabric egress
	// decrements it per router crossed.
	ttl                         uint8
	vlan                        int
	source, destination         netip.Addr
	neighborSource              netip.Addr
	routed                      bool
	sourcePort, destinationPort uint16
	payload                     []byte
	// flows marks exported flows, which wait for a neighbor on their own budget.
	flows bool
	// expires is when a datagram is too old to send. Most never are.
	expires time.Time
}

type notificationNeighborResolution struct {
	notifications  []pendingNotification
	refreshVersion uint64
	hostPackets    []*Packet
	attempts       int
	timer          *time.Timer
}

type stackDatagramSender struct {
	stack     *Stack
	mu        sync.Mutex
	neighbors map[notificationNeighborKey]notificationNeighbor
	pending   map[notificationNeighborKey]*notificationNeighborResolution
	// unanswered holds the receivers already reported as not answering. A
	// device that exports flows asks for its collector again and again.
	unanswered map[notificationNeighborKey]bool
	now        func() time.Time
}

func newStackDatagramSender(stack *Stack) *stackDatagramSender {
	return &stackDatagramSender{
		stack: stack, neighbors: make(map[notificationNeighborKey]notificationNeighbor),
		pending:    make(map[notificationNeighborKey]*notificationNeighborResolution),
		unanswered: make(map[notificationNeighborKey]bool),
		now:        time.Now,
	}
}

type serializableNetworkLayer interface {
	gopacket.NetworkLayer
	gopacket.SerializableLayer
}

func (s *stackDatagramSender) Send(
	device *config.Device,
	vlan int,
	address string,
	sourcePort uint16,
	payload []byte,
) error {
	return s.sendDatagram(device, vlan, address, sourcePort, payload, false, time.Time{})
}

// flowDatagramSender sends flows the way notifications go.
type flowDatagramSender struct{ *stackDatagramSender }

func (s flowDatagramSender) Send(
	device *config.Device,
	vlan int,
	address string,
	sourcePort uint16,
	payload []byte,
) error {
	return s.sendDatagram(device, vlan, address, sourcePort, payload, true, time.Time{})
}

// sampleDatagramSender sends like flowDatagramSender, but not late.
type sampleDatagramSender struct{ *stackDatagramSender }

func (s sampleDatagramSender) Send(
	device *config.Device,
	vlan int,
	address string,
	sourcePort uint16,
	payload []byte,
) error {
	return s.sendDatagram(device, vlan, address, sourcePort, payload, true, s.now().Add(sampleWait))
}

func (s *stackDatagramSender) sendDatagram(
	device *config.Device,
	vlan int,
	address string,
	sourcePort uint16,
	payload []byte,
	flows bool,
	expires time.Time,
) error {
	vlan = s.notificationWireVLAN(vlan)
	destination, port, err := parseNotificationReceiver(address)
	if err != nil {
		return err
	}
	return s.sendNotificationIntent(pendingNotification{
		originDevice: device, vlan: vlan, destination: destination,
		sourcePort: sourcePort, destinationPort: port, payload: append([]byte(nil), payload...),
		flows: flows, expires: expires,
	}, false)
}

func (s *stackDatagramSender) notificationEgress(
	device *config.Device,
	source netip.Addr,
	destination netip.Addr,
	target netip.Addr,
	vlan int,
) (*config.Device, netip.Addr, netip.Addr, bool) {
	if s.stack.fabric == nil {
		return device, source, target, false
	}
	nextHop := s.notificationTargetDevice(vlan, target)
	egress, found := s.stack.fabric.notificationEgress(nextHop, destination)
	if !found {
		return device, source, target, false
	}
	return egress.device, egress.source, egress.target, true
}

func (s *stackDatagramSender) notificationWireVLAN(vlan int) int {
	if s.stack.fabric != nil && !s.stack.fabric.binding.WireTagged {
		return config.UntaggedTag
	}
	if vlan < config.UntaggedTag {
		return config.UntaggedTag
	}
	return vlan
}

func parseNotificationReceiver(address string) (netip.Addr, uint16, error) {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return netip.Addr{}, 0, fmt.Errorf("parse UDP receiver: %w", err)
	}
	destination, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, 0, fmt.Errorf("parse UDP receiver address: %w", err)
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil || port == 0 {
		return netip.Addr{}, 0, fmt.Errorf("parse UDP receiver port %q", portText)
	}
	return destination.Unmap(), uint16(port), nil
}

func notificationSnapshotRoute(snapshot devicestate.Snapshot, destination netip.Addr) (netip.Addr, netip.Addr) {
	source, bestBits := notificationConnectedSource(snapshot.Network.Interfaces, destination)
	route := notificationStaticRoute(snapshot.Network.Routes, destination, bestBits)
	if route.NextHop.IsValid() {
		routeSource := notificationRouteSource(snapshot.Network.Interfaces, route, destination)
		if routeSource.IsValid() {
			return routeSource, route.NextHop
		}
		return netip.Addr{}, netip.Addr{}
	}
	if source.IsValid() {
		return source, destination
	}
	if !hasNotificationSubnet(snapshot.Network.Interfaces, destination) {
		for _, iface := range snapshot.Network.Interfaces {
			if iface.AdminUp && iface.OperUp && iface.Address.IsValid() &&
				iface.Address.Addr().Is4() == destination.Is4() && !notificationFaultedInterface(snapshot, iface.Name) {
				return iface.Address.Addr(), destination
			}
		}
	}
	return netip.Addr{}, netip.Addr{}
}

func notificationConnectedSource(
	interfaces []devicestate.Interface,
	destination netip.Addr,
) (netip.Addr, int) {
	bestBits := -1
	var source netip.Addr
	for _, iface := range interfaces {
		if iface.AdminUp && iface.OperUp && iface.Address.IsValid() &&
			iface.Address.Addr().Is4() == destination.Is4() && iface.Address.Contains(destination) &&
			iface.Address.Bits() > bestBits {
			bestBits, source = iface.Address.Bits(), iface.Address.Addr()
		}
	}
	return source, bestBits
}

func notificationStaticRoute(
	routes []devicestate.Route,
	destination netip.Addr,
	bestBits int,
) devicestate.Route {
	var route devicestate.Route
	for _, candidate := range routes {
		if candidate.NextHop.IsValid() && candidate.Destination.Contains(destination) &&
			candidate.Destination.Bits() > bestBits {
			bestBits, route = candidate.Destination.Bits(), candidate
		}
	}
	return route
}

func notificationRouteSource(
	interfaces []devicestate.Interface,
	route devicestate.Route,
	destination netip.Addr,
) netip.Addr {
	for _, iface := range interfaces {
		if iface.Name == route.Via && iface.AdminUp && iface.OperUp && iface.Address.IsValid() &&
			iface.Address.Addr().Is4() == destination.Is4() {
			return iface.Address.Addr()
		}
	}
	return netip.Addr{}
}

func hasNotificationSubnet(interfaces []devicestate.Interface, destination netip.Addr) bool {
	for _, iface := range interfaces {
		if iface.AdminUp && iface.OperUp && iface.Address.IsValid() &&
			iface.Address.Addr().Is4() == destination.Is4() &&
			iface.Address.Bits() < iface.Address.Addr().BitLen() {
			return true
		}
	}
	return false
}

func (s *stackDatagramSender) notificationDestinationMAC(
	device *config.Device,
	vlan int,
	destination netip.Addr,
	target netip.Addr,
) (net.HardwareAddr, error) {
	if !target.IsValid() {
		return nil, fmt.Errorf("device %q has no route to notification receiver %s", device.Name, destination)
	}
	if resolved := s.notificationTargetDevice(vlan, target); resolved != nil &&
		len(resolved.MACAddress) == SizeOfMac {
		return resolved.MACAddress, nil
	}
	return s.learnedNeighborMAC(vlan, target), nil
}

func (s *stackDatagramSender) learnedNeighborMAC(vlan int, target netip.Addr) net.HardwareAddr {
	key := newNotificationNeighborKey(vlan, target)
	s.mu.Lock()
	neighbor, found := s.neighbors[key]
	if found && !s.now().Before(neighbor.expiresAt) {
		delete(s.neighbors, key)
		found = false
	}
	s.mu.Unlock()
	if !found {
		return nil
	}
	return append(net.HardwareAddr(nil), neighbor.mac...)
}

func (s *stackDatagramSender) resolveNeighbor(notification pendingNotification, target netip.Addr) error {
	return s.queueNotificationNeighbor(notification, target, false)
}

func (s *stackDatagramSender) queueNotificationNeighbor(
	notification pendingNotification, target netip.Addr, reloadHeld bool,
) error {
	s.stack.lifecycleMu.RLock()
	if s.stack.stopped {
		s.stack.lifecycleMu.RUnlock()
		return ErrStackStopped
	}
	key := newNotificationNeighborKey(notification.vlan, target)
	s.mu.Lock()
	resolution := s.pending[key]
	if s.neighborQueueFull(resolution, notification.flows) {
		s.mu.Unlock()
		s.stack.lifecycleMu.RUnlock()
		return fmt.Errorf("%w for %s", errNeighborQueueFull, target)
	}
	if resolution != nil {
		resolution.notifications = append(resolution.notifications, notification)
		s.mu.Unlock()
		s.stack.lifecycleMu.RUnlock()
		return nil
	}
	s.pending[key] = &notificationNeighborResolution{
		notifications: []pendingNotification{notification},
	}
	s.mu.Unlock()
	s.stack.lifecycleMu.RUnlock()
	s.probeNeighborWithLock(key, reloadHeld)
	return nil
}

func (s *stackDatagramSender) probeNeighbor(key notificationNeighborKey) {
	s.probeNeighborWithLock(key, false)
}

func (s *stackDatagramSender) probeNeighborWithLock(key notificationNeighborKey, reloadHeld bool) {
	s.mu.Lock()
	resolution := s.pending[key]
	s.mu.Unlock()
	s.sendNeighborProbe(key, resolution, reloadHeld)
}

func (s *stackDatagramSender) probeNeighborResolution(
	key notificationNeighborKey,
	resolution *notificationNeighborResolution,
) {
	s.sendNeighborProbe(key, resolution, false)
}

func (s *stackDatagramSender) sendNeighborProbe(
	key notificationNeighborKey,
	resolution *notificationNeighborResolution,
	reloadHeld bool,
) {
	s.mu.Lock()
	if resolution == nil || s.pending[key] != resolution {
		s.mu.Unlock()
		return
	}
	if resolution.attempts >= notificationNeighborRetries {
		delete(s.pending, key)
		reported := s.unanswered[key]
		if len(resolution.notifications) > 0 {
			s.unanswered[key] = true
		}
		s.mu.Unlock()
		if !reported {
			slog.Warn("notification neighbor resolution timed out", "target", key.address, "vlan", key.vlan)
		}
		return
	}
	resolution.attempts++
	s.mu.Unlock()
	notification, current := s.currentNeighborProbe(key, resolution, reloadHeld)
	if !current {
		return
	}

	frame, err := s.neighborProbeFrame(notification, key.address)
	if err != nil {
		s.mu.Lock()
		if s.pending[key] == resolution {
			delete(s.pending, key)
		}
		s.mu.Unlock()
		slog.Warn("build notification neighbor probe", "target", key.address, "error", err)
		return
	}
	s.queueFrame(notification.egressDevice, notification.vlan, frame)

	s.mu.Lock()
	if current := s.pending[key]; current == resolution {
		current.timer = time.AfterFunc(notificationNeighborRetry, func() { s.retryNeighborResolution(key, resolution) })
	}
	s.mu.Unlock()
}

func (s *stackDatagramSender) neighborProbeFrame(
	notification pendingNotification,
	target netip.Addr,
) ([]byte, error) {
	if target.Is4() {
		zeroMAC := net.HardwareAddr{0, 0, 0, 0, 0, 0}
		return serializeARPPacket(
			&layers.Ethernet{
				SrcMAC:       notification.egressDevice.MACAddress,
				DstMAC:       net.HardwareAddr{0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
				EthernetType: layers.EthernetTypeARP,
			},
			buildARPLayer(
				layers.ARPRequest,
				notification.egressDevice.MACAddress,
				net.IP(notification.neighborSource.AsSlice()),
				zeroMAC, net.IP(target.AsSlice()),
			),
		)
	}
	return serializeNeighborSolicitation(
		notification.egressDevice.MACAddress,
		notification.neighborSource,
		target,
	)
}

func serializeNeighborSolicitation(sourceMAC net.HardwareAddr, source, target netip.Addr) ([]byte, error) {
	targetBytes := target.As16()
	destinationBytes := [16]byte{0xff, 0x02}
	destinationBytes[11], destinationBytes[12] = 0x01, 0xff
	copy(destinationBytes[13:], targetBytes[13:])
	destination := netip.AddrFrom16(destinationBytes)
	ipv6 := &layers.IPv6{
		Version: icmpv6IPv6Version, HopLimit: icmpv6NDPHopLimit, NextHeader: layers.IPProtocolICMPv6,
		SrcIP: source.AsSlice(), DstIP: destination.AsSlice(),
	}
	icmp := &layers.ICMPv6{TypeCode: layers.CreateICMPv6TypeCode(ICMPv6TypeNeighborSolicitation, 0)}
	if err := icmp.SetNetworkLayerForChecksum(ipv6); err != nil {
		return nil, fmt.Errorf("set neighbor solicitation checksum: %w", err)
	}
	payload := make([]byte, icmpv6NAPayloadSize-icmpv6Uint32Size)
	copy(payload[4:20], targetBytes[:])
	payload[20], payload[21] = ICMPv6OptSourceLinkAddr, 1
	copy(payload[22:], sourceMAC)
	buffer := gopacket.NewSerializeBuffer()
	err := gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true},
		&layers.Ethernet{
			SrcMAC:       sourceMAC,
			DstMAC:       net.HardwareAddr{0x33, 0x33, 0xff, targetBytes[13], targetBytes[14], targetBytes[15]},
			EthernetType: layers.EthernetTypeIPv6,
		},
		ipv6, icmp, gopacket.Payload(payload))
	if err != nil {
		return nil, fmt.Errorf("serialize neighbor solicitation: %w", err)
	}
	return buffer.Bytes(), nil
}

func (s *stackDatagramSender) observeNeighbor(vlan int, address netip.Addr, mac net.HardwareAddr) {
	if len(mac) != SizeOfMac {
		return
	}
	key := newNotificationNeighborKey(vlan, address)
	s.mu.Lock()
	resolution := s.pending[key]
	if resolution != nil && resolution.timer != nil {
		resolution.timer.Stop()
	}
	s.neighbors[key] = notificationNeighbor{
		mac:       append(net.HardwareAddr(nil), mac...),
		expiresAt: s.now().Add(notificationNeighborTTL),
	}
	delete(s.pending, key)
	delete(s.unanswered, key)
	s.mu.Unlock()
	if resolution == nil {
		return
	}
	for _, packet := range resolution.hostPackets {
		if err := s.stack.send(packet); err != nil {
			slog.Debug("resolved host packet rejected", "error", err)
		}
	}
	for _, notification := range resolution.notifications {
		if notification.originDevice != nil {
			if err := s.sendNotificationIntent(notification, true); err != nil {
				slog.Debug("resolved notification intent rejected", "error", err)
			}
			continue
		}
		if err := s.emitNotification(notification, mac); err != nil {
			slog.Warn("send resolved management notification", "receiver", notification.destination, "error", err)
		}
	}
}

func newNotificationNeighborKey(vlan int, address netip.Addr) notificationNeighborKey {
	if vlan < config.UntaggedTag {
		vlan = config.UntaggedTag
	}
	return notificationNeighborKey{vlan: vlan, address: address}
}

func (s *stackDatagramSender) reset() {
	s.mu.Lock()
	for _, resolution := range s.pending {
		if resolution.timer != nil {
			resolution.timer.Stop()
		}
	}
	clear(s.neighbors)
	clear(s.pending)
	clear(s.unanswered)
	s.mu.Unlock()
}

func (s *stackDatagramSender) notificationTargetDevice(vlan int, target netip.Addr) *config.Device {
	if target.Is4() {
		if devices := s.stack.devicesForStateIPv4(vlan, net.IP(target.AsSlice())); len(devices) > 0 {
			return devices[0]
		}
		return nil
	}
	if devices := s.stack.devicesFor(vlan).GetByIP(net.IP(target.AsSlice())); len(devices) > 0 {
		return devices[0]
	}
	return nil
}

func (s *stackDatagramSender) emitNotification(
	notification pendingNotification,
	destinationMAC net.HardwareAddr,
) error {
	if !notification.expires.IsZero() && s.now().After(notification.expires) {
		return nil
	}
	egressDevice, vlan := notification.egressDevice, notification.vlan
	source, destination := notification.source, notification.destination
	buffer := gopacket.NewSerializeBuffer()
	udp := &layers.UDP{
		SrcPort: layers.UDPPort(notification.sourcePort), DstPort: layers.UDPPort(notification.destinationPort),
	}
	var network serializableNetworkLayer
	etherType := layers.EthernetTypeIPv4
	if source.Is4() {
		network = &layers.IPv4{
			Version: ipIPv4Version, IHL: ipIPv4IHL, TTL: notification.ttl, Protocol: layers.IPProtocolUDP,
			SrcIP: source.AsSlice(), DstIP: destination.AsSlice(),
		}
	} else {
		etherType = layers.EthernetTypeIPv6
		network = &layers.IPv6{
			Version: icmpv6IPv6Version, HopLimit: icmpv6DefaultHopLimit, NextHeader: layers.IPProtocolUDP,
			SrcIP: source.AsSlice(), DstIP: destination.AsSlice(),
		}
	}
	if err := udp.SetNetworkLayerForChecksum(network); err != nil {
		return fmt.Errorf("set notification checksum: %w", err)
	}
	err := gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true},
		&layers.Ethernet{SrcMAC: egressDevice.MACAddress, DstMAC: destinationMAC, EthernetType: etherType},
		network, udp, gopacket.Payload(notification.payload))
	if err != nil {
		return fmt.Errorf("serialize management notification: %w", err)
	}
	packet := s.framePacket(egressDevice, vlan, buffer.Bytes())
	if notification.routed {
		packet.fabricTrace.PhysicalVLAN = s.stack.fabric.binding.AccessVLAN
		packet.fabricTrace.RouteDecision = fabricRouteDecisionForwarded
		packet.fabricTrace.EgressNetwork = s.stack.fabric.attachmentNetwork
		s.stack.stats.mu.Lock()
		s.stack.stats.FabricForwarded++
		s.stack.stats.mu.Unlock()
	}
	s.stack.Send(packet)
	return nil
}

func (s *stackDatagramSender) queueFrame(device *config.Device, vlan int, frame []byte) {
	s.stack.Send(s.framePacket(device, vlan, frame))
}

func (s *stackDatagramSender) framePacket(device *config.Device, vlan int, frame []byte) *Packet {
	s.stack.mu.Lock()
	s.stack.serialNumber++
	serial := s.stack.serialNumber
	s.stack.mu.Unlock()
	return &Packet{
		Buffer: append([]byte(nil), frame...), Length: len(frame), SerialNumber: serial,
		Device: device, VLAN: vlan,
	}
}

type stateNotificationRegistration struct {
	device         *config.Device
	store          *devicestate.Store
	interfaceIndex func(string) (int, bool)
	vlan           int
	cursor         uint64
	uptime         func() uint32
	recovered      bool
}

type stateNotificationManager struct {
	mu            sync.Mutex
	wake          chan struct{}
	registrations map[*config.Device]*stateNotificationRegistration
	sender        datagramSender
	started       time.Time
	coldStarts    sync.Once
	// informs tracks notifications awaiting acknowledgement. Nil disables
	// inform retry, which is what a manager built without a stack gets.
	informs *informTracker
	// stack resolves a device's SNMPv3 engine when a notification is sent at
	// v3. Nil in tests that drive the manager with a fake sender.
	stack *Stack
}

func newStateNotificationManager(stack *Stack) *stateNotificationManager {
	return &stateNotificationManager{
		wake: make(chan struct{}, 1), registrations: make(map[*config.Device]*stateNotificationRegistration),
		sender: newStackDatagramSender(stack), started: time.Now(),
		informs: newInformTracker(), stack: stack,
	}
}

func (m *stateNotificationManager) Register(
	device *config.Device,
	store *devicestate.Store,
	interfaceIndex func(string) (int, bool),
	vlan int,
) {
	if !notificationsEnabled(device) || store == nil {
		return
	}
	store.SetChangeSignal(m.wake)
	var uptime func() uint32
	if group := m.stack.getSNMPAgents(device); group != nil && group.baseAgent != nil {
		uptime = group.baseAgent.UptimeTicks
	}
	m.mu.Lock()
	m.registrations[device] = &stateNotificationRegistration{
		device: device, store: store, interfaceIndex: interfaceIndex, vlan: vlan, uptime: uptime,
	}
	m.mu.Unlock()
}

func notificationsEnabled(device *config.Device) bool {
	return device != nil && ((device.SyslogConfig != nil && device.SyslogConfig.Enabled) ||
		(device.STPConfig != nil && device.STPConfig.Enabled) ||
		(device.SNMPConfig.Traps != nil && device.SNMPConfig.Traps.Enabled))
}

// skipRestoredHistory advances every registration past the events its store
// already holds. Recovery restores a device's event history verbatim, and the
// dispatcher would otherwise send the whole of it as traps -- re-announcing a
// link-down the manager already reported before the crash, to an NMS that
// still has it. The events stay readable as history; only their notification
// is withheld.
func (m *stateNotificationManager) skipRestoredHistory() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, registration := range m.registrations {
		registration.cursor = registration.store.Version()
		registration.recovered = true
	}
}

func (m *stateNotificationManager) Reset() {
	m.mu.Lock()
	for _, registration := range m.registrations {
		registration.store.SetChangeSignal(nil)
	}
	m.registrations = make(map[*config.Device]*stateNotificationRegistration)
	m.mu.Unlock()
	// Outstanding inform retries go with the registrations: a stopped stack
	// that keeps resending is sending into a network it no longer has.
	m.stopInforms()
	if sender, ok := m.sender.(*stackDatagramSender); ok {
		sender.reset()
	}
}

func (m *stateNotificationManager) observeNeighbor(vlan int, address netip.Addr, mac net.HardwareAddr) {
	if sender, ok := m.sender.(*stackDatagramSender); ok {
		sender.observeNeighbor(vlan, address, mac)
	}
}

// Run dispatches device events as notifications until ctx ends. Cold-start
// traps go out on the first run only: a supervised restart of this loop is
// not a reboot of the simulated devices.
func (m *stateNotificationManager) Run(ctx context.Context) error {
	m.coldStarts.Do(m.sendColdStarts)
	m.dispatchPending()
	for {
		select {
		case <-m.wake:
			m.dispatchPending()
		case <-ctx.Done():
			return nil
		}
	}
}

func (m *stateNotificationManager) dispatchPending() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, registration := range m.registrations {
		events, complete := registration.store.EventsAfter(registration.cursor)
		if !complete {
			slog.Warn("device event history gap", "device", registration.device.Name,
				"cursor", registration.cursor, "oldestVersion", events[0].Version)
		}
		for _, event := range events {
			m.sendEvent(registration.device, event)
			registration.cursor = event.Version
		}
	}
}

func (m *stateNotificationManager) sendColdStarts() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, registration := range m.registrations {
		traps := registration.device.SNMPConfig.Traps
		if registration.recovered || traps == nil || traps.ColdStart == nil || !traps.ColdStart.Enabled ||
			!traps.ColdStart.OnStartup {
			continue
		}
		m.sendTrap(registration.device, snmp.OIDColdStart, nil, registration.store.Snapshot().Version)
	}
}

func (m *stateNotificationManager) sendTrap(
	device *config.Device,
	oid string,
	variables []gosnmp.SnmpPDU,
	version uint64,
) {
	traps := device.SNMPConfig.Traps
	if traps == nil || !traps.Enabled {
		return
	}
	community := traps.Community
	if community == "" {
		community = config.DefaultSNMPCommunity
	}
	uptime := m.notificationUptime(device)
	requestID := safeconv.Uint32FromUint64(version)
	vars := []gosnmp.SnmpPDU{
		{Name: ".1.3.6.1.2.1.1.3.0", Type: gosnmp.TimeTicks, Value: uptime},
		{Name: ".1.3.6.1.6.3.1.1.4.1.0", Type: gosnmp.ObjectIdentifier, Value: oid},
	}
	vars = append(vars, variables...)
	vars = append(vars, m.trapIdentityVariables(device)...)

	// An inform is acknowledged, so a dropped one is visible and resent; a trap
	// is fire-and-forget. The PDU type is the only difference on the wire.
	pduType := gosnmp.SNMPv2Trap
	if traps.Inform {
		pduType = gosnmp.InformRequest
	}

	payload, err := m.marshalNotification(device, traps, community, pduType, requestID, vars)
	if err != nil {
		slog.Warn("marshal SNMP notification", "device", device.Name, "error", err)

		return
	}

	for _, receiver := range traps.Receivers {
		target := normalizeReceiver(receiver, snmp.DefaultSNMPTrapPort)
		// Tracked before it is sent: a simulated receiver acknowledges it
		// during the send, and an acknowledgement for an inform nobody is
		// waiting on is discarded.
		if traps.Inform {
			m.trackInform(device, traps, target, requestID, payload)
		}
		m.send(device, target, snmp.DefaultSNMPTrapPort, payload)
	}
}

// marshalNotification encodes the notification at the configured version.
//
// v2c carries the community string in the clear, so a manager configured for
// v3-only rejects it outright and a device that can only send v2c is silent to
// that manager. v3 is authenticated, and encrypted when the user has a privacy
// protocol.
func (m *stateNotificationManager) marshalNotification(
	device *config.Device,
	traps *config.TrapConfig,
	community string,
	pduType gosnmp.PDUType,
	requestID uint32,
	vars []gosnmp.SnmpPDU,
) ([]byte, error) {
	if traps.Version == trapVersion3 {
		engine := m.v3Engine(device)
		if engine == nil {
			return nil, fmt.Errorf("%w: device %s has traps version v3", snmp.ErrV3Disabled, device.Name)
		}

		return engine.MarshalNotification(traps.SecurityUser, pduType, requestID, vars)
	}

	packet := &gosnmp.SnmpPacket{
		Version: gosnmp.Version2c, Community: community, PDUType: pduType,
		RequestID: requestID, Variables: vars,
	}
	payload, err := packet.MarshalMsg()
	if err != nil {
		return nil, fmt.Errorf("marshal v2c notification: %w", err)
	}

	return payload, nil
}

// trapVersion3 is the configured value that selects SNMPv3 notifications.
const trapVersion3 = "v3"

func (m *stateNotificationManager) trapIdentityVariables(device *config.Device) []gosnmp.SnmpPDU {
	registration := m.registrations[device]
	if registration == nil {
		return nil
	}
	snapshot := registration.store.Snapshot()
	variables := []gosnmp.SnmpPDU{{
		Name: ".1.3.6.1.2.1.1.5.0", Type: gosnmp.OctetString, Value: snapshot.Identity.Hostname,
	}}
	for _, iface := range snapshot.Network.Interfaces {
		if iface.Address.IsValid() && iface.Address.Addr().Is4() {
			return append(variables, gosnmp.SnmpPDU{
				Name: ".1.3.6.1.6.3.18.1.3.0", Type: gosnmp.IPAddress,
				Value: iface.Address.Addr().String(),
			})
		}
	}
	return variables
}

func (m *stateNotificationManager) send(
	device *config.Device,
	receiver string,
	sourcePort uint16,
	payload []byte,
) {
	registration := m.registrations[device]
	if registration == nil {
		return
	}
	if err := m.sender.Send(device, registration.vlan, receiver, sourcePort, payload); err != nil {
		slog.Warn("send management notification", "receiver", receiver, "error", err)
	}
}

func (m *stateNotificationManager) hostname(device *config.Device) string {
	registration := m.registrations[device]
	if registration == nil {
		return device.Name
	}
	return registration.store.Snapshot().Identity.Hostname
}

func normalizeReceiver(receiver string, defaultPort int) string {
	if _, _, err := net.SplitHostPort(receiver); err == nil {
		return receiver
	}
	return net.JoinHostPort(receiver, strconv.Itoa(defaultPort))
}

// v3Engine returns the device's SNMPv3 authoritative engine, which is also its
// notification originator, or nil when v3 is not configured on it.
func (m *stateNotificationManager) v3Engine(device *config.Device) *snmp.V3Engine {
	if m.stack == nil {
		return nil
	}

	return m.stack.deviceV3Engine(device)
}
