// SPDX-License-Identifier: BUSL-1.1

package dot11

import (
	"encoding/binary"
	"net"
	"slices"
)

// Status is what an access point answers a sign-on with (IEEE 802.11-2020
// table 9-50).
type Status uint16

// The answers NIAC gives.
const (
	StatusSuccess         Status = 0
	StatusRefused         Status = 1
	StatusUnknownMethod   Status = 13
	StatusOutOfSequence   Status = 14
	StatusUnsupportedRate Status = 18
)

// Reason is why an access point ends an association (table 9-49).
type Reason uint16

// The reasons NIAC gives.
const (
	ReasonLeaving          Reason = 3
	ReasonInactive         Reason = 4
	ReasonFull             Reason = 5
	ReasonNotAssociated    Reason = 7
	ReasonNotAuthenticated Reason = 9
)

// OpenSystem is the authentication of a network without a password.
const OpenSystem = 0

const (
	frameProbeResponse         = 0x0050
	frameAssociationResponse   = 0x0010
	frameReassociationResponse = 0x0030

	// associationIDMarks are the two high bits every association ID carries.
	associationIDMarks = 0xc000
	basicRate          = 0x80
)

// ProbeResponse answers a client that looks for networks.
func (b Beacon) ProbeResponse(client net.HardwareAddr) ([]byte, error) {
	head, tail, err := b.Frame()
	if err != nil {
		return nil, err
	}
	// A beacon and a probe response differ in kind and receiver only.
	binary.LittleEndian.PutUint16(head, frameProbeResponse)
	copy(head[receiverOffset:], client)
	return append(head, tail...), nil
}

// AuthenticationResponse is the second and last step of an open authentication.
func (b Beacon) AuthenticationResponse(request Request, status Status) []byte {
	frame := b.header(uint16(Authentication), request.Client)
	frame = binary.LittleEndian.AppendUint16(frame, request.Algorithm)
	frame = binary.LittleEndian.AppendUint16(frame, request.Sequence+1)
	return binary.LittleEndian.AppendUint16(frame, uint16(status))
}

// AssociationResponse admits a client under an association ID, or turns it
// away with a status other than success.
func (b Beacon) AssociationResponse(request Request, id uint16, status Status) []byte {
	kind := uint16(frameAssociationResponse)
	if request.Kind == ReassociationRequest {
		kind = frameReassociationResponse
	}
	frame := b.header(kind, request.Client)
	capability := uint16(capabilityESS)
	if b.Band == Band24GHz {
		capability |= capabilityShortSlot
	}
	frame = binary.LittleEndian.AppendUint16(frame, capability)
	frame = binary.LittleEndian.AppendUint16(frame, uint16(status))
	if status != StatusSuccess {
		id = 0
	} else {
		id |= associationIDMarks
	}
	frame = binary.LittleEndian.AppendUint16(frame, id)
	if b.Band != Band24GHz {
		return appendElement(frame, elementRates, ratesOFDM())
	}
	frame = appendElement(frame, elementRates, rates24GHz())
	return appendElement(frame, elementExtendedRates, extendedRates24GHz())
}

// Goodbye ends whatever association client has, or everyone's when client is
// nil.
func (b Beacon) Goodbye(client net.HardwareAddr, reason Reason) []byte {
	if client == nil {
		client = broadcast()
	}
	return binary.LittleEndian.AppendUint16(b.header(uint16(Deauthentication), client), uint16(reason))
}

// Supports reports whether a client that lists these rates knows all that this
// access point requires.
func (b Beacon) Supports(rates []byte) bool {
	required := rates24GHz()
	if b.Band != Band24GHz {
		required = ratesOFDM()
	}
	for _, rate := range required {
		if rate&basicRate != 0 &&
			!slices.ContainsFunc(rates, func(known byte) bool { return known|basicRate == rate }) {
			return false
		}
	}
	return true
}

func (b Beacon) header(kind uint16, client net.HardwareAddr) []byte {
	frame := binary.LittleEndian.AppendUint16(make([]byte, 0, headerOctets), kind)
	frame = append(frame, make([]byte, durationOctets)...)
	frame = append(frame, client...)
	frame = append(frame, b.BSSID...) // sender
	frame = append(frame, b.BSSID...) // network
	return append(frame, make([]byte, sequenceOctets)...)
}
