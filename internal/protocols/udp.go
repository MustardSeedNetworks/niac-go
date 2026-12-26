package protocols

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// Well-known UDP ports.
const (
	UDPPortDNS   = 53
	UDPPortDHCP  = 67
	UDPPortDHCPC = 68
	UDPPortSNMP  = 161
	// UDPPortSNMPTrap is where a notification receiver listens, and so where
	// the acknowledgement of an inform NIAC sent comes back to.
	UDPPortSNMPTrap = 162
	UDPPortDHCPv6   = 547
)

// UDP internal constants.
const (
	udpBroadcastOctet = 255  // Broadcast IP octet (255.255.255.255)
	udpProxyTimeoutS  = 30   // Proxy timeout in seconds
	udpProxyBufSize   = 1500 // Proxy buffer size (MTU)
	// A fixed process-local limit prevents map_to_ip bursts from exhausting
	// sockets and goroutines while keeping independent devices responsive.
	udpProxyConcurrencyLimit = 64
)

// IP protocol constants for UDP handler.
const (
	udpIPv4Version = 4 // IPv4 version field
	udpIPv4IHL     = 5 // IPv4 header length (5 = 20 bytes)
)

// UDP reflector constants. The reflector echoes two families of probe: NetAlly
// probes carrying one of the signatures below reflectorSigOffset bytes into the
// UDP payload (matching niac-java Udp.reflect: signatureIdx = udpDataIdx + 5),
// and Stem test-master frames carrying one of the stemSignatures at offset 0.
const (
	reflectorSigOffset = 5 // Signature starts 5 bytes into the UDP payload

	// reflectorWiggleIPPrec toggles the IP-precedence bit; reflectorWiggleDSCP
	// toggles the bottom two DSCP bits. The reflected packet's ToS is XORed
	// with one of these so the tester can confirm the round trip preserved (or
	// deliberately altered) DiffServ marking.
	reflectorWiggleIPPrec = 0x01
	reflectorWiggleDSCP   = 0x03

	// reflectorSigData and reflectorSigProbe are the 8-byte magic strings that
	// mark a reflector probe. A payload matching either at reflectorSigOffset is
	// echoed back.
	reflectorSigData  = "DATA:OT\x00"
	reflectorSigProbe = "PROBEOT\x00"
)

// reflectorProbe names the family of reflector probe a payload belongs to.
type reflectorProbe int

const (
	notReflectorProbe reflectorProbe = iota
	netAllyProbe
	stemProbe
)

// UDPHandler handles UDP packets.
type UDPHandler struct {
	stack       *Stack
	proxyCtx    context.Context
	cancelProxy context.CancelFunc
	proxySlots  chan struct{}
	proxyWG     sync.WaitGroup
	proxyMu     sync.Mutex
	proxyConns  map[net.Conn]struct{}
	stopped     bool
	dial        func(context.Context, string) (net.Conn, error)
	// wsdMessages numbers the ProbeMatches sent, as WS-Discovery's
	// AppSequence header requires.
	wsdMessages atomic.Uint64
	// replies holds reflector replies waiting out their configured delay.
	replies *replyQueue
}

// NewUDPHandler creates a new UDP handler.
func NewUDPHandler(stack *Stack) *UDPHandler {
	ctx, cancel := context.WithCancel(context.Background())
	dialer := &net.Dialer{}
	return &UDPHandler{
		stack:       stack,
		proxyCtx:    ctx,
		cancelProxy: cancel,
		proxySlots:  make(chan struct{}, udpProxyConcurrencyLimit),
		proxyConns:  make(map[net.Conn]struct{}),
		replies:     newReplyQueue(),
		dial: func(ctx context.Context, address string) (net.Conn, error) {
			return dialer.DialContext(ctx, "udp", address)
		},
	}
}

