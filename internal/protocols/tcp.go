package protocols

import (
	"net"
	"slices"
	"sync/atomic"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// Well-known TCP ports.
const (
	TCPPortFTP    = 21
	TCPPortSSH    = 22
	TCPPortTelnet = 23
	TCPPortHTTP   = 80
	TCPPortHTTPS  = 443
)

// IP protocol constants for TCP handler.
const (
	tcpIPv4Version  = 4     // IPv4 version field
	tcpIPv4IHL      = 5     // IPv4 header length (5 = 20 bytes)
	tcpIPv6Version  = 6     // IPv6 version field
	tcpIPv6HopLimit = 64    // IPv6 default hop limit
	tcpWindowSize   = 65535 // Default TCP window size
	tcpInitialSeq   = 1000  // Initial TCP sequence number
)

// TCPHandler handles TCP packets.
type TCPHandler struct {
	stack  *Stack
	ssh    *sshTCPHandler
	dicom  *serviceStreams
	hl7    *serviceStreams
	modbus *serviceStreams
	enip   *serviceStreams
	iperf3 *iperf3Server

	// ftpStreams reassembles FTP control connections; ftp serves their
	// sessions and data connections, and ftpSending is set while its timer
	// runs.
	ftpStreams *serviceStreams
	ftp        *ftpServer
	ftpSending atomic.Bool

	// startIPerf3Sender starts the sender of reverse iperf3 tests;
	// iperf3Sending is set while it runs.
	startIPerf3Sender func()
	iperf3Sending     atomic.Bool

	// hl7Messages numbers the ACKs, each of which needs its own control ID.
	hl7Messages atomic.Uint64
}

// NewTCPHandler creates a new TCP handler.
func NewTCPHandler(stack *Stack) *TCPHandler {
	handler := &TCPHandler{
		stack: stack, dicom: newServiceStreams(), hl7: newServiceStreams(), modbus: newServiceStreams(),
		enip: newServiceStreams(), ftpStreams: newServiceStreams(), ftp: newFTPServer(), iperf3: newIPerf3Server(),
	}
	handler.ssh = newSSHTCPHandler(stack)
	handler.startIPerf3Sender = handler.runIPerf3Sender
	return handler
}

// HandlePacket processes a TCP packet over IPv4.
func (h *TCPHandler) HandlePacket(pkt *Packet, ipLayer *layers.IPv4, devices []*config.Device) {
	debugLevel := h.stack.GetDebugLevel()

	tcp, ok := h.parseTCPLayer(pkt, debugLevel)
	if !ok {
		return
	}

	h.logTCPPacket(ipLayer.SrcIP, ipLayer.DstIP, tcp, debugLevel, pkt.SerialNumber)
	h.routeToHandler(pkt, ipLayer, tcp, devices)
}

// parseTCPLayer extracts the TCP layer from the packet.
func (h *TCPHandler) parseTCPLayer(pkt *Packet, debugLevel int) (*layers.TCP, bool) {
	packet := gopacket.NewPacket(pkt.Buffer, layers.LayerTypeEthernet, gopacket.Default)

	tcpLayer := packet.Layer(layers.LayerTypeTCP)
	if tcpLayer == nil {
		if debugLevel >= DebugLevelInfo {
			logging.Debugf("TCP packet missing TCP layer sn=%d", pkt.SerialNumber)
		}

		return nil, false
	}

	tcp, ok := tcpLayer.(*layers.TCP)

	return tcp, ok
}

// logTCPPacket logs TCP packet details at verbose debug level.
func (h *TCPHandler) logTCPPacket(
	srcIP, dstIP any,
	tcp *layers.TCP,
	debugLevel int,
	serial int,
) {
	if debugLevel < DebugLevelVerbose {
		return
	}

	flags := buildTCPFlagsString(tcp)
	logging.Debugf("TCP packet: %s:%d -> %s:%d flags=[%s] seq=%d ack=%d sn=%d",
		srcIP, tcp.SrcPort, dstIP, tcp.DstPort,
		flags, tcp.Seq, tcp.Ack, serial)
}

// buildTCPFlagsString builds a human-readable TCP flags string.
func buildTCPFlagsString(tcp *layers.TCP) string {
	flags := ""
	if tcp.SYN {
		flags += "SYN "
	}

	if tcp.ACK {
		flags += "ACK "
	}

	if tcp.FIN {
		flags += "FIN "
	}

	if tcp.RST {
		flags += "RST "
	}

	return flags
}

// portService reports whether a device serves port, for the ports a device
// opens in its `services` or with its `http` block. It is nil for the others,
// whose handlers look up their own setting.
func (h *TCPHandler) portService(port layers.TCPPort) func(*config.Device) bool {
	var name string
	switch port {
	case TCPPortHTTP:
		return h.servesHTTP
	case TCPPortHTTPS:
		name = converter.ServiceHTTPS
	case TCPPortLDAP:
		name = converter.ServiceLDAP
	case TCPPortLDAPS:
		name = converter.ServiceLDAPS
	case TCPPortMSSQL:
		name = converter.ServiceMSSQL
	case TCPPortMySQL:
		name = converter.ServiceMySQL
	case TCPPortOPCUA:
		name = converter.ServiceOPCUA
	case TCPPortPostgres:
		name = converter.ServicePostgreSQL
	case TCPPortRTSP:
		name = converter.ServiceRTSP
	case TCPPortSMB:
		name = converter.ServiceSMB
	case layers.TCPPortEtherCATAMS:
		// No EtherCAT master is simulated: it is like any other closed port.
		fallthrough
	default:
		return nil
	}

	return func(device *config.Device) bool { return slices.Contains(device.Services, name) }
}

// openPort narrows devices to the one that serves the segment's port, and
// reports whether the port is open. Ports whose handlers look up their own
// setting count as open here.
func (h *TCPHandler) openPort(
	ipLayer *layers.IPv4, tcp *layers.TCP, devices []*config.Device,
) ([]*config.Device, bool) {
	serves := h.portService(tcp.DstPort)
	if serves == nil {
		return devices, true
	}
	if device := h.serviceDevice(devices, ipLayer.DstIP, serves); device != nil {
		return []*config.Device{device}, true
	}

	return devices, false
}

// servesHTTP reports whether device has a web page on port 80. A captive
// portal answers there by itself for as long as the fault is on.
func (h *TCPHandler) servesHTTP(device *config.Device) bool {
	return device.HTTPConfig != nil && device.HTTPConfig.Enabled ||
		h.stack.deviceFaultActive(device, devicestate.FaultCaptivePortal)
}

// routeToHandler routes the TCP packet to the appropriate application handler.
func (h *TCPHandler) routeToHandler(
	pkt *Packet,
	ipLayer *layers.IPv4,
	tcp *layers.TCP,
	devices []*config.Device,
) {
	isSYNOnly := tcp.SYN && !tcp.ACK
	hasPayload := len(tcp.Payload) > 0

	devices, open := h.openPort(ipLayer, tcp, devices)
	if !open {
		if isSYNOnly {
			h.sendRST(pkt, ipLayer, tcp, devices)
		}
		return
	}

	switch tcp.DstPort {
	case TCPPortHTTP:
		// A bare SYN (TCP path analysis / port probe) gets a SYN-ACK so the hop
		// completes; a SYN with payload is a real HTTP request.
		if isSYNOnly {
			h.stack.healthCheckHandler.HandleTCPConnect(pkt, ipLayer, tcp, devices, TCPPortHTTP)
		} else {
			h.handleHTTP(pkt, ipLayer, tcp, devices, hasPayload)
		}
	case TCPPortHTTPS:
		h.handleHealthCheckPort(pkt, ipLayer, tcp, devices, TCPPortHTTPS, isSYNOnly, nil)
	case TCPPortSSH:
		h.ssh.HandlePacket(pkt, ipLayer, tcp, devices)
	case TCPPortFTP:
		h.handleFTP(pkt, ipLayer, tcp, devices)
	case TCPPortFTPData:
		h.handleFTPData(pkt, ipLayer, tcp, devices)
	case TCPPortLDAP, TCPPortLDAPS:
		h.handleLDAP(pkt, ipLayer, tcp, devices, isSYNOnly, hasPayload)
	case TCPPortRTSP:
		h.handleHealthCheckPort(pkt, ipLayer, tcp, devices, TCPPortRTSP, isSYNOnly,
			func() { h.stack.healthCheckHandler.HandleRTSPRequest(pkt, ipLayer, tcp, devices) })
	case TCPPortMySQL:
		h.handleHealthCheckPort(pkt, ipLayer, tcp, devices, TCPPortMySQL, isSYNOnly,
			func() { h.stack.healthCheckHandler.HandleMySQLRequest(pkt, ipLayer, tcp, devices) })
	case TCPPortPostgres:
		h.handleHealthCheckPort(pkt, ipLayer, tcp, devices, TCPPortPostgres, isSYNOnly,
			func() { h.stack.healthCheckHandler.HandlePostgresRequest(pkt, ipLayer, tcp, devices) })
	case TCPPortMSSQL:
		h.handleHealthCheckPort(pkt, ipLayer, tcp, devices, TCPPortMSSQL, isSYNOnly,
			func() { h.stack.healthCheckHandler.HandleMSSQLRequest(pkt, ipLayer, tcp, devices) })
	case TCPPortOPCUA:
		h.handleHealthCheckPort(pkt, ipLayer, tcp, devices, TCPPortOPCUA, isSYNOnly,
			func() { h.stack.healthCheckHandler.HandleOPCUARequest(pkt, ipLayer, tcp, devices) })
	case TCPPortSMB:
		h.handleHealthCheckPort(pkt, ipLayer, tcp, devices, TCPPortSMB, isSYNOnly,
			func() { h.stack.healthCheckHandler.HandleSMBRequest(pkt, ipLayer, tcp, devices) })
	case TCPPortIPerf3:
		h.handleIPerf3(pkt, ipLayer, tcp, devices)
	case layers.TCPPortEtherCATAMS:
		// NIAC simulates no EtherCAT master; the port is served only if a
		// device opens it by configuration, like any other unlisted port.
		h.handleUnlistedPort(pkt, ipLayer, tcp, devices)
	default:
		h.handleUnlistedPort(pkt, ipLayer, tcp, devices)
	}
}

// handleUnlistedPort serves the ports a device opens only by configuration,
// an FTP session's passive data port, 9100 on a JetDirect printer, 104 and 11112 on a DICOM node, 2575 on an HL7
// interface, 502 on a Modbus server, 44818 on an EtherNet/IP adapter and an
// authored iperf3 port, and resets a SYN to any other port.
func (h *TCPHandler) handleUnlistedPort(
	pkt *Packet,
	ipLayer *layers.IPv4,
	tcp *layers.TCP,
	devices []*config.Device,
) {
	_, ftpData := h.ftp.servesData(newStreamKey(ipLayer, tcp))
	switch {
	case ftpData:
		h.handleFTPData(pkt, ipLayer, tcp, devices)
	case tcp.DstPort == TCPPortJetDirect:
		h.handleJetDirect(pkt, ipLayer, tcp, devices)
	case tcp.DstPort == TCPPortDICOM || tcp.DstPort == TCPPortDICOMAlt:
		h.handleDICOM(pkt, ipLayer, tcp, devices)
	case tcp.DstPort == TCPPortHL7:
		h.handleHL7(pkt, ipLayer, tcp, devices)
	case tcp.DstPort == TCPPortModbus:
		h.handleModbus(pkt, ipLayer, tcp, devices)
	case tcp.DstPort == PortEtherNetIP:
		h.handleEtherNetIP(pkt, ipLayer, tcp, devices)
	case h.iperf3Device(devices, ipLayer.DstIP, tcp.DstPort) != nil:
		h.handleIPerf3(pkt, ipLayer, tcp, devices)
	case tcp.SYN && !tcp.ACK:
		h.sendRST(pkt, ipLayer, tcp, devices)
	}
}

// handleHTTP routes HTTP traffic.
func (h *TCPHandler) handleHTTP(
	pkt *Packet,
	ipLayer *layers.IPv4,
	tcp *layers.TCP,
	devices []*config.Device,
	hasPayload bool,
) {
	if hasPayload {
		h.stack.httpHandler.HandleRequest(pkt, ipLayer, tcp, devices)
	}
}

// handleLDAP routes LDAP/LDAPS traffic.
func (h *TCPHandler) handleLDAP(
	pkt *Packet,
	ipLayer *layers.IPv4,
	tcp *layers.TCP,
	devices []*config.Device,
	isSYNOnly, hasPayload bool,
) {
	if isSYNOnly {
		h.stack.healthCheckHandler.HandleTCPConnect(pkt, ipLayer, tcp, devices, uint16(tcp.DstPort))
	} else if hasPayload {
		h.stack.healthCheckHandler.HandleLDAPRequest(pkt, ipLayer, tcp, devices)
	}
}

// handleHealthCheckPort handles ports that follow the standard health check pattern.
func (h *TCPHandler) handleHealthCheckPort(
	pkt *Packet,
	ipLayer *layers.IPv4,
	tcp *layers.TCP,
	devices []*config.Device,
	port uint16,
	isSYNOnly bool,
	payloadHandler func(),
) {
	if isSYNOnly {
		h.stack.healthCheckHandler.HandleTCPConnect(pkt, ipLayer, tcp, devices, port)
	} else if len(tcp.Payload) > 0 && payloadHandler != nil {
		payloadHandler()
	}
}

// sendRST sends a TCP RST packet.
func (h *TCPHandler) sendRST(pkt *Packet, ipLayer *layers.IPv4, tcp *layers.TCP, devices []*config.Device) {
	debugLevel := h.stack.GetDebugLevel()

	if len(devices) == 0 {
		return
	}
	device := devices[0]
	identity, ok := h.stack.replyEthernet(pkt, device)
	if !ok {
		return
	}

	h.sendRSTPacket(device, identity, ipLayer, tcp, debugLevel)
}

// findDeviceWithIP finds a device that has the specified IP address and MAC.
func (h *TCPHandler) findDeviceWithIP(devices []*config.Device, targetIP any) *config.Device {
	for _, device := range devices {
		if len(device.MACAddress) == 0 {
			continue
		}

		if h.deviceHasIP(device, targetIP) {
			return device
		}
	}

	return nil
}

// deviceHasIP checks if a device has the specified IP address.
func (h *TCPHandler) deviceHasIP(device *config.Device, targetIP any) bool {
	ip, ok := targetIP.(net.IP)
	if !ok {
		return false
	}
	if ip.To4() == nil {
		return h.stack.deviceOwnsIPv6(device, ip)
	}

	return h.stack.deviceOwnsIPv4(device, ip)
}

// sendRSTPacket builds and sends a TCP RST packet.
func (h *TCPHandler) sendRSTPacket(
	device *config.Device,
	identity replyEthernetIdentity,
	ipLayer *layers.IPv4,
	tcp *layers.TCP,
	debugLevel int,
) {
	eth := &layers.Ethernet{
		SrcMAC:       identity.source,
		DstMAC:       identity.destination,
		EthernetType: layers.EthernetTypeIPv4,
	}

	ipReply := &layers.IPv4{
		Version:  tcpIPv4Version,
		IHL:      tcpIPv4IHL,
		TTL:      device.IPv4TTL(),
		Protocol: layers.IPProtocolTCP,
		SrcIP:    ipLayer.DstIP,
		DstIP:    ipLayer.SrcIP,
	}

	tcpReply := &layers.TCP{
		SrcPort: tcp.DstPort,
		DstPort: tcp.SrcPort,
		Seq:     0,
		Ack:     tcp.Seq + 1,
		RST:     true,
		ACK:     true,
		Window:  0,
	}
	_ = tcpReply.SetNetworkLayerForChecksum(ipReply)

	buffer := gopacket.NewSerializeBuffer()
	opts := gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}

	if err := gopacket.SerializeLayers(buffer, opts, eth, ipReply, tcpReply); err != nil {
		if debugLevel >= DebugLevelInfo {
			logging.Debugf("Error serializing TCP RST: %v", err)
		}

		return
	}

	h.sendSerializedPacket(buffer.Bytes(), device, ipReply, tcpReply, debugLevel, identity.vlan)
}

