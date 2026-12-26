package protocols

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// EDP protocol constants.
const (
	// EDPMulticastMAC is the EDP multicast destination MAC address (00:E0:2B:00:00:00).
	EDPMulticastMAC = "00:E0:2B:00:00:00"

	// EDPAdvertiseInterval is the default EDP advertisement interval.
	EDPAdvertiseInterval = config.DefaultEDPAdvertiseInterval * time.Second

	// EDPDefaultTTL is the default neighbor aging in seconds.
	EDPDefaultTTL = 120

	// EDPVersion is the EDP protocol version.
	EDPVersion = 1
)

// EDP TLV Types. Values verified against Wireshark's packet-extreme.c EDP
// dissector (edp_type_vals) — the only public reference for this
// Extreme-proprietary protocol, since Extreme's own spec is not published.
const (
	EDPTLVTypeNull    = 0x00 // End marker
	EDPTLVTypeDisplay = 0x01 // Device display string (MIB-II sysName-style)
	EDPTLVTypeInfo    = 0x02 // Info TLV (slot/port/version)
	EDPTLVTypeVlan    = 0x05 // VLAN info TLV
	EDPTLVTypeESRP    = 0x08 // Extreme Standby Router Protocol TLV

	// edpTLVMarker prefixes every TLV (marker + type + length), verified
	// against tcpdump/Wireshark decode — it is not itself a TLV type.
	edpTLVMarker = 0x99
)

// EDP encoding constants. The wire layout below (LLC/SNAP + 16-byte EDP
// header + marker-prefixed TLVs) is taken from Wireshark's packet-extreme.c
// dissector, the only public description of this Extreme-proprietary
// protocol. tcpdump has no EDP or Extreme-OUI decoder at all (verified
// against tcpdump/oui.c and print-llc.c upstream), so it can only confirm
// the 802.3 + LLC/SNAP framing (DSAP/SSAP/Control/OUI/PID at the right
// offsets) — not the EDP layer itself. tshark, which links Wireshark's
// packet-extreme.c, decodes a built frame end to end as "eth:llc:edp" with
// a verified-good checksum and the correct Display string.
const (
	// edpLLCSNAPHeaderSize is the LLC/SNAP header size in bytes: DSAP(1) +
	// SSAP(1) + Control(1) + OUI(3) + Protocol Type(2).
	edpLLCSNAPHeaderSize = 8

	// EDPOrgCode is the Extreme Networks OUI carried in the SNAP header.
	EDPOrgCode = 0x00E02B

	// edpProtocolType is the SNAP protocol type identifying EDP (Wireshark:
	// dissector_add_uint("llc.extreme_pid", 0x00bb, edp_handle)).
	edpProtocolType = 0x00BB

	// edpHeaderSize is the fixed EDP header size in bytes: Version(1) +
	// Reserved(1) + Length(2) + Checksum(2) + Sequence(2) + Machine ID
	// Type(2) + Machine ID MAC(6).
	edpHeaderSize = 16

	edpReservedByte      = 0x00   // reserved/null byte
	edpSeqNumHigh        = 0x00   // sequence number high byte (initial value)
	edpSeqNumLow         = 0x01   // sequence number low byte (initial value)
	edpMachineIDTypeMAC  = 0x0000 // machine ID type: MAC address follows
	edpMachineIDTypeSize = 2      // machine ID type field size in bytes
	edpMaxLen            = 65535  // max uint16 for lengths
	edpTLVHeaderSize     = 4      // TLV header size (Marker 1 + Type 1 + Length 2), length field includes this header
	edpChecksumByteShift = 8      // Bit shift for high byte in checksum
	edpChecksumWordShift = 16     // Bit shift for folding 32-bit to 16-bit
	edpChecksumWordMask  = 0xffff // Mask for 16-bit value in checksum fold
	edpChecksumSize      = 2      // Checksum size in bytes

	// The Info TLV after its header: slot(2), port(2), virtual chassis(2),
	// reserved(6), version(4), virtual chassis connections(16).
	edpInfoVersion = 16
	edpInfoLen     = 36

	// The VLAN TLV after its header: flags(1), reserved(1), VLAN ID(2),
	// reserved(4), address(4), name.
	edpVLANAddress    = 12
	edpVLANName       = 16
	edpVLANHasAddress = 0x80
	edpDefaultVLAN    = "Default"
)