// HandlePacket processes a UDP packet.
func (h *UDPHandler) HandlePacket(pkt *Packet, ipLayer *layers.IPv4, devices []*config.Device) {
	debugLevel := h.stack.GetDebugLevel()

	// Parse UDP layer
	packet := gopacket.NewPacket(pkt.Buffer, layers.LayerTypeEthernet, gopacket.Default)

	udpLayer := packet.Layer(layers.LayerTypeUDP)
	if udpLayer == nil {
		if debugLevel >= DebugLevelInfo {
			logging.Debugf("UDP packet missing UDP layer sn=%d", pkt.SerialNumber)
		}

		return
	}

	udp, ok := udpLayer.(*layers.UDP)
	if !ok {
		return
	}

	if debugLevel >= DebugLevelVerbose {
		logging.Debugf("UDP packet: %s:%d -> %s:%d length=%d sn=%d",
			ipLayer.SrcIP, udp.SrcPort, ipLayer.DstIP, udp.DstPort, len(udp.Payload), pkt.SerialNumber)
	}

	// MapToIP handling (UDP proxy)
	if !sentToEveryone(pkt, ipLayer) {
		for _, device := range devices {
			if device.MapToIP != nil {
				h.proxyToMap(device, ipLayer, udp, pkt)

				return
			}
		}
	}

	// Route to application handler based on port
	switch udp.DstPort {
	case UDPPortDNS:
		// DNS query
		h.stack.dnsHandler.HandleQuery(pkt, ipLayer, udp, devices)
	case UDPPortDHCP:
		// DHCP server port
		if h.stack.allowDHCP() {
			h.stack.handleDHCPPacket(pkt, ipLayer, devices)
		}
	case UDPPortSNMP:
		h.handleSNMP(pkt, ipLayer, udp, devices)
	case UDPPortSNMPTrap:
		h.handleTrapPort(ipLayer, udp)
	case MDNSPort:
		// Multicast DNS (Bonjour/Avahi)
		h.stack.mdnsHandler.HandleQuery(pkt, ipLayer, udp, devices)
	case NetBIOSNameServicePort:
		// NetBIOS Name Service
		h.stack.netbiosHandler.HandleNameService(pkt, packet, udp, devices)
	case NetBIOSDatagramServicePort:
		// NetBIOS Datagram Service
		h.stack.netbiosHandler.HandleDatagramService(pkt, packet, udp, devices)
	case UDPPortSIP, UDPPortWSDiscovery, PortEtherNetIP:
		if !h.handleIdentityProbe(pkt, ipLayer, udp, devices) {
			h.handleUnservedPort(pkt, ipLayer, udp, devices)
		}
	case layers.UDPPortEtherCAT, layers.UDPPortProfinetIO:
		// NIAC simulates no EtherCAT or PROFINET IO device, so these are
		// unserved like any other port no service claimed.
		h.handleUnservedPort(pkt, ipLayer, udp, devices)
	default:
		h.handleUnservedPort(pkt, ipLayer, udp, devices)
	}
}

// handleTrapPort handles a datagram on 162. The only thing NIAC expects there
// is the acknowledgement of an inform it sent. Without somewhere to notice that
// reply, an inform is a trap that retries blindly.
func (h *UDPHandler) handleTrapPort(ipLayer *layers.IPv4, udp *layers.UDP) {
	if source, valid := netip.AddrFromSlice(ipLayer.SrcIP); valid {
		h.handleInformResponse(udp.Payload, netip.AddrPortFrom(source.Unmap(), uint16(udp.SrcPort)))
	}
}

// handleIdentityProbe answers the probes a scanner identifies an endpoint by,
// and reports whether a device serving that probe owned the destination.
func (h *UDPHandler) handleIdentityProbe(
	pkt *Packet,
	ipLayer *layers.IPv4,
	udp *layers.UDP,
	devices []*config.Device,
) bool {
	switch udp.DstPort {
	case UDPPortSIP:
		return h.handleSIP(pkt, ipLayer, udp, devices)
	case PortEtherNetIP:
		return h.handleEtherNetIP(pkt, ipLayer, udp, devices)
	case layers.UDPPortEtherCAT, layers.UDPPortProfinetIO:
		// No EtherCAT or PROFINET IO device is simulated; probe it like any
		// other port.
		fallthrough
	default:
		return h.handleONVIF(pkt, ipLayer, udp, devices)
	}
}

// handleUnservedPort handles a datagram no service on the device claimed.
func (h *UDPHandler) handleUnservedPort(pkt *Packet, ipLayer *layers.IPv4, udp *layers.UDP, devices []*config.Device) {
	// A NetAlly reflector probe arrives on an arbitrary UDP port and is
	// identified by its payload signature, not the port — so reflection
	// is attempted here rather than via a fixed case.
	if h.tryReflect(pkt, ipLayer, udp, devices) {
		return
	}

	if h.stack.GetDebugLevel() >= DebugLevelVerbose {
		logging.Debugf("UDP packet to unhandled port %d sn=%d", udp.DstPort, pkt.SerialNumber)
	}

	h.sendPortUnreachable(pkt, ipLayer, udp, devices)
}

