package protocols

import (
	"encoding/binary"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// Additional TCP port constants for health check protocols
// Note: TCPPortHTTPS (443) is already defined in tcp.go.
const (
	TCPPortLDAP     = 389
	TCPPortLDAPS    = 636
	TCPPortRTSP     = 554
	TCPPortMySQL    = 3306
	TCPPortPostgres = 5432
	TCPPortMSSQL    = 1433
	TCPPortOPCUA    = 4840
	TCPPortSMB      = 445
)

// Health check protocol encoding constants.
const (
	// maxUint32Val is the maximum uint32 value for bounds checking.
	maxUint32Val = 0xFFFFFFFF

	// IP protocol constants for healthcheck responses.
	hcIPv4Version   = 4     // IPv4 version field
	hcIPv4IHL       = 5     // IPv4 header length (5 = 20 bytes)
	hcTCPWindowSize = 65535 // Default TCP window size
	hcTCPInitialSeq = 1000  // Initial TCP sequence number for SYN-ACK

	// SMB protocol constants.
	smbResponseLen  = 68 // SMB2 response length
	smbHeaderLen    = 64 // SMB2 header/structure size
	smb1ResponseLen = 39 // SMB1 response length

	// Protocol minimum header sizes.
	netbiosSessionHeader = 4 // NetBIOS session header minimum

	// Protocol response/parsing sizes.
	smbMinHeader         = 8  // SMB minimum header
	smbSignature         = 16 // SMB signature size
	macAddrSizeHC        = 6  // MAC address size for healthcheck
	smbMinWithNetbiosHdr = 36 // SMB minimum size with NetBIOS header
)

// HealthCheckHandler handles various health check protocol requests.
type HealthCheckHandler struct {
	stack *Stack
}

// NewHealthCheckHandler creates a new health check handler.
func NewHealthCheckHandler(stack *Stack) *HealthCheckHandler {
	return &HealthCheckHandler{
		stack: stack,
	}
}

// HandleTCPConnect handles TCP SYN for health check ports (returns SYN-ACK to indicate service is up).
func (h *HealthCheckHandler) HandleTCPConnect(
	reqPkt *Packet,
	ipLayer *layers.IPv4,
	tcpLayer *layers.TCP,
	devices []*config.Device,
	port uint16,
) {
	debugLevel := h.stack.GetDebugLevel()

	// Only respond to SYN packets
	if !tcpLayer.SYN || tcpLayer.ACK {
		return
	}

	if debugLevel >= DebugLevelInfo {
		logging.Debugf("Health check TCP SYN on port %d from %s (devices: %v)",
			port, ipLayer.SrcIP, getDeviceNames(devices))
	}

	// Send SYN-ACK to indicate service is available
	h.sendSYNACK(ipLayer, tcpLayer, devices, reqPkt)
}

// HandleSMBRequest handles SMB/CIFS connection requests.
func (h *HealthCheckHandler) HandleSMBRequest(
	reqPkt *Packet,
	ipLayer *layers.IPv4,
	tcpLayer *layers.TCP,
	devices []*config.Device,
) {
	debugLevel := h.stack.GetDebugLevel()

	if len(tcpLayer.Payload) < netbiosSessionHeader { // Minimum NetBIOS session header
		return
	}

	if debugLevel >= DebugLevelInfo {
		logging.Debugf("SMB request from %s (devices: %v)",
			ipLayer.SrcIP, getDeviceNames(devices))
	}

	response := h.generateSMBResponse(tcpLayer.Payload, devices)
	if response != nil {
		h.sendTCPResponse(ipLayer, tcpLayer, response, devices, reqPkt)
	}
}

// generateSMBResponse creates an SMB negotiate response.
func (h *HealthCheckHandler) generateSMBResponse(request []byte, devices []*config.Device) []byte {
	if len(request) < netbiosSessionHeader {
		return nil
	}

	// NetBIOS session header (4 bytes) + SMB header
	// Check for SMB signature (0xFF 'S' 'M' 'B')
	if len(request) < smbMinWithNetbiosHdr {
		return nil
	}

	// Skip NetBIOS header
	smbOffset := 4
	if request[smbOffset] != 0xFF || request[smbOffset+1] != 'S' || request[smbOffset+2] != 'M' ||
		request[smbOffset+3] != 'B' {
		// Check for SMB2
		if request[smbOffset] == 0xFE && request[smbOffset+1] == 'S' && request[smbOffset+2] == 'M' &&
			request[smbOffset+3] == 'B' {
			return h.generateSMB2Response(request, devices)
		}

		return nil
	}

	// Build SMB1 negotiate response (simplified)
	response := make([]byte, smb1ResponseLen)

	// NetBIOS header
	response[0] = 0x00 // session message
	response[1] = 0x00
	response[2] = 0x00
	response[3] = 35 // length

	// SMB header
	copy(response[4:8], []byte{0xFF, 'S', 'M', 'B'}) // signature
	response[8] = 0x72                               // Negotiate command
	// Status: SUCCESS (4 bytes)
	response[9] = 0x00
	response[10] = 0x00
	response[11] = 0x00
	response[12] = 0x00
	// Flags
	response[13] = 0x88 // case insensitive, canonicalized paths
	// Flags2
	response[14] = 0x43
	response[15] = 0xC8
	// Reserved (12 bytes)
	// TID, PID, UID, MID
	// ...remaining fields

	return response
}

// generateSMB2Response creates an SMB2 negotiate response.
func (h *HealthCheckHandler) generateSMB2Response(_ []byte, _ []*config.Device) []byte {
	// Build minimal SMB2 negotiate response
	response := make([]byte, smbResponseLen)

	// NetBIOS header
	response[0] = 0x00
	response[1] = 0x00
	response[2] = 0x00
	response[3] = smbHeaderLen

	// SMB2 header
	copy(response[4:8], []byte{0xFE, 'S', 'M', 'B'})

	// Structure size (64)
	binary.LittleEndian.PutUint16(response[8:], smbHeaderLen)

	// Credit charge
	binary.LittleEndian.PutUint16(response[10:], 0)

	// Status: SUCCESS
	binary.LittleEndian.PutUint32(response[12:], 0)

	// Command: NEGOTIATE (0x0000)
	binary.LittleEndian.PutUint16(response[16:], 0)

	// Credits granted
	binary.LittleEndian.PutUint16(response[18:], 1)

	// Flags: Server response
	binary.LittleEndian.PutUint32(response[20:], 1)

	return response
}
