// Package eap reads and writes the frames an 802.1X sign-in is made of: EAPOL
// (IEEE 802.1X clause 11) on the wire and EAP (RFC 3748) inside it. Input is
// whatever a client sends, so every length is checked before it is used.
package eap

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

var (
	errTruncated = errors.New("truncated")
	errTooLong   = errors.New("too long for its length field")
	errMalformed = errors.New("malformed")
)

// FrameType is the EAPOL packet type.
type FrameType uint8

// The EAPOL packet types a sign-in uses.
const (
	FrameEAP    FrameType = 0
	FrameStart  FrameType = 1
	FrameLogoff FrameType = 2
)

// frameHeaderLen is version, type and the two-octet body length.
const frameHeaderLen = 4

// Frame is one EAPOL packet, without its Ethernet header.
type Frame struct {
	Version uint8
	Type    FrameType
	Body    []byte
}

// ParseFrame reads an EAPOL packet. Octets after the body are Ethernet padding
// and are ignored. Any version is accepted: a receiver handles a later one as
// the latest it knows. Body aliases data.
func ParseFrame(data []byte) (Frame, error) {
	if len(data) < frameHeaderLen {
		return Frame{}, fmt.Errorf("EAPOL header: %w", errTruncated)
	}
	end := frameHeaderLen + int(binary.BigEndian.Uint16(data[2:]))
	if len(data) < end {
		return Frame{}, fmt.Errorf("EAPOL body: %w", errTruncated)
	}
	return Frame{Version: data[0], Type: FrameType(data[1]), Body: data[frameHeaderLen:end]}, nil
}

// Marshal returns the packet as sent after the Ethernet header.
func (f Frame) Marshal() ([]byte, error) {
	if len(f.Body) > math.MaxUint16 {
		return nil, fmt.Errorf("EAPOL body: %w", errTooLong)
	}
	out := make([]byte, 0, frameHeaderLen+len(f.Body))
	out = append(out, f.Version, byte(f.Type))
	out = binary.BigEndian.AppendUint16(out, safeconv.Uint16(len(f.Body)))
	return append(out, f.Body...), nil
}