// sendPortUnreachable replies ICMP Destination Unreachable / port unreachable
// from the addressed device — the RFC 792 behaviour of a closed UDP port. This
// is what lets a UDP path analysis / traceroute confirm it reached the target
// (its intermediate hops already answer via the TTL Time Exceeded path).
func (h *UDPHandler) sendPortUnreachable(
	pkt *Packet,
	ipLayer *layers.IPv4,
	udp *layers.UDP,
	devices []*config.Device,
) {
	h.stack.recordUDPNoPort(devices)
	if h.stack.icmpHandler == nil || len(devices) == 0 || sentToEveryone(pkt, ipLayer) {
		return
	}

	device := devices[0]
	// A device that forwards this port (MapToIP) isn't a closed port.
	if device.MapToIP != nil || len(device.MACAddress) == 0 {
		return
	}

	identity, ok := h.stack.replyEthernet(pkt, device)
	if !ok {
		return
	}

	// RFC 792 §3.2: quote the offending IP header + 8 bytes of its datagram.
	original := append(ipLayer.LayerContents(), udp.LayerContents()...)

	_ = h.stack.icmpHandler.SendICMPUnreachable(
		ipLayer.DstIP, ipLayer.SrcIP,
		identity.source, identity.destination,
		layers.ICMPv4CodePort,
		original,
		identity.vlan,
		device,
	)
}

func (h *UDPHandler) handleSNMP(pkt *Packet, ipLayer *layers.IPv4, udp *layers.UDP, devices []*config.Device) {
	if h.stack.snmpHandler == nil {
		if h.stack.GetProtocolDebugLevel(logging.ProtocolSNMP) >= DebugLevelInfo {
			logging.Debugf("SNMP handler not initialised sn=%d", pkt.SerialNumber)
		}

		return
	}

	h.stack.snmpHandler.HandlePacket(pkt, ipLayer, udp, devices)
}

func (h *UDPHandler) proxyToMap(device *config.Device, ipLayer *layers.IPv4, udp *layers.UDP, pkt *Packet) {
	if device == nil || device.MapToIP == nil {
		return
	}
	if pkt.onAir {
		h.stack.refuseOutside(pkt)
		return
	}
	identity, ok := h.stack.replyEthernet(pkt, device)
	if !ok {
		return
	}

	srcIP := ipLayer.DstIP.To4()
	dstIP := ipLayer.SrcIP.To4()
	if srcIP == nil || dstIP == nil {
		return
	}

	request := udpProxyRequest{
		device:  device,
		address: net.JoinHostPort(device.MapToIP.String(), strconv.Itoa(int(udp.DstPort))),
		payload: slices.Clone(udp.Payload),
		srcIP:   slices.Clone(srcIP),
		dstIP:   slices.Clone(dstIP),
		srcPort: uint16(udp.DstPort),
		dstPort: uint16(udp.SrcPort),
		srcMAC:  slices.Clone(identity.source),
		dstMAC:  slices.Clone(identity.destination),
		vlan:    identity.vlan,
	}
	h.launchProxy(func(ctx context.Context) {
		h.runProxy(ctx, request)
	})
}

type udpProxyRequest struct {
	device  *config.Device
	address string
	payload []byte
	srcIP   []byte
	dstIP   []byte
	srcPort uint16
	dstPort uint16
	srcMAC  []byte
	dstMAC  []byte
	vlan    int
}

func (h *UDPHandler) launchProxy(work func(context.Context)) bool {
	h.proxyMu.Lock()
	if h.stopped {
		h.proxyMu.Unlock()
		return false
	}
	select {
	case h.proxySlots <- struct{}{}:
		h.proxyWG.Add(1)
		h.proxyMu.Unlock()
	default:
		h.proxyMu.Unlock()
		h.stack.recordUDPProxyOverloadDrop()
		return false
	}

	go func() {
		defer func() {
			<-h.proxySlots
			h.proxyWG.Done()
		}()
		work(h.proxyCtx)
	}()
	return true
}