// sendSerializedPacket sends a serialized packet and logs the result.
func (h *TCPHandler) sendSerializedPacket(
	data []byte,
	device *config.Device,
	ipReply *layers.IPv4,
	tcpReply *layers.TCP,
	debugLevel int,
	vlan int,
) {
	h.stack.mu.Lock()
	h.stack.serialNumber++
	serialNum := h.stack.serialNumber
	h.stack.mu.Unlock()

	pkt := &Packet{
		Buffer:        data,
		Length:        len(data),
		SerialNumber:  serialNum,
		Device:        device,
		VLAN:          vlan, // reply on the VLAN the request arrived on (tagged or untagged)
		generatedHost: device,
	}

	h.stack.Send(pkt)

	if debugLevel >= DebugLevelVerbose {
		logging.Debugf("Sent TCP RST from %s:%d to %s:%d device=%s sn=%d",
			ipReply.SrcIP, tcpReply.SrcPort, ipReply.DstIP, tcpReply.DstPort,
			device.Name, serialNum)
	}
}

// HandlePacketV6 processes a TCP packet over IPv6.
func (h *TCPHandler) HandlePacketV6(
	pkt *Packet,
	packet gopacket.Packet,
	ipv6 *layers.IPv6,
	devices []*config.Device,
) {
	debugLevel := h.stack.GetDebugLevel()

	tcp, ok := h.parseTCPLayerFromPacket(packet, debugLevel, pkt.SerialNumber)
	if !ok {
		return
	}

	h.logTCPPacketV6(ipv6, tcp, debugLevel, pkt.SerialNumber)
	h.routeToHandlerV6(pkt, packet, ipv6, tcp, devices)
}