// EDPHandler handles EDP advertisements.
type EDPHandler struct {
	stack *Stack
}

// NewEDPHandler creates a new EDP handler.
func NewEDPHandler(stack *Stack) *EDPHandler {
	return &EDPHandler{
		stack: stack,
	}
}

// advertise sends EDP advertisements for every device now and then at the
// device's own interval until ctx ends. The stack runs it as a supervised worker.
func (h *EDPHandler) advertise(ctx context.Context) error {
	if h.stack.GetDebugLevel() >= 1 {
		logging.ProtocolLogf(
			ctx,
			"EDP",
			logging.LevelInfo,
			"Starting periodic advertisements (interval: %v)",
			EDPAdvertiseInterval,
		)
	}

	var schedule advertiseSchedule

	return schedule.run(ctx, h.sendDue)
}

// sendDue sends EDP advertisements for the devices whose interval has passed and
// returns how long until the next one is due.
func (h *EDPHandler) sendDue(schedule *advertiseSchedule, now time.Time) time.Duration {
	h.stack.reloadMu.RLock()
	defer h.stack.reloadMu.RUnlock()

	return schedule.pass(h.stack.AllDevices(), now, EDPAdvertiseInterval, h.interval, h.sendAdvertisement)
}

// interval is how often a device advertises EDP, or zero when it does not.
func (h *EDPHandler) interval(device *config.Device) time.Duration {
	if len(device.MACAddress) == 0 {
		return 0
	}

	// EDP is Extreme-proprietary. Most real-world devices don't
	// emit it — only ExtremeWare/EXOS hardware does. We require
	// explicit opt-in (EDPConfig != nil && Enabled) so Cisco /
	// Juniper / generic devices in mixed-vendor configs don't
	// announce themselves on a protocol they'd never actually run.
	// Closes the "every device emits EDP" bug observed via the
	// Neighbors page in v0.67.x.
	if device.EDPConfig == nil || !device.EDPConfig.Enabled {
		return 0
	}

	return advertiseEvery(device.EDPConfig.AdvertiseInterval, EDPAdvertiseInterval)
}

// sendAdvertisement sends one device's EDP advertisement.
func (h *EDPHandler) sendAdvertisement(device *config.Device) {
	debugLevel := h.stack.GetDebugLevel()

	// Build and send EDP frame
	frame := h.buildEDPFrame(device)
	if frame != nil {
		h.sendFrame(device, frame)
		if debugLevel >= DebugLevelVerbose {
			logging.ProtocolLogf(
				context.Background(),
				"EDP",
				logging.LevelInfo,
				"Sent advertisement for %s (%d bytes)",
				device.Name,
				len(frame),
			)
		}
	}
}