func (h *UDPHandler) runProxy(ctx context.Context, request udpProxyRequest) {
	conn, err := h.dial(ctx, request.address)
	if err != nil || !h.trackProxyConn(conn) {
		return
	}
	defer func() {
		h.untrackProxyConn(conn)
		_ = conn.Close()
	}()

	_ = conn.SetDeadline(time.Now().Add(udpProxyTimeoutS * time.Second))
	if _, err = conn.Write(request.payload); err != nil {
		return
	}

	buf := make([]byte, udpProxyBufSize)
	n, err := conn.Read(buf)
	if err != nil || n <= 0 {
		return
	}

	_ = h.sendMarkedUDP(
		request.device,
		request.srcIP,
		request.dstIP,
		request.srcPort,
		request.dstPort,
		buf[:n],
		request.srcMAC,
		request.dstMAC,
		request.vlan,
		udpMarks{wiredOnly: true},
	)
}

func (h *UDPHandler) trackProxyConn(conn net.Conn) bool {
	h.proxyMu.Lock()
	defer h.proxyMu.Unlock()
	if h.stopped {
		_ = conn.Close()
		return false
	}
	h.proxyConns[conn] = struct{}{}
	return true
}

func (h *UDPHandler) untrackProxyConn(conn net.Conn) {
	h.proxyMu.Lock()
	delete(h.proxyConns, conn)
	h.proxyMu.Unlock()
}

// Stop cancels proxy dialing, closes in-flight sockets, and waits for all
// admitted work to release its slot.
func (h *UDPHandler) Stop() {
	h.proxyMu.Lock()
	if h.stopped {
		h.proxyMu.Unlock()
		return
	}
	h.stopped = true
	h.cancelProxy()
	conns := make([]net.Conn, 0, len(h.proxyConns))
	for conn := range h.proxyConns {
		conns = append(conns, conn)
	}
	h.proxyMu.Unlock()

	for _, conn := range conns {
		_ = conn.Close()
	}
	h.proxyWG.Wait()
}

// SendUDP sends a UDP packet with a default (zero) ToS byte.
func (h *UDPHandler) SendUDP(
	device *config.Device,
	srcIP, dstIP []byte,
	srcPort, dstPort uint16,
	payload []byte,
	srcMAC, dstMAC []byte,
	vlan int,
) error {
	return h.sendMarkedUDP(device, srcIP, dstIP, srcPort, dstPort, payload, srcMAC, dstMAC, vlan, udpMarks{})
}

// udpMarks is what a reply carries beyond its content.
type udpMarks struct {
	// tos lets the reflector preserve or alter DiffServ marking.
	tos uint8
	// ttl replaces the device's own when a protocol fixes it.
	ttl uint8
	// wiredOnly keeps the packet off the air.
	wiredOnly bool
}

// sendMarkedUDP sends a UDP packet with marks.
func (h *UDPHandler) sendMarkedUDP(
	device *config.Device,
	srcIP, dstIP []byte,
	srcPort, dstPort uint16,
	payload []byte,
	srcMAC, dstMAC []byte,
	vlan int,
	marks udpMarks,
) error {
	// Build Ethernet header
	eth := &layers.Ethernet{
		SrcMAC:       srcMAC,
		DstMAC:       dstMAC,
		EthernetType: layers.EthernetTypeIPv4,
	}

	// Build IP header
	ipLayer := &layers.IPv4{
		Version:  udpIPv4Version,
		IHL:      udpIPv4IHL,
		TOS:      marks.tos,
		TTL:      cmp.Or(marks.ttl, device.IPv4TTL()),
		Protocol: layers.IPProtocolUDP,
		SrcIP:    srcIP,
		DstIP:    dstIP,
	}

	// Build UDP header
	udpLayer := &layers.UDP{
		SrcPort: layers.UDPPort(srcPort),
		DstPort: layers.UDPPort(dstPort),
	}
	_ = udpLayer.SetNetworkLayerForChecksum(ipLayer) // error is non-critical for simulation

	// Serialize
	buffer := gopacket.NewSerializeBuffer()
	opts := gopacket.SerializeOptions{
		FixLengths:       true,
		ComputeChecksums: true,
	}

	err := gopacket.SerializeLayers(buffer, opts,
		eth,
		ipLayer,
		udpLayer,
		gopacket.Payload(payload),
	)
	if err != nil {
		return fmt.Errorf("error serializing UDP packet: %w", err)
	}

	// Get serial number
	h.stack.mu.Lock()
	h.stack.serialNumber++
	serialNum := h.stack.serialNumber
	h.stack.mu.Unlock()

	// Create and send packet
	pkt := &Packet{
		Buffer:        buffer.Bytes(),
		Length:        len(buffer.Bytes()),
		SerialNumber:  serialNum,
		VLAN:          vlan, // reply on the VLAN the request arrived on
		Device:        device,
		generatedHost: device,
		wiredOnly:     marks.wiredOnly,
	}

	h.stack.Send(pkt)

	if h.stack.GetDebugLevel() >= DebugLevelVerbose {
		logging.Debugf("Sent UDP packet: %s:%d -> %s:%d length=%d sn=%d",
			srcIP, srcPort, dstIP, dstPort, len(payload), serialNum)
	}

	return nil
}

