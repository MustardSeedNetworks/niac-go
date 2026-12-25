// Package radius reads and writes RADIUS packets (RFC 2865, RFC 2866). It
// checks form only: whether a packet is authentic is for its caller. Input is
// whatever arrives on the port, so every length is checked before it is used.
package radius

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

var (
	errTruncated = errors.New("truncated")
	errTooLong   = errors.New("too long")
	errMalformed = errors.New("malformed")
)

// Code is the RADIUS packet code.
type Code uint8

// RADIUS codes.
const (
	CodeAccessRequest      Code = 1
	CodeAccessAccept       Code = 2
	CodeAccessReject       Code = 3
	CodeAccountingRequest  Code = 4
	CodeAccountingResponse Code = 5
	CodeAccessChallenge    Code = 11
)

// AttributeEAPMessage carries an EAP packet, or a piece of one (RFC 3579).
const AttributeEAPMessage AttributeType = 79

const (
	// MaxPacketLen is the largest RADIUS packet (RFC 2865 section 3).
	MaxPacketLen = 4096
	// AuthenticatorLen is the length of the Request or Response Authenticator.
	AuthenticatorLen = 16
	// MaxValueLen is the longest value one attribute holds.
	MaxValueLen = 253

	headerLen          = 4 + AuthenticatorLen
	attributeHeaderLen = 2
)

// AttributeType is the RADIUS attribute number.
type AttributeType uint8

// Attribute is one RADIUS attribute.
type Attribute struct {
	Type  AttributeType
	Value []byte
}

// Packet is one RADIUS packet. The order of its attributes is kept, since a
// reply has to start with its Message-Authenticator.
type Packet struct {
	Code          Code
	ID            uint8
	Authenticator [AuthenticatorLen]byte
	Attributes    []Attribute
}

// Parse reads a RADIUS packet. Octets after its length are padding and are
// ignored (RFC 2865 section 3). Attribute values alias data.
func Parse(data []byte) (*Packet, error) {
	if len(data) < headerLen {
		return nil, fmt.Errorf("RADIUS header: %w", errTruncated)
	}
	length := int(binary.BigEndian.Uint16(data[2:]))
	switch {
	case length < headerLen:
		return nil, fmt.Errorf("RADIUS length %d: %w", length, errMalformed)
	case length > MaxPacketLen:
		return nil, fmt.Errorf("RADIUS length %d: %w", length, errTooLong)
	case length > len(data):
		return nil, fmt.Errorf("RADIUS packet: %w", errTruncated)
	}

	packet := &Packet{Code: Code(data[0]), ID: data[1]}
	copy(packet.Authenticator[:], data[4:headerLen])
	for rest := data[headerLen:length]; len(rest) > 0; {
		if len(rest) < attributeHeaderLen {
			return nil, fmt.Errorf("RADIUS attribute header: %w", errTruncated)
		}
		size := int(rest[1])
		if size < attributeHeaderLen || size > len(rest) {
			return nil, fmt.Errorf("RADIUS attribute %d of length %d: %w", rest[0], size, errMalformed)
		}
		packet.Attributes = append(packet.Attributes, Attribute{
			Type: AttributeType(rest[0]), Value: rest[attributeHeaderLen:size],
		})
		rest = rest[size:]
	}
	return packet, nil
}

// Marshal returns the packet as sent.
func (p *Packet) Marshal() ([]byte, error) {
	length := headerLen
	for _, attribute := range p.Attributes {
		if len(attribute.Value) > MaxValueLen {
			return nil, fmt.Errorf("RADIUS attribute %d: %w", attribute.Type, errTooLong)
		}
		length += attributeHeaderLen + len(attribute.Value)
	}
	if length > MaxPacketLen {
		return nil, fmt.Errorf("RADIUS packet: %w", errTooLong)
	}

	out := make([]byte, 0, length)
	out = append(out, byte(p.Code), p.ID)
	out = binary.BigEndian.AppendUint16(out, safeconv.Uint16(length))
	out = append(out, p.Authenticator[:]...)
	for _, attribute := range p.Attributes {
		out = append(out, byte(attribute.Type), safeconv.Byte(attributeHeaderLen+len(attribute.Value)))
		out = append(out, attribute.Value...)
	}
	return out, nil
}

// Get returns the value of the first attribute of this type.
func (p *Packet) Get(attributeType AttributeType) ([]byte, bool) {
	for _, attribute := range p.Attributes {
		if attribute.Type == attributeType {
			return attribute.Value, true
		}
	}
	return nil, false
}

// AddEAPMessage appends an EAP packet, split over as many attributes as it
// needs.
func (p *Packet) AddEAPMessage(message []byte) {
	for piece := range slices.Chunk(message, MaxValueLen) {
		p.Attributes = append(p.Attributes, Attribute{Type: AttributeEAPMessage, Value: piece})
	}
}

// EAPMessage returns the EAP packet the attributes carry, or nil when there is
// none. The pieces have to stand together (RFC 3579 section 3.1).
func (p *Packet) EAPMessage() ([]byte, error) {
	var message []byte
	last := -1
	for i, attribute := range p.Attributes {
		if attribute.Type != AttributeEAPMessage {
			continue
		}
		if last >= 0 && i != last+1 {
			return nil, fmt.Errorf("EAP-Message attributes apart: %w", errMalformed)
		}
		message = append(message, attribute.Value...)
		last = i
	}
	return message, nil
}
