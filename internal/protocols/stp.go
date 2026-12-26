package protocols

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// STP constants.
const (
	STPMulticastMAC = "01:80:C2:00:00:00"
	STPProtocolID   = 0x0000
	STPVersion      = 0x00
	STPVersionRSTP  = 0x02
	STPVersionMSTP  = 0x03
)

// BPDU types.
const (
	BPDUTypeConfig = 0x00
	BPDUTypeRST    = 0x02 // Rapid and Multiple Spanning Tree
	BPDUTypeTCN    = 0x80 // Topology Change Notification
)

// STP port states.
const (
	STPStateDisabled   = 0
	STPStateBlocking   = 1
	STPStateListening  = 2
	STPStateLearning   = 3
	STPStateForwarding = 4
)

// BPDU flags.
const (
	BPDUFlagTopologyChange    = 0x01
	BPDUFlagProposal          = 0x02
	BPDUFlagPortRoleShift     = 2 // 2 bits for port role
	BPDUPortRoleDesignated    = 3
	BPDUFlagLearning          = 0x10
	BPDUFlagForwarding        = 0x20
	BPDUFlagAgreement         = 0x40
	BPDUFlagTopologyChangeAck = 0x80
)

// Default STP timers (in seconds).
const (
	DefaultHelloTime    = 2
	DefaultMaxAge       = 20
	DefaultForwardDelay = 15
)

// stpOriginationTick is how often origination checks for due BPDUs; hello
// times are whole seconds.
const stpOriginationTick = time.Second

const (
	stpMinPacketSize  = 38 // Ethernet + LLC + BPDU
	stpMinConfigBPDU  = 35
	stpMinFrameLength = 64
)

// STPHandler handles Spanning Tree Protocol packets.
type STPHandler struct {
	mu    sync.RWMutex
	stack *Stack

	debugLevel int
}

// NewSTPHandler creates a new STP handler.
func NewSTPHandler(stack *Stack, debugLevel int) *STPHandler {
	return &STPHandler{
		stack:      stack,
		debugLevel: debugLevel,
	}
}

// originate sends BPDUs from every STP-enabled device, each at the hello
// time of its root, until ctx ends. The stack runs it as a supervised worker.
func (h *STPHandler) originate(ctx context.Context) error {
	due := h.sendDueBPDUs(time.Now(), nil)
	ticker := time.NewTicker(stpOriginationTick)
	defer ticker.Stop()
	for {
		select {
		case now := <-ticker.C:
			due = h.sendDueBPDUs(now, due)
		case <-ctx.Done():
			return nil
		}
	}
}

// sendDueBPDUs sends a BPDU from each STP-enabled device that is due by now and
// returns when each is next due. The next time is the last one plus the hello
// time, not now plus it, so tick jitter cannot stretch a 2 s hello to 3 s. A
// device that cannot advertise at the client is skipped here rather than
// refused at egress, which would count every hello as a fabric drop.
func (h *STPHandler) sendDueBPDUs(now time.Time, due map[*config.Device]time.Time) map[*config.Device]time.Time {
	h.stack.reloadMu.RLock()
	defer h.stack.reloadMu.RUnlock()

	next := make(map[*config.Device]time.Time, len(due))
	for _, device := range h.stack.AllDevices() {
		if !stpEnabled(device) || (h.stack.fabric != nil && !h.stack.fabric.advertisesAtClient(device)) {
			continue
		}
		at, scheduled := due[device]
		if scheduled && now.Before(at) {
			next[device] = at
			continue
		}
		if err := h.SendConfigBPDU(device); err != nil && h.debugLevel >= DebugLevelInfo {
			logging.Debugf("STP: BPDU from %s not sent: %v", device.Name, err)
		}
		hello := time.Duration(h.position(device).timers.hello) * time.Second
		if !scheduled || now.Sub(at) >= hello {
			at = now
		}
		next[device] = at.Add(hello)
	}
	return next
}

// HandlePacket processes an STP/RSTP BPDU packet.
func (h *STPHandler) HandlePacket(pkt *Packet) {
	h.mu.Lock()
	defer h.mu.Unlock()

	// Check minimum packet size (Ethernet header + LLC + BPDU)
	if len(pkt.Buffer) < stpMinPacketSize {
		if h.debugLevel >= DebugLevelInfo {
			logging.Debugf("STP: Packet too short sn=%d", pkt.SerialNumber)
		}

		return
	}

	// Skip Ethernet header (14 bytes)
	offset := 14

	// Parse LLC header (3 bytes)
	// DSAP=0x42, SSAP=0x42, Control=0x03
	dsap := pkt.Buffer[offset]
	ssap := pkt.Buffer[offset+1]

	if dsap != 0x42 || ssap != 0x42 {
		if h.debugLevel >= DebugLevelInfo {
			logging.Debugf("STP: Invalid LLC header sn=%d", pkt.SerialNumber)
		}

		return
	}

	offset += 3

	// Parse BPDU header
	protocolID := binary.BigEndian.Uint16(pkt.Buffer[offset : offset+2])
	version := pkt.Buffer[offset+2]
	bpduType := pkt.Buffer[offset+3]

	if protocolID != STPProtocolID {
		if h.debugLevel >= DebugLevelInfo {
			logging.Debugf("STP: Invalid protocol ID 0x%04x sn=%d", protocolID, pkt.SerialNumber)
		}

		return
	}

	if h.debugLevel >= DebugLevelVerbose {
		logging.Debugf("STP: Received BPDU version=%d type=0x%02x sn=%d",
			version, bpduType, pkt.SerialNumber)
	}

	switch bpduType {
	case BPDUTypeConfig, BPDUTypeRST:
		h.handleConfigBPDU(pkt, offset)
	case BPDUTypeTCN:
		h.handleTCN(pkt)
	default:
		if h.debugLevel >= DebugLevelInfo {
			logging.Debugf("STP: Unknown BPDU type 0x%02x sn=%d", bpduType, pkt.SerialNumber)
		}
	}
}

