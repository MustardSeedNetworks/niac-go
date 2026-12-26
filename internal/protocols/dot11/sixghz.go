// SPDX-License-Identifier: BUSL-1.1

package dot11

import (
	"encoding/binary"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// A client ignores a network on 6 GHz unless its beacon describes Wi-Fi 6
// (IEEE 802.11ax-2021), which these elements do. They promise the least an
// access point can: one stream on 20 MHz.
const (
	elementExtension      = 255
	extensionCapabilities = 35 // HE Capabilities, 9.4.2.248
	extensionOperation    = 36 // HE Operation, 9.4.2.249
	extensionBand         = 59 // HE 6 GHz Band Capabilities, 9.4.2.263

	macCapabilityOctets = 6
	phyCapabilityOctets = 11

	// oneStream allows MCS 0 to 7 on the first stream and none on the other
	// seven, two bits each.
	oneStream = 0xfffc

	// The operation parameters: 16 µs of packet extension, no limit from which
	// a client has to ask before it sends, no extended-range frames, and the
	// 6 GHz information is present.
	packetExtension16us  = 4
	noSendLimit          = 0x3ff << 4
	noExtendedRange      = 1 << 16
	informationFor6GHz   = 1 << 17
	operationParameters  = packetExtension16us | noSendLimit | noExtendedRange | informationFor6GHz
	noColour             = 0x81 // colour 1, not in use
	indoorOn20MHz        = 0    // width 20 MHz, regulatory class indoor
	lowestRateMbps       = 6
	noSpatialPowerSaving = 3 << 9
)

// wiFi6 is the elements every frame that describes a 6 GHz network ends with.
func wiFi6(channel int) []byte {
	capabilities := make([]byte, macCapabilityOctets+phyCapabilityOctets)
	capabilities = binary.LittleEndian.AppendUint16(capabilities, oneStream) // receive
	capabilities = binary.LittleEndian.AppendUint16(capabilities, oneStream) // send

	number := safeconv.Byte(channel)
	operation := binary.LittleEndian.AppendUint32(nil, operationParameters|noColour<<24)
	operation = binary.LittleEndian.AppendUint16(operation, oneStream)
	// The primary channel, and the centre of the one 20 MHz segment. The second
	// segment is for wider channels.
	operation = append(operation, number, indoorOn20MHz, number, 0, lowestRateMbps)

	elements := appendExtension(nil, extensionCapabilities, capabilities)
	elements = appendExtension(elements, extensionOperation, operation)
	return appendExtension(elements, extensionBand,
		binary.LittleEndian.AppendUint16(nil, noSpatialPowerSaving))
}

func appendExtension(frame []byte, id byte, value []byte) []byte {
	return appendElement(frame, elementExtension, append([]byte{id}, value...))
}