// buildEDPFrame constructs an EDP frame for a device: LLC/SNAP header
// followed by the 16-byte EDP header and marker-prefixed TLVs. Layout
// verified against Wireshark's packet-extreme.c EDP dissector and confirmed
// by decoding a built frame with tcpdump -v.
func (h *EDPHandler) buildEDPFrame(device *config.Device) []byte {
	var payload []byte

	// Version (1 byte)
	payload = append(payload, EDPVersion)

	// Reserved (1 byte)
	payload = append(payload, edpReservedByte)

	// Length (2 bytes) placeholder, filled in once the TLVs are appended below.
	payload = append(payload, edpReservedByte, edpReservedByte)

	// Checksum (2 bytes) placeholder, filled in last, over the whole
	// header+TLVs with this field zeroed.
	payload = append(payload, edpReservedByte, edpReservedByte)

	// Sequence number (2 bytes) - could be incremented, using initial value
	payload = append(payload, edpSeqNumHigh, edpSeqNumLow)

	// Machine ID: 2-byte type (0x0000 = MAC follows) + 6-byte system MAC.
	midType := make([]byte, edpMachineIDTypeSize)
	binary.BigEndian.PutUint16(midType, edpMachineIDTypeMAC)
	payload = append(payload, midType...)
	payload = append(payload, device.MACAddress[:min(len(device.MACAddress), SizeOfMac)]...)

	for len(payload) < edpHeaderSize {
		payload = append(payload, edpReservedByte)
	}

	// Add TLVs
	payload = append(payload, h.buildDisplayTLV(device)...)
	payload = append(payload, h.buildInfoTLV(device)...)
	payload = append(payload, h.buildVLANTLV(device)...)

	// Add NULL TLV (end marker)
	payload = append(payload, h.buildNullTLV()...)

	// Length (2 bytes): total size of header + TLVs.
	length := min(len(payload), edpMaxLen)
	binary.BigEndian.PutUint16(payload[2:4], safeconv.Uint16(length))

	// Checksum (2 bytes): standard Internet checksum over the whole
	// header+TLVs with the checksum field itself zeroed (still zero here).
	checksum := h.calculateChecksum(payload)
	binary.BigEndian.PutUint16(payload[4:6], checksum)

	// Prepend the LLC/SNAP header (DSAP/SSAP 0xAA, OUI 00:E0:2B, protocol
	// type 0x00BB) — EDP is SNAP-encapsulated, not carried by a custom
	// EtherType.
	frame := make([]byte, 0, edpLLCSNAPHeaderSize+len(payload))
	frame = append(frame, h.buildLLCSNAPHeader()...)
	frame = append(frame, payload...)

	return frame
}

// buildLLCSNAPHeader builds the LLC/SNAP header for EDP.
func (h *EDPHandler) buildLLCSNAPHeader() []byte {
	header := make([]byte, edpLLCSNAPHeaderSize)

	// LLC header (3 bytes)
	header[0] = 0xAA // DSAP
	header[1] = 0xAA // SSAP
	header[2] = 0x03 // Control (UI)

	// SNAP header (5 bytes): OUI (3 bytes) 00:E0:2B (Extreme Networks)
	header[3] = 0x00
	header[4] = 0xE0
	header[5] = 0x2B

	// Protocol Type (2 bytes): 0x00BB (EDP)
	binary.BigEndian.PutUint16(header[6:8], edpProtocolType)

	return header
}

// buildDisplayTLV builds the Display TLV, a text that ends with a zero byte.
func (h *EDPHandler) buildDisplayTLV(device *config.Device) []byte {
	display := fmt.Sprintf("%s (%s)", device.Name, device.Type)
	if device.EDPConfig != nil && device.EDPConfig.DisplayString != "" {
		display = device.EDPConfig.DisplayString
	}
	display = display[:min(len(display), edpMaxLen-edpTLVHeaderSize-1)]

	tlv := make([]byte, edpTLVHeaderSize+len(display)+1)
	tlv[0] = edpTLVMarker
	tlv[1] = EDPTLVTypeDisplay
	binary.BigEndian.PutUint16(tlv[2:4], safeconv.Uint16(len(tlv)))
	copy(tlv[edpTLVHeaderSize:], display)

	return tlv
}

// buildInfoTLV builds the Info TLV: the port the frame leaves by and the
// software version, all of them numbers.
func (h *EDPHandler) buildInfoTLV(device *config.Device) []byte {
	slot, port := edpSlotAndPort(h.stack.advertisedPortName(device, "", ""))
	var version [4]byte
	if device.EDPConfig != nil && device.EDPConfig.VersionString != "" {
		// A version without a number does not load.
		version, _ = config.EDPVersion(device.EDPConfig.VersionString)
	}

	tlv := make([]byte, edpInfoLen)
	tlv[0] = edpTLVMarker
	tlv[1] = EDPTLVTypeInfo
	binary.BigEndian.PutUint16(tlv[2:4], edpInfoLen)
	binary.BigEndian.PutUint16(tlv[4:6], slot)
	binary.BigEndian.PutUint16(tlv[6:8], port)
	copy(tlv[edpInfoVersion:], version[:])

	return tlv
}