// tryReflect echoes a NetAlly reflector probe back to its sender. It returns
// true when the packet was a reflector probe destined for a reflector-enabled
// device (and was reflected), false otherwise so the caller can fall through to
// normal unhandled-port logging.
//
// A reflected NetAlly probe swaps source/destination MAC and IP but — matching
// niac-java Udp.reflect — leaves the UDP ports untouched; the tester matches
// the reply by its payload signature, not the 4-tuple. The IPv4 ToS byte is
// wiggled so the round trip's DiffServ handling is observable. A Stem
// test-master frame is reflected the way Stem's own reflector does it: MAC, IP
// and UDP ports swapped, ToS untouched. Either reply is delayed by the device's
// configured latency +/- jitter.
func (h *UDPHandler) tryReflect(pkt *Packet, ipLayer *layers.IPv4, udp *layers.UDP, devices []*config.Device) bool {
	device := h.reflectorForIP(devices, ipLayer.DstIP)
	if device == nil {
		return false
	}

	probe := reflectorProbeKind(udp.Payload)
	if probe == notReflectorProbe {
		return false
	}

	identity, ok := h.stack.replyEthernet(pkt, device)
	if !ok {
		return false
	}

	srcIP := ipLayer.DstIP.To4() // reflector answers as itself
	dstIP := ipLayer.SrcIP.To4() // back to the tester

	if srcIP == nil || dstIP == nil {
		return false
	}

	// Own the payload bytes: the capture buffer is reused, and reflection may
	// be deferred onto the reply queue's goroutine.
	payload := append([]byte(nil), udp.Payload...)
	srcPort := uint16(udp.SrcPort)
	dstPort := uint16(udp.DstPort)
	tos := ipLayer.TOS

	if probe == stemProbe {
		srcPort, dstPort = dstPort, srcPort
	} else {
		tos = wiggleTOS(tos, device.ReflectorConfig.DSCP)
	}

	send := func() {
		_ = h.sendMarkedUDP(
			device,
			srcIP, dstIP, srcPort, dstPort, payload,
			identity.source, identity.destination, identity.vlan, udpMarks{tos: tos},
		)
	}

	if delay := reflectorDelay(device.ReflectorConfig); delay > 0 {
		h.deferSend(delay, send)
	} else {
		send()
	}

	if h.stack.GetDebugLevel() >= DebugLevelVerbose {
		logging.Debugf("Reflected UDP probe %s:%d -> %s (sn=%d)",
			ipLayer.SrcIP, udp.SrcPort, ipLayer.DstIP, pkt.SerialNumber)
	}

	return true
}

// reflectorForIP returns the first reflector-enabled device that owns ip, or
// nil if none does.
func (h *UDPHandler) reflectorForIP(devices []*config.Device, ip net.IP) *config.Device {
	for _, device := range devices {
		if device.ReflectorConfig != nil && h.stack.deviceOwnsIPv4(device, ip) {
			return device
		}
	}

	return nil
}

