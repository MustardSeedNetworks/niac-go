package protocols

import (
	"fmt"
	"net"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// HandleQuery processes a DNS query over IPv4.
func (h *DNSHandler) HandleQuery(
	pkt *Packet,
	ipLayer *layers.IPv4,
	udpLayer *layers.UDP,
	devices []*config.Device,
) {
	debugLevel := h.stack.GetDebugLevel()

	packet := gopacket.NewPacket(pkt.Buffer, layers.LayerTypeEthernet, gopacket.Default)

	dns, ok := h.parseDNSLayer(packet, debugLevel, pkt.SerialNumber, "DNS")
	if !ok {
		return
	}

	h.stack.IncrementStat("dns_queries")
	h.logDNSQueries(dns.Questions, ipLayer.SrcIP, debugLevel, pkt.SerialNumber)

	serverDevice, serverIP := h.selectServerDevice(devices, false, ipLayer.DstIP)
	if !h.validateServerDevice(serverDevice, serverIP, debugLevel, pkt.SerialNumber, "DNS") {
		return
	}

	if h.dnsQuerySilenced(serverDevice) {
		return
	}

	if h.handleNBSTATIfPresent(pkt, ipLayer, udpLayer, serverDevice, dns, packet, debugLevel) {
		return
	}

	identity, ok := h.stack.replyEthernet(pkt, serverDevice)
	if !ok {
		return
	}
	clientIP, clientPort, vlan, serial := ipLayer.SrcIP, udpLayer.SrcPort, pkt.VLAN, pkt.SerialNumber
	h.answerQuery(dns, serverDevice, debugLevel, pkt, func(response *layers.DNS, wiredOnly bool) {
		h.sendAndLogResponse(serverDevice, response, serverIP, clientIP, identity.source, identity.destination,
			clientPort, vlan, wiredOnly, debugLevel, serial)
	})
}

// parseDNSLayer extracts and validates the DNS layer from a packet.
func (h *DNSHandler) parseDNSLayer(
	packet gopacket.Packet,
	debugLevel int,
	serial int,
	prefix string,
) (*layers.DNS, bool) {
	dnsLayer := packet.Layer(layers.LayerTypeDNS)
	if dnsLayer == nil {
		if debugLevel >= DebugLevelInfo {
			logging.Debugf("%s packet missing DNS layer sn=%d", prefix, serial)
		}

		return nil, false
	}

	dns, ok := dnsLayer.(*layers.DNS)

	return dns, ok
}

// logDNSQueries logs DNS queries at verbose debug level.
func (h *DNSHandler) logDNSQueries(
	questions []layers.DNSQuestion,
	srcIP any,
	debugLevel int,
	serial int,
) {
	if debugLevel < DebugLevelVerbose {
		return
	}

	for _, q := range questions {
		logging.Debugf("DNS Query: %s type=%s class=%s from %s sn=%d",
			string(q.Name), q.Type, q.Class, srcIP, serial)
	}
}

// validateServerDevice checks if the server device is properly configured.
func (h *DNSHandler) validateServerDevice(
	serverDevice *config.Device,
	serverIP net.IP,
	debugLevel int,
	serial int,
	prefix string,
) bool {
	if serverDevice == nil || serverIP == nil {
		if debugLevel >= DebugLevelInfo {
			logging.Debugf("%s: No server device/IP configured sn=%d", prefix, serial)
		}

		return false
	}

	if len(serverDevice.MACAddress) == 0 {
		if debugLevel >= DebugLevelInfo {
			logging.Debugf("%s: Server device %s missing MAC address sn=%d",
				prefix, serverDevice.Name, serial)
		}

		return false
	}

	return true
}

// handleNBSTATIfPresent checks for and handles NBSTAT queries.
// Returns true if an NBSTAT query was handled.
func (h *DNSHandler) handleNBSTATIfPresent(
	pkt *Packet,
	ipLayer *layers.IPv4,
	udpLayer *layers.UDP,
	serverDevice *config.Device,
	dns *layers.DNS,
	packet gopacket.Packet,
	debugLevel int,
) bool {
	for _, q := range dns.Questions {
		if q.Type != layers.DNSType(dnsTypeNBSTAT) {
			continue
		}

		err := h.handleNBSTATQuery(pkt, ipLayer, udpLayer, serverDevice, dns.ID, q, packet)
		if err != nil && debugLevel >= DebugLevelInfo {
			logging.Debugf("DNS: NBSTAT handling failed: %v sn=%d", err, pkt.SerialNumber)
		}

		return true
	}

	return false
}

// extractSourceMAC extracts the source MAC address from the Ethernet layer.
func (h *DNSHandler) extractSourceMAC(packet gopacket.Packet) net.HardwareAddr {
	ethLayer := packet.Layer(layers.LayerTypeEthernet)
	if eth, ok := ethLayer.(*layers.Ethernet); ok {
		return eth.SrcMAC
	}

	return nil
}

// sendAndLogResponse sends the DNS response and logs the result.
func (h *DNSHandler) sendAndLogResponse(
	device *config.Device,
	response *layers.DNS,
	srcIP, dstIP net.IP,
	srcMAC, dstMAC net.HardwareAddr,
	dstPort layers.UDPPort,
	vlan int,
	wiredOnly bool,
	debugLevel int,
	serial int,
) {
	err := h.SendDNSResponse(device, response, srcIP, dstIP, srcMAC, dstMAC, dstPort, vlan, wiredOnly)
	if err != nil {
		if debugLevel >= DebugLevelInfo {
			logging.Debugf("DNS: Failed to send response: %v sn=%d", err, serial)
		}

		return
	}

	if debugLevel >= DebugLevelVerbose {
		logging.Debugf("DNS: Sent response with %d answers sn=%d",
			len(response.Answers), serial)
	}
}

// SendDNSResponse sends a DNS response on the request's VLAN. A tagged request
// (a tester on an 802.1Q trunk) must get a tagged reply, or the frame is dropped
// before it reaches the sender — the same reply-VLAN rule the other handlers use.
func (h *DNSHandler) SendDNSResponse(
	device *config.Device,
	response *layers.DNS,
	srcIP, dstIP net.IP,
	srcMAC, dstMAC net.HardwareAddr,
	dstPort layers.UDPPort,
	vlan int,
	wiredOnly bool,
) error {
	// Build UDP layer
	udp := &layers.UDP{
		SrcPort: dnsPort,
		DstPort: dstPort,
	}

	// Build IP layer
	ip := &layers.IPv4{
		Version:  dnsIPv4Version,
		TTL:      device.IPv4TTL(),
		Protocol: layers.IPProtocolUDP,
		SrcIP:    srcIP,
		DstIP:    dstIP,
	}

	// Build Ethernet layer
	eth := &layers.Ethernet{
		SrcMAC:       srcMAC,
		DstMAC:       dstMAC,
		EthernetType: layers.EthernetTypeIPv4,
	}

	// Serialize packet
	buf := gopacket.NewSerializeBuffer()
	opts := gopacket.SerializeOptions{
		ComputeChecksums: true,
		FixLengths:       true,
	}

	_ = udp.SetNetworkLayerForChecksum(ip) // error is non-critical for simulation

	err := gopacket.SerializeLayers(buf, opts, eth, ip, udp, response)
	if err != nil {
		return fmt.Errorf("failed to serialize DNS response: %w", err)
	}

	h.stack.mu.Lock()
	h.stack.serialNumber++
	serial := h.stack.serialNumber
	h.stack.mu.Unlock()
	return h.stack.send(&Packet{
		Buffer: buf.Bytes(), Length: len(buf.Bytes()), SerialNumber: serial,
		Device: device, generatedHost: device, VLAN: vlan, wiredOnly: wiredOnly,
	})
}

// SendDNSResponseV6 sends a DNS response over IPv6 on the request's VLAN.
func (h *DNSHandler) SendDNSResponseV6(
	response *layers.DNS,
	srcIP, dstIP net.IP,
	srcMAC, dstMAC net.HardwareAddr,
	dstPort layers.UDPPort,
	vlan int,
	wiredOnly bool,
) error {
	udp := &layers.UDP{
		SrcPort: dnsPort,
		DstPort: dstPort,
	}

	ip := &layers.IPv6{
		Version:      dnsIPv6Version,
		TrafficClass: 0,
		FlowLabel:    0,
		NextHeader:   layers.IPProtocolUDP,
		HopLimit:     dnsIPv6HopLimit,
		SrcIP:        srcIP,
		DstIP:        dstIP,
	}

	eth := &layers.Ethernet{
		SrcMAC:       srcMAC,
		DstMAC:       dstMAC,
		EthernetType: layers.EthernetTypeIPv6,
	}

	buf := gopacket.NewSerializeBuffer()
	opts := gopacket.SerializeOptions{
		ComputeChecksums: true,
		FixLengths:       true,
	}

	_ = udp.SetNetworkLayerForChecksum(ip) // error is non-critical for simulation

	err := gopacket.SerializeLayers(buf, opts, eth, ip, udp, response)
	if err != nil {
		return fmt.Errorf("failed to serialize DNS/IPv6 response: %w", err)
	}

	// Reply on the VLAN the query arrived on (0 = untagged).
	return h.stack.sendRaw(buf.Bytes(), vlan, wiredOnly)
}

// HandleQueryV6 processes a DNS query over IPv6.
func (h *DNSHandler) HandleQueryV6(
	pkt *Packet,
	packet gopacket.Packet,
	ipv6 *layers.IPv6,
	udpLayer *layers.UDP,
	devices []*config.Device,
) {
	debugLevel := h.stack.GetDebugLevel()

	dns, ok := h.parseDNSLayer(packet, debugLevel, pkt.SerialNumber, "DNS/IPv6")
	if !ok {
		return
	}

	h.stack.IncrementStat("dns_queries")

	serverDevice, serverIP := h.selectServerDevice(devices, true, ipv6.DstIP)
	if !h.validateServerDevice(serverDevice, serverIP, debugLevel, pkt.SerialNumber, "DNS/IPv6") {
		return
	}

	if h.dnsQuerySilenced(serverDevice) {
		return
	}

	if h.handleNBSTATIfPresentV6(pkt, ipv6, udpLayer, serverDevice, dns, packet, debugLevel) {
		return
	}

	dstMAC, ok := h.extractSourceMACWithValidation(packet, debugLevel, pkt.SerialNumber)
	if !ok {
		return
	}

	srcMAC := h.stack.replySourceMAC(pkt, serverDevice)
	clientIP, clientPort, vlan, serial := ipv6.SrcIP, udpLayer.SrcPort, pkt.VLAN, pkt.SerialNumber
	h.answerQuery(dns, serverDevice, debugLevel, pkt, func(response *layers.DNS, wiredOnly bool) {
		h.sendAndLogResponseV6(
			response,
			serverIP,
			clientIP,
			srcMAC,
			dstMAC,
			clientPort,
			vlan,
			wiredOnly,
			debugLevel,
			serial,
		)
	})
}

// handleNBSTATIfPresentV6 checks for and handles NBSTAT queries over IPv6.
// Returns true if an NBSTAT query was handled.
func (h *DNSHandler) handleNBSTATIfPresentV6(
	pkt *Packet,
	ipv6 *layers.IPv6,
	udpLayer *layers.UDP,
	serverDevice *config.Device,
	dns *layers.DNS,
	packet gopacket.Packet,
	debugLevel int,
) bool {
	for _, q := range dns.Questions {
		if q.Type != layers.DNSType(dnsTypeNBSTAT) {
			continue
		}

		err := h.handleNBSTATQueryV6(pkt, ipv6, udpLayer, serverDevice, dns.ID, q, packet)
		if err != nil && debugLevel >= DebugLevelInfo {
			logging.Debugf("DNS/IPv6: NBSTAT handling failed: %v sn=%d",
				err, pkt.SerialNumber)
		}

		return true
	}

	return false
}

// extractSourceMACWithValidation extracts the source MAC and validates the Ethernet layer.
func (h *DNSHandler) extractSourceMACWithValidation(
	packet gopacket.Packet,
	debugLevel int,
	serial int,
) (net.HardwareAddr, bool) {
	ethLayer := packet.Layer(layers.LayerTypeEthernet)
	if ethLayer == nil {
		if debugLevel >= DebugLevelInfo {
			logging.Debugf("DNS/IPv6: Missing Ethernet layer sn=%d", serial)
		}

		return nil, false
	}

	eth, ok := ethLayer.(*layers.Ethernet)
	if !ok {
		return nil, false
	}

	return eth.SrcMAC, true
}

// sendAndLogResponseV6 sends the DNS response over IPv6 and logs the result.
func (h *DNSHandler) sendAndLogResponseV6(
	response *layers.DNS,
	srcIP, dstIP net.IP,
	srcMAC, dstMAC net.HardwareAddr,
	dstPort layers.UDPPort,
	vlan int,
	wiredOnly bool,
	debugLevel int,
	serial int,
) {
	err := h.SendDNSResponseV6(response, srcIP, dstIP, srcMAC, dstMAC, dstPort, vlan, wiredOnly)
	if err != nil && debugLevel >= DebugLevelInfo {
		logging.Debugf("DNS/IPv6: Failed to send response: %v sn=%d", err, serial)
	}
}

// dnsResolveContext holds state for resolving DNS questions.