// edpSlotAndPort reads the slot and the port out of an interface name, as EDP
// counts them: from 0, where the names on the chassis count from 1. A name with
// one number is a port in the first slot.
func edpSlotAndPort(name string) (uint16, uint16) {
	name, _, _ = strings.Cut(name, ".")
	numbers := strings.FieldsFunc(name, func(r rune) bool { return r < '0' || r > '9' })
	if len(numbers) == 0 {
		return 0, 0
	}
	fromZero := func(number string) uint16 {
		value, err := strconv.ParseUint(number, 10, 16)
		if err != nil || value == 0 {
			return 0
		}
		return uint16(value - 1)
	}
	port := fromZero(numbers[len(numbers)-1])
	if len(numbers) == 1 {
		return 0, port
	}

	return fromZero(numbers[0]), port
}

// buildVLANTLV builds the VLAN TLV of the untagged VLAN, which carries the
// device's address; nil for a device without an IPv4 address, the only kind the
// field holds.
func (h *EDPHandler) buildVLANTLV(device *config.Device) []byte {
	address := h.stack.firstStateIPv4Address(device).To4()
	if address == nil {
		return nil
	}

	tlv := make([]byte, edpVLANName+len(edpDefaultVLAN)+1)
	tlv[0] = edpTLVMarker
	tlv[1] = EDPTLVTypeVlan
	tlv[3] = byte(edpVLANName + len(edpDefaultVLAN) + 1)
	tlv[edpTLVHeaderSize] = edpVLANHasAddress
	copy(tlv[edpVLANAddress:], address)
	copy(tlv[edpVLANName:], edpDefaultVLAN)

	return tlv
}

// buildNullTLV builds the NULL TLV (end marker).
func (h *EDPHandler) buildNullTLV() []byte {
	// NULL TLV: Marker (1 byte) + Type (1 byte, 0x00) + Length (2 bytes,
	// value 4 — the header size, since Null carries no value).
	return []byte{edpTLVMarker, EDPTLVTypeNull, 0x00, edpTLVHeaderSize}
}

// calculateChecksum calculates the EDP checksum.
func (h *EDPHandler) calculateChecksum(data []byte) uint16 {
	// Standard Internet checksum
	sum := uint32(0)

	// Sum 16-bit words
	for i := 0; i < len(data)-1; i += 2 {
		sum += uint32(binary.BigEndian.Uint16(data[i : i+2]))
	}

	// Handle odd byte
	if len(data)%edpChecksumSize == 1 {
		sum += uint32(data[len(data)-1]) << edpChecksumByteShift
	}

	// Fold 32-bit sum to 16 bits
	for sum > edpChecksumWordMask {
		sum = (sum >> edpChecksumWordShift) + (sum & edpChecksumWordMask)
	}

	// Return one's complement
	return ^uint16(sum)
}

// sendFrame sends an EDP frame (LLC/SNAP header + EDP header + TLVs) inside
// an 802.3 Ethernet frame with a length field, matching real EDP encapsulation.
func (h *EDPHandler) sendFrame(device *config.Device, edpFrame []byte) {
	_ = sendDiscoveryFrame(EDPMulticastMAC, device, edpFrame, h.stack)
}

// edpParsedData holds the parsed data from an EDP packet.
type edpParsedData struct {
	deviceID string
	display  string
	port     string
	version  string
	address  string
}

// parseEDPHeader parses the fixed 16-byte EDP header and returns the machine
// ID (system MAC, formatted) and the cursor to the first TLV. Returns empty
// string and -1 if parsing fails.
func parseEDPHeader(payload []byte) (string, int) {
	if len(payload) < edpHeaderSize {
		return "", -1
	}

	dataLength := int(binary.BigEndian.Uint16(payload[2:4]))
	if dataLength < edpHeaderSize || dataLength > len(payload) {
		return "", -1
	}

	machineID := net.HardwareAddr(payload[10:16]).String()

	return machineID, edpHeaderSize
}

