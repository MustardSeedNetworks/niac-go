package eap

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// Code is the EAP packet code.
type Code uint8

// EAP codes.
const (
	CodeRequest  Code = 1
	CodeResponse Code = 2
	CodeSuccess  Code = 3
	CodeFailure  Code = 4
)

// Method is the EAP Type field, which names a method or one of the types every
// peer answers.
type Method uint8

// The types NIAC speaks.
const (
	MethodIdentity Method = 1
	MethodNak      Method = 3
	MethodMD5      Method = 4
	MethodPEAP     Method = 25
	MethodMSCHAPv2 Method = 26
)

const (
	packetHeaderLen = 4
	methodLen       = 1
)

// Packet is one EAP packet. A Success or Failure has no Method and no Data.
type Packet struct {
	Code   Code
	ID     uint8
	Method Method
	Data   []byte
}

func (c Code) hasMethod() bool { return c == CodeRequest || c == CodeResponse }

// ParsePacket reads an EAP packet. Octets after its length are padding and are
// ignored (RFC 3748 section 4.1). Data aliases data.
func ParsePacket(data []byte) (Packet, error) {
	if len(data) < packetHeaderLen {
		return Packet{}, fmt.Errorf("EAP header: %w", errTruncated)
	}
	packet := Packet{Code: Code(data[0]), ID: data[1]}
	length := int(binary.BigEndian.Uint16(data[2:]))
	if len(data) < length {
		return Packet{}, fmt.Errorf("EAP packet: %w", errTruncated)
	}

	switch packet.Code {
	case CodeRequest, CodeResponse:
		if length < packetHeaderLen+methodLen {
			return Packet{}, fmt.Errorf("EAP code %d of length %d: %w", packet.Code, length, errMalformed)
		}
		packet.Method = Method(data[packetHeaderLen])
		packet.Data = data[packetHeaderLen+methodLen : length]
	case CodeSuccess, CodeFailure:
		if length != packetHeaderLen {
			return Packet{}, fmt.Errorf("EAP code %d of length %d: %w", packet.Code, length, errMalformed)
		}
	default:
		return Packet{}, fmt.Errorf("EAP code %d: %w", packet.Code, errMalformed)
	}
	return packet, nil
}

// Marshal returns the packet as carried in an EAPOL frame or in RADIUS
// EAP-Message attributes.
func (p Packet) Marshal() ([]byte, error) {
	length := packetHeaderLen
	if p.Code.hasMethod() {
		length += methodLen + len(p.Data)
	}
	if length > math.MaxUint16 {
		return nil, fmt.Errorf("EAP packet: %w", errTooLong)
	}
	out := make([]byte, 0, length)
	out = append(out, byte(p.Code), p.ID)
	out = binary.BigEndian.AppendUint16(out, safeconv.Uint16(length))
	if p.Code.hasMethod() {
		out = append(out, byte(p.Method))
		out = append(out, p.Data...)
	}
	return out, nil
}
