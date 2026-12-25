// SPDX-License-Identifier: BUSL-1.1

package dot11

import (
	"bytes"
	"encoding/binary"
	"net"
	"slices"
)

// Kind is a management frame a client sends to an access point. The values are
// the first two octets of the frame, read little-endian.
type Kind uint16

// The frames an access point answers or acts on.
const (
	AssociationRequest   Kind = 0x0000
	ReassociationRequest Kind = 0x0020
	ProbeRequest         Kind = 0x0040
	Disassociation       Kind = 0x00a0
	Authentication       Kind = 0x00b0
	Deauthentication     Kind = 0x00c0
)

// RequestKinds is every kind [ParseRequest] reads.
func RequestKinds() []Kind {
	return []Kind{
		AssociationRequest, ReassociationRequest, ProbeRequest, Disassociation, Authentication, Deauthentication,
	}
}

const (
	receiverOffset    = 4
	transmitterOffset = 10
	bssidOffset       = 16
	headerOctets      = 24
	elementHeader     = 2
	kindMask          = 0x00ff // the other octet is flags

	// MaxRates is how many rates a client may list; the kernel takes no more.
	MaxRates = 32
)

// Request is one frame from a client. Everything in it was received over the
// air and is what the sender claims.
type Request struct {
	Kind   Kind
	Client net.HardwareAddr

	// SSID is the network asked for, empty for any.
	SSID string

	// Algorithm and Sequence are an authentication's.
	Algorithm, Sequence uint16

	// These are an association's.
	Capability, ListenInterval uint16
	Rates                      []byte
	// Security is the client's security element, with its header.
	Security []byte
}

// ParseRequest reads a frame meant for the access point bssid, and reports
// false for anything else: another kind, another receiver, a frame cut short,
// or a sender no client can have.
func ParseRequest(frame []byte, bssid net.HardwareAddr) (Request, bool) {
	if len(frame) < headerOctets {
		return Request{}, false
	}
	request := Request{
		Kind:   Kind(binary.LittleEndian.Uint16(frame) & kindMask),
		Client: slices.Clone(net.HardwareAddr(frame[transmitterOffset:bssidOffset])),
	}
	receiver := net.HardwareAddr(frame[receiverOffset:transmitterOffset])
	network := net.HardwareAddr(frame[bssidOffset : bssidOffset+macOctets])
	const groupBit = 1
	if request.Client[0]&groupBit != 0 || bytes.Equal(request.Client, make([]byte, macOctets)) ||
		bytes.Equal(request.Client, bssid) {
		return Request{}, false
	}
	toUs := bytes.Equal(receiver, bssid) && bytes.Equal(network, bssid)
	if request.Kind == ProbeRequest {
		toUs = (bytes.Equal(receiver, bssid) || bytes.Equal(receiver, broadcast())) &&
			(bytes.Equal(network, bssid) || bytes.Equal(network, broadcast()))
	}
	if !toUs {
		return Request{}, false
	}
	return request, request.readBody(frame[headerOctets:])
}

func (r *Request) readBody(body []byte) bool {
	const (
		authenticationFixed = 6 // algorithm, sequence, status
		associationFixed    = 4 // capability, listen interval
		reassociationFixed  = associationFixed + macOctets
	)
	switch r.Kind {
	case Disassociation, Deauthentication:
		return true
	case ProbeRequest:
		return r.readElements(body)
	case Authentication:
		if len(body) < authenticationFixed {
			return false
		}
		r.Algorithm, r.Sequence = binary.LittleEndian.Uint16(body), binary.LittleEndian.Uint16(body[2:])
		return true
	case AssociationRequest, ReassociationRequest:
		fixed := associationFixed
		if r.Kind == ReassociationRequest {
			fixed = reassociationFixed
		}
		if len(body) < fixed {
			return false
		}
		r.Capability, r.ListenInterval = binary.LittleEndian.Uint16(body), binary.LittleEndian.Uint16(body[2:])
		return r.readElements(body[fixed:])
	default:
		return false
	}
}

// readElements takes the first SSID and the rates of both lists. An element
// longer than what is left makes the frame unreadable.
func (r *Request) readElements(body []byte) bool {
	named := false
	for len(body) > 0 {
		if len(body) < elementHeader || len(body) < elementHeader+int(body[1]) {
			return false
		}
		id, value := body[0], body[elementHeader:elementHeader+int(body[1])]
		body = body[elementHeader+len(value):]
		switch id {
		case elementSSID:
			if len(value) > maxSSIDOctets {
				return false
			}
			if !named {
				r.SSID, named = string(value), true
			}
		case elementSecurity:
			r.Security = appendElement(nil, id, value)
		case elementRates, elementExtendedRates:
			r.Rates = append(r.Rates, value...)
			if len(r.Rates) > MaxRates {
				return false
			}
		}
	}
	return named
}