// parseEDPTLVs parses marker-prefixed TLVs from the payload starting at
// cursor, up to boundary (the EDP header's Length field).
func parseEDPTLVs(payload []byte, cursor int, boundary int) edpParsedData {
	if boundary > len(payload) {
		boundary = len(payload)
	}

	var parsed edpParsedData
	for cursor < boundary {
		if cursor+edpTLVHeaderSize > boundary || payload[cursor] != edpTLVMarker {
			break
		}

		tlvLen := int(binary.BigEndian.Uint16(payload[cursor+2 : cursor+4]))
		if tlvLen < edpTLVHeaderSize || cursor+tlvLen > boundary {
			break
		}

		tlv := payload[cursor : cursor+tlvLen]
		cursor += tlvLen

		switch tlv[1] {
		case EDPTLVTypeDisplay:
			// A switch sends its whole buffer, with leftovers after the text.
			text, _, _ := bytes.Cut(tlv[edpTLVHeaderSize:], []byte{0})
			parsed.display = strings.TrimSpace(string(text))
		case EDPTLVTypeInfo:
			parsed.readInfo(tlv)
		case EDPTLVTypeVlan:
			parsed.readVLAN(tlv)
		case EDPTLVTypeNull:
			return parsed
		}
	}

	return parsed
}

// readInfo reads an Info TLV.
func (d *edpParsedData) readInfo(tlv []byte) {
	if len(tlv) < edpInfoLen {
		return
	}
	d.port = fmt.Sprintf("%d:%d",
		int(binary.BigEndian.Uint16(tlv[4:6]))+1, int(binary.BigEndian.Uint16(tlv[6:8]))+1)
	version := tlv[edpInfoVersion:]
	d.version = fmt.Sprintf("%d.%d.%d.%d", version[0], version[1], version[2], version[3])
}

// readVLAN takes the address of the first VLAN that has one.
func (d *edpParsedData) readVLAN(tlv []byte) {
	if d.address != "" || len(tlv) < edpVLANName || tlv[edpTLVHeaderSize]&edpVLANHasAddress == 0 {
		return
	}
	if address := net.IP(tlv[edpVLANAddress:edpVLANName]); !address.IsUnspecified() {
		d.address = address.String()
	}
}

// buildEDPNeighborRecord creates a neighbor record from parsed EDP data.
func buildEDPNeighborRecord(deviceName string, parsed edpParsedData) NeighborRecord {
	return NeighborRecord{
		Protocol:          ProtocolEDP,
		LocalDevice:       deviceName,
		RemoteDevice:      coalesceStrings(parsed.display, parsed.deviceID),
		RemoteChassisID:   parsed.deviceID,
		RemotePort:        parsed.port,
		Description:       parsed.version,
		ManagementAddress: parsed.address,
		TTL:               time.Duration(EDPDefaultTTL) * time.Second,
	}
}

// HandlePacket parses incoming Extreme Discovery Protocol frames and records neighbors.
func (h *EDPHandler) HandlePacket(pkt *Packet) {
	payload, ok := ethernetPayload(pkt.Buffer)
	if !ok {
		return
	}

	// EDP is LLC/SNAP encapsulated; strip the 8-byte LLC/SNAP header if present.
	if len(payload) >= edpLLCSNAPHeaderSize && payload[0] == 0xAA && payload[1] == 0xAA {
		payload = payload[edpLLCSNAPHeaderSize:]
	}

	deviceID, cursor := parseEDPHeader(payload)
	if cursor < 0 {
		return
	}

	dataLength := int(binary.BigEndian.Uint16(payload[2:4]))
	parsed := parseEDPTLVs(payload, cursor, dataLength)
	parsed.deviceID = deviceID

	device := h.stack.selectDiscoveryDevice(ProtocolEDP)
	if device == nil {
		return
	}

	// A switch names its port and its VLANs in frames of their own.
	if parsed.port == "" {
		h.stack.neighbors.setEDPAddress(device.Name, parsed.deviceID, parsed.address)
		return
	}

	entry := buildEDPNeighborRecord(device.Name, parsed)

	if h.stack.GetDebugLevel() >= DebugLevelInfo && entry.RemoteDevice != "" {
		logging.ProtocolLogf(context.Background(), "EDP", logging.LevelInfo, "Neighbor %s via %s (local %s)",
			entry.RemoteDevice, entry.RemotePort, entry.LocalDevice)
	}

	h.stack.recordNeighbor(entry)
}