// parseTCPLayerFromPacket extracts the TCP layer from a parsed packet.
func (h *TCPHandler) parseTCPLayerFromPacket(
	packet gopacket.Packet,
	debugLevel int,
	serial int,
) (*layers.TCP, bool) {
	tcpLayer := packet.Layer(layers.LayerTypeTCP)
	if tcpLayer == nil {
		if debugLevel >= DebugLevelInfo {
			logging.Debugf("TCP/IPv6 packet missing TCP layer sn=%d", serial)
		}

		return nil, false
	}

	tcp, ok := tcpLayer.(*layers.TCP)

	return tcp, ok
}

// logTCPPacketV6 logs IPv6 TCP packet details at verbose debug level.
func (h *TCPHandler) logTCPPacketV6(
	ipv6 *layers.IPv6,
	tcp *layers.TCP,
	debugLevel int,
	serial int,
) {
	if debugLevel < DebugLevelVerbose {
		return
	}

	flags := buildTCPFlagsString(tcp)
	logging.Debugf("TCP/IPv6 packet: [%s]:%d -> [%s]:%d flags=[%s] seq=%d ack=%d sn=%d",
		ipv6.SrcIP, tcp.SrcPort, ipv6.DstIP, tcp.DstPort,
		flags, tcp.Seq, tcp.Ack, serial)
}