// reflectorProbeKind classifies payload as a NetAlly probe (signature at
// reflectorSigOffset), a Stem test-master frame (signature at offset 0), or
// neither. NetAlly is checked first, as Stem's reflector does.
func reflectorProbeKind(payload []byte) reflectorProbe {
	for _, sig := range []string{reflectorSigData, reflectorSigProbe} {
		if len(payload) >= reflectorSigOffset+len(sig) &&
			string(payload[reflectorSigOffset:reflectorSigOffset+len(sig)]) == sig {
			return netAllyProbe
		}
	}

	// Stem's test-master signatures (stem include/stem_signatures.h). Stem's
	// reflector compares each literal's own length, so the 6-byte tags stay
	// 6-byte prefixes while the space-padded ones keep their trailing space.
	stemSignatures := [...]string{
		"RFC254",  // RFC 2544
		"Y.1564 ", // ITU-T Y.1564
		"Y.1731 ", // ITU-T Y.1731
		"MEF48 ",  // MEF 48
		"802Qbv",  // IEEE 802.1Qbv TSN
		"CUSTOM ", // traffic generator
	}

	for _, sig := range stemSignatures {
		if len(payload) >= len(sig) && string(payload[:len(sig)]) == sig {
			return stemProbe
		}
	}

	return notReflectorProbe
}

// wiggleTOS toggles the IP-precedence bit (or the bottom two DSCP bits when
// dscp is set) of a ToS byte, matching niac-java's reflector wiggle.
func wiggleTOS(tos uint8, dscp bool) uint8 {
	wiggle := uint8(reflectorWiggleIPPrec)
	if dscp {
		wiggle = reflectorWiggleDSCP
	}

	return tos ^ wiggle
}

// reflectorDelay returns the send delay for a reflected packet: the configured
// latency, randomised by +/- jitter, floored at zero.
func reflectorDelay(cfg *config.ReflectorConfig) time.Duration {
	if cfg.LatencyMs <= 0 && cfg.JitterMs <= 0 {
		return 0
	}

	ms := cfg.LatencyMs
	if cfg.JitterMs > 0 {
		ms += getSimRand().IntN(2*cfg.JitterMs+1) - cfg.JitterMs
	}

	ms = max(ms, 0)

	return time.Duration(ms) * time.Millisecond
}

// HandlePacketV6 processes a UDP packet over IPv6.
func (h *UDPHandler) HandlePacketV6(pkt *Packet, packet gopacket.Packet, ipv6 *layers.IPv6, devices []*config.Device) {
	debugLevel := h.stack.GetDebugLevel()

	// Parse UDP layer
	udpLayer := packet.Layer(layers.LayerTypeUDP)
	if udpLayer == nil {
		if debugLevel >= DebugLevelInfo {
			logging.Debugf("UDP/IPv6 packet missing UDP layer sn=%d", pkt.SerialNumber)
		}

		return
	}

	udp, ok := udpLayer.(*layers.UDP)
	if !ok {
		return
	}

	if debugLevel >= DebugLevelVerbose {
		logging.Debugf("UDP/IPv6 packet: [%s]:%d -> [%s]:%d length=%d sn=%d",
			ipv6.SrcIP, udp.SrcPort, ipv6.DstIP, udp.DstPort, len(udp.Payload), pkt.SerialNumber)
	}

	// Route to application handler based on port
	switch udp.DstPort {
	case UDPPortDNS:
		// DNS query over IPv6
		h.stack.dnsHandler.HandleQueryV6(pkt, packet, ipv6, udp, devices)
	case UDPPortSNMP:
		if h.stack.snmpHandler != nil {
			h.stack.snmpHandler.HandlePacketV6(pkt, ipv6, udp, devices)
		}
	case UDPPortDHCPv6:
		// DHCPv6 server port
		if !h.stack.refusesHostLease(pkt) {
			h.stack.dhcpv6Handler.HandlePacket(pkt, ipv6, udp, devices)
		}
	case NetBIOSNameServicePort:
		// NetBIOS Name Service over IPv6
		h.stack.netbiosHandler.HandleNameService(pkt, packet, udp, devices)
	case NetBIOSDatagramServicePort:
		// NetBIOS Datagram Service over IPv6
		h.stack.netbiosHandler.HandleDatagramService(pkt, packet, udp, devices)
	case layers.UDPPortEtherCAT, layers.UDPPortProfinetIO:
		// No EtherCAT or PROFINET IO device is simulated: unhandled like any
		// other port.
		fallthrough
	default:
		if debugLevel >= DebugLevelVerbose {
			logging.Debugf("UDP/IPv6 packet to unhandled port %d sn=%d", udp.DstPort, pkt.SerialNumber)
		}
	}
}
