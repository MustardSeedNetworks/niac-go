package protocols

import (
	"cmp"
	"encoding/binary"
	"net"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// BPDU encoding (802.1D-2004 clause 9, 802.1Q clause 14).
const (
	stpLLCDSAP    = 0x42 // LLC DSAP for STP
	stpLLCSSAP    = 0x42 // LLC SSAP for STP
	stpLLCControl = 0x03 // LLC Control field
	stpLLCLength  = 3

	stpDefaultPortID = 0x8001 // priority 128, port 1
	stpTimerScale    = 256    // timers count 1/256ths of a second
	stpMaxSeconds    = 255    // the most those 16 bits hold

	// stpFlagsForwardingPort is what a designated port in the forwarding state
	// sends.
	stpFlagsForwardingPort = BPDUPortRoleDesignated<<BPDUFlagPortRoleShift | BPDUFlagLearning | BPDUFlagForwarding

	// mstVersion3Length is the version 3 part without any further instance.
	mstVersion3Length = 64
	mstNameLength     = 32
	mstMaxHops        = 20
)

// mstDefaultDigest is the configuration digest of a region that maps every VLAN
// to the internal instance, which is how a switch starts out.
func mstDefaultDigest() []byte {
	return []byte{0xac, 0x36, 0x17, 0x7f, 0x50, 0x28, 0x3c, 0xd4, 0xb8, 0x38, 0x21, 0xd8, 0xab, 0x26, 0xde, 0x62}
}

// buildBPDU builds the frame a designated port of device sends in its version
// of the protocol.
func buildBPDU(destination net.HardwareAddr, device *config.Device, position stpPosition, topologyChange bool) []byte {
	version := stpVersion(device)
	bpduType, flags, bridge := byte(BPDUTypeConfig), byte(0), stpBridgeID(device)
	if version != STPVersion {
		bpduType, flags = BPDUTypeRST, stpFlagsForwardingPort
	}
	if topologyChange {
		flags |= BPDUFlagTopologyChange
	}
	if version == STPVersionMSTP {
		bridge = position.regionalRoot
	}

	bpdu := binary.BigEndian.AppendUint16(nil, STPProtocolID)
	bpdu = append(bpdu, version, bpduType, flags)
	bpdu = binary.BigEndian.AppendUint64(bpdu, position.root)
	bpdu = binary.BigEndian.AppendUint32(bpdu, position.cost)
	bpdu = binary.BigEndian.AppendUint64(bpdu, bridge)
	bpdu = binary.BigEndian.AppendUint16(bpdu, stpDefaultPortID)
	timers := position.timers
	for _, seconds := range []uint16{position.age, timers.maxAge, timers.hello, timers.forwardDelay} {
		bpdu = binary.BigEndian.AppendUint16(bpdu, seconds*stpTimerScale)
	}
	if version != STPVersion {
		bpdu = append(bpdu, 0) // version 1 length
	}
	if version == STPVersionMSTP {
		bpdu = appendInternalInstance(bpdu, device, position)
	}

	frame := make([]byte, 0, ethernetHeaderSize+stpLLCLength+len(bpdu))
	frame = append(frame, destination...)
	frame = append(frame, device.MACAddress...)
	frame = binary.BigEndian.AppendUint16(frame, safeconv.Uint16(stpLLCLength+len(bpdu)))
	frame = append(frame, stpLLCDSAP, stpLLCSSAP, stpLLCControl)
	frame = append(frame, bpdu...)
	for len(frame) < stpMinFrameLength {
		frame = append(frame, 0)
	}
	return frame
}

// appendInternalInstance appends the version 3 part of an MST BPDU: the region,
// which has no name and revision 0, and the place in its internal tree.
func appendInternalInstance(bpdu []byte, device *config.Device, position stpPosition) []byte {
	bpdu = binary.BigEndian.AppendUint16(bpdu, mstVersion3Length)
	bpdu = append(bpdu, 0) // format selector
	bpdu = append(bpdu, make([]byte, mstNameLength)...)
	bpdu = binary.BigEndian.AppendUint16(bpdu, 0) // revision
	bpdu = append(bpdu, mstDefaultDigest()...)
	bpdu = binary.BigEndian.AppendUint32(bpdu, position.internalCost)
	bpdu = binary.BigEndian.AppendUint64(bpdu, stpBridgeID(device))
	return append(bpdu, mstMaxHops-position.internalHops)
}

// stpVersion is the protocol version identifier of the device's BPDUs.
func stpVersion(device *config.Device) byte {
	if device.STPConfig != nil {
		switch device.STPConfig.Version {
		case config.STPVersionRapid:
			return STPVersionRSTP
		case config.STPVersionMultiple:
			return STPVersionMSTP
		}
	}
	return STPVersion
}

type stpTimers struct {
	hello        uint16
	maxAge       uint16
	forwardDelay uint16
}

// stpTimersOf returns the times the device would give a tree of which it is the
// root.
func stpTimersOf(device *config.Device) stpTimers {
	timers := stpTimers{hello: DefaultHelloTime, maxAge: DefaultMaxAge, forwardDelay: DefaultForwardDelay}
	if stp := device.STPConfig; stp != nil {
		timers.hello = cmp.Or(stp.HelloTime, timers.hello)
		timers.maxAge = cmp.Or(stp.MaxAge, timers.maxAge)
		timers.forwardDelay = cmp.Or(stp.ForwardDelay, timers.forwardDelay)
	}
	return timers
}
