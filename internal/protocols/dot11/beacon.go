// SPDX-License-Identifier: BUSL-1.1

// Package dot11 builds the 802.11 frames a simulated access point sends.
package dot11

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// Band is the spectrum a radio works in, in the scenario's own words.
type Band string

// The bands a beacon can be built for. 6 GHz is not one: clients ignore a
// network there unless its beacon describes Wi-Fi 6 operation.
const (
	Band24GHz Band = "2.4GHz"
	Band5GHz  Band = "5GHz"
)

const (
	// BeaconInterval is the time between beacons in units of 1.024 ms, the
	// value nearly every access point ships with.
	BeaconInterval = 100

	maxSSIDOctets = 32
	macOctets     = 6

	frameControlBeacon = 0x0080 // management frame, subtype 8, on the wire little-endian

	capabilityESS       = 0x0001
	capabilityPrivacy   = 0x0010
	capabilityShortSlot = 0x0400

	elementSSID          = 0
	elementRates         = 1
	elementDSChannel     = 3
	elementERP           = 42
	elementSecurity      = 48
	elementExtendedRates = 50

	base24MHz        = 2407
	channel14        = 14
	channel14MHz     = 2484
	base5MHz         = 5000
	channelSpacing   = 5
	timestampOctets  = 8
	sequenceOctets   = 2
	durationOctets   = 2
	headerAddresses  = 3
	fixedFieldOctets = timestampOctets + 4
)

var (
	// ErrBeaconInvalid means a radio's settings cannot be put in a beacon.
	ErrBeaconInvalid = errors.New("radio settings do not fit a beacon")
	// ErrChannelUnknown means a channel number has no frequency in its band.
	ErrChannelUnknown = errors.New("channel is not in this band")
)

// Beacon is what an open access point announces about itself.
type Beacon struct {
	SSID    string
	BSSID   net.HardwareAddr
	Band    Band
	Channel int
	// Secured announces WPA2 with a passphrase, and AES for everything.
	Secured bool
}

// Security is the element (RSNE) that says so: version 1, CCMP for the group
// and for each client, a pre-shared key, no options.
func Security() []byte {
	return []byte{
		elementSecurity, 20, 1, 0, 0x00, 0x0f, 0xac, 4, 1, 0, 0x00, 0x0f, 0xac, 4, 1, 0, 0x00, 0x0f, 0xac, 2, 0, 0,
	}
}

func (b Beacon) capability() uint16 {
	capability := uint16(capabilityESS)
	if b.Band == Band24GHz {
		capability |= capabilityShortSlot
	}
	if b.Secured {
		capability |= capabilityPrivacy
	}
	return capability
}

// Frame returns the beacon in the two parts the kernel takes: everything
// before the traffic map, which it writes itself, and the elements after it.
func (b Beacon) Frame() ([]byte, []byte, error) {
	if len(b.SSID) == 0 || len(b.SSID) > maxSSIDOctets || len(b.BSSID) != macOctets {
		return nil, nil, ErrBeaconInvalid
	}
	if _, err := FrequencyMHz(b.Band, b.Channel); err != nil {
		return nil, nil, err
	}
	head := make([]byte, 0, durationOctets+headerAddresses*macOctets+fixedFieldOctets+maxSSIDOctets)
	head = binary.LittleEndian.AppendUint16(head, frameControlBeacon)
	head = append(head, make([]byte, durationOctets)...)
	head = append(head, broadcast()...)
	head = append(head, b.BSSID...) // sender
	head = append(head, b.BSSID...) // network
	head = append(head, make([]byte, sequenceOctets+timestampOctets)...)
	head = binary.LittleEndian.AppendUint16(head, BeaconInterval)

	if b.Band != Band24GHz {
		head = binary.LittleEndian.AppendUint16(head, b.capability())
		head = appendElement(head, elementSSID, []byte(b.SSID))
		head = appendElement(head, elementRates, ratesOFDM())
		if b.Secured {
			return head, Security(), nil
		}
		return head, nil, nil
	}
	head = binary.LittleEndian.AppendUint16(head, b.capability())
	head = appendElement(head, elementSSID, []byte(b.SSID))
	head = appendElement(head, elementRates, rates24GHz())
	head = appendElement(head, elementDSChannel, []byte{safeconv.Byte(b.Channel)})
	tail := appendElement(nil, elementERP, []byte{0})
	if b.Secured {
		tail = append(tail, Security()...)
	}
	return head, appendElement(tail, elementExtendedRates, extendedRates24GHz()), nil
}

// FrequencyMHz is the centre of a 20 MHz channel.
func FrequencyMHz(band Band, channel int) (uint32, error) {
	const last24, first5, last5 = 13, 32, 177
	switch {
	case band == Band24GHz && channel == channel14:
		return channel14MHz, nil
	case band == Band24GHz && channel >= 1 && channel <= last24:
		return centre(base24MHz, channel), nil
	case band == Band5GHz && channel >= first5 && channel <= last5:
		return centre(base5MHz, channel), nil
	default:
		return 0, fmt.Errorf("%w: %s channel %d", ErrChannelUnknown, band, channel)
	}
}

func centre(base, channel int) uint32 { return safeconv.Uint32(base + channelSpacing*channel) }

func broadcast() net.HardwareAddr { return net.HardwareAddr{0xff, 0xff, 0xff, 0xff, 0xff, 0xff} }

func appendElement(frame []byte, id byte, value []byte) []byte {
	frame = append(frame, id, safeconv.Byte(len(value)))
	return append(frame, value...)
}

// Rates are in units of 500 kbit/s; the high bit marks one every client must
// support to join.

// rates24GHz is 1, 2, 5.5 and 11 (basic), then 6, 9, 12 and 18 Mbit/s.
func rates24GHz() []byte { return []byte{0x82, 0x84, 0x8b, 0x96, 0x0c, 0x12, 0x18, 0x24} }

// extendedRates24GHz is 24, 36, 48 and 54 Mbit/s.
func extendedRates24GHz() []byte { return []byte{0x30, 0x48, 0x60, 0x6c} }

// ratesOFDM is 6 to 54 Mbit/s with 6, 12 and 24 basic.
func ratesOFDM() []byte { return []byte{0x8c, 0x12, 0x98, 0x24, 0xb0, 0x48, 0x60, 0x6c} }