// routeToHandlerV6 routes IPv6 TCP packets to the appropriate application handler.
func (h *TCPHandler) routeToHandlerV6(
	pkt *Packet,
	packet gopacket.Packet,
	ipv6 *layers.IPv6,
	tcp *layers.TCP,
	devices []*config.Device,
) {
	hasPayload := len(tcp.Payload) > 0
	isSYNOnly := tcp.SYN && !tcp.ACK

	switch tcp.DstPort {
	case TCPPortHTTP:
		device := h.findDeviceWithIP(devices, ipv6.DstIP)
		switch {
		case device == nil:
		case !h.servesHTTP(device):
			if isSYNOnly {
				h.sendRSTV6(pkt, ipv6, tcp, devices)
			}
		case hasPayload:
			h.stack.httpHandler.HandleRequestV6(pkt, packet, ipv6, tcp, []*config.Device{device})
		}
	case layers.TCPPortEtherCATAMS:
		// No EtherCAT master is simulated: reset like any other closed port.
		fallthrough
	default:
		if isSYNOnly {
			h.sendRSTV6(pkt, ipv6, tcp, devices)
		}
	}
}

// sendRSTV6 sends a TCP RST packet over IPv6.
func (h *TCPHandler) sendRSTV6(pkt *Packet, ipv6 *layers.IPv6, tcp *layers.TCP, devices []*config.Device) {
	device := h.findDeviceWithIP(devices, ipv6.DstIP)
	if device == nil {
		return
	}
	identity, ok := h.stack.replyEthernet(pkt, device)
	if !ok {
		return
	}

	h.sendRSTPacketV6(device, identity, ipv6, tcp, h.stack.GetDebugLevel())
}