// handleConfigBPDU processes a Configuration BPDU, or an RST or MST one, which
// begins with the same fields.
func (h *STPHandler) handleConfigBPDU(pkt *Packet, offset int) {
	data := pkt.Buffer[offset:]

	// Parse Configuration BPDU fields
	if len(data) < stpMinConfigBPDU {
		if h.debugLevel >= DebugLevelInfo {
			logging.Debugf("STP: Config BPDU too short sn=%d", pkt.SerialNumber)
		}

		return
	}

	// Only logged: the simulated bridges' positions come from the authored
	// topology (electSpanningTree), and libpcap hands back the stack's own
	// BPDUs too.
	flags := data[4]
	rootID := binary.BigEndian.Uint64(data[5:13])
	rootPathCost := binary.BigEndian.Uint32(data[13:17])
	bridgeID := binary.BigEndian.Uint64(data[17:25])
	portID := binary.BigEndian.Uint16(data[25:27])

	if h.debugLevel >= DebugLevelInfo {
		tcFlag := (flags & BPDUFlagTopologyChange) != 0
		tcAckFlag := (flags & BPDUFlagTopologyChangeAck) != 0

		logging.Debugf(
			"STP: Config BPDU - Root=0x%016x Cost=%d Bridge=0x%016x Port=%d TC=%v TCAck=%v sn=%d",
			rootID,
			rootPathCost,
			bridgeID,
			portID,
			tcFlag,
			tcAckFlag,
			pkt.SerialNumber,
		)
	}
}

// handleTCN processes a Topology Change Notification BPDU.
func (h *STPHandler) handleTCN(pkt *Packet) {
	if h.debugLevel >= DebugLevelInfo {
		logging.Debugf("STP: Topology Change Notification received sn=%d", pkt.SerialNumber)
	}
	// In a real implementation, this would trigger topology change procedures
	// For simulation, we just log it
}

// SendConfigBPDU sends the BPDU a device repeats every hello time.
func (h *STPHandler) SendConfigBPDU(device *config.Device) error {
	if len(device.MACAddress) == 0 {
		return ErrDeviceNoMACAddress
	}

	if device.STPConfig != nil && !device.STPConfig.Enabled {
		return nil
	}

	frame, err := h.bpduFrame(device, false)
	if err != nil {
		return err
	}

	h.stack.mu.Lock()
	h.stack.serialNumber++
	serialNum := h.stack.serialNumber
	h.stack.mu.Unlock()

	h.stack.Send(&Packet{
		Buffer:       frame,
		Length:       len(frame),
		SerialNumber: serialNum,
		Device:       device,
		VLAN:         h.stack.discoveryVLAN(device),
	})

	if h.debugLevel >= DebugLevelInfo {
		logging.Debugf("STP: Sent BPDU from %s sn=%d", device.Name, serialNum)
	}

	return nil
}

func (h *STPHandler) bpduFrame(device *config.Device, topologyChange bool) ([]byte, error) {
	destination, err := net.ParseMAC(STPMulticastMAC)
	if err != nil {
		return nil, fmt.Errorf("failed to parse STP multicast MAC: %w", err)
	}
	return buildBPDU(destination, device, h.position(device), topologyChange), nil
}

// position is the device's place in the elected tree. A device outside it (STP
// not enabled) speaks as a root.
func (h *STPHandler) position(device *config.Device) stpPosition {
	if position, elected := h.stack.spanningTree[device]; elected {
		return position
	}
	return rootPosition(device)
}

// makeBridgeID puts the bridge priority in the top two octets over the MAC.
func makeBridgeID(priority uint16, mac net.HardwareAddr) uint64 {
	var id [8]byte
	binary.BigEndian.PutUint16(id[:], priority)
	copy(id[2:], mac)
	return binary.BigEndian.Uint64(id[:])
}

// GetPortState returns the current STP port state.
func (h *STPHandler) GetPortState() int {
	// For simulation, we assume ports are always forwarding
	return STPStateForwarding
}

// SetDebugLevel updates the debug level.
func (h *STPHandler) SetDebugLevel(level int) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.debugLevel = level
}