// sendRSTPacketV6 builds and sends a TCP RST packet over IPv6.
func (h *TCPHandler) sendRSTPacketV6(
	device *config.Device,
	identity replyEthernetIdentity,
	ipv6 *layers.IPv6,
	tcp *layers.TCP,
	debugLevel int,
) {
	eth := &layers.Ethernet{
		SrcMAC:       identity.source,
		DstMAC:       identity.destination,
		EthernetType: layers.EthernetTypeIPv6,
	}

	ipv6Reply := &layers.IPv6{
		Version:    tcpIPv6Version,
		HopLimit:   tcpIPv6HopLimit,
		NextHeader: layers.IPProtocolTCP,
		SrcIP:      ipv6.DstIP,
		DstIP:      ipv6.SrcIP,
	}

	tcpReply := &layers.TCP{
		SrcPort: tcp.DstPort,
		DstPort: tcp.SrcPort,
		Seq:     0,
		Ack:     tcp.Seq + 1,
		RST:     true,
		ACK:     true,
		Window:  0,
	}
	_ = tcpReply.SetNetworkLayerForChecksum(ipv6Reply)

	buffer := gopacket.NewSerializeBuffer()
	opts := gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}

	if err := gopacket.SerializeLayers(buffer, opts, eth, ipv6Reply, tcpReply); err != nil {
		if debugLevel >= DebugLevelInfo {
			logging.Debugf("Error serializing TCP/IPv6 RST: %v", err)
		}

		return
	}

	h.sendSerializedPacketV6(buffer.Bytes(), device, ipv6Reply, tcpReply, debugLevel, identity.vlan)
}

// sendSerializedPacketV6 sends a serialized IPv6 packet and logs the result.
func (h *TCPHandler) sendSerializedPacketV6(
	data []byte,
	device *config.Device,
	ipv6Reply *layers.IPv6,
	tcpReply *layers.TCP,
	debugLevel int,
	vlan int,
) {
	h.stack.mu.Lock()
	h.stack.serialNumber++
	serialNum := h.stack.serialNumber
	h.stack.mu.Unlock()

	pkt := &Packet{
		Buffer:       data,
		Length:       len(data),
		SerialNumber: serialNum,
		Device:       device,
		VLAN:         vlan, // reply on the VLAN the request arrived on (tagged or untagged)
	}

	h.stack.Send(pkt)

	if debugLevel >= DebugLevelVerbose {
		logging.Debugf("Sent TCP/IPv6 RST from [%s]:%d to [%s]:%d device=%s sn=%d",
			ipv6Reply.SrcIP, tcpReply.SrcPort, ipv6Reply.DstIP, tcpReply.DstPort,
			device.Name, serialNum)
	}
}
