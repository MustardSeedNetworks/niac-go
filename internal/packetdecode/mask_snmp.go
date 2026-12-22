package packetdecode

import "slices"

// Masking reads an SNMP message for itself rather than from the dissection: it
// must find the fields on any port, in a frame that was cut short, and in the
// SNMPv3 parts the packet tree does not show.

const (
	// v3Parts are the header data, the security parameters and the payload.
	v3Parts        = 3
	usmFieldsTotal = 6
	usmAuth        = 4
	usmPriv        = 5
)

// berElement is one BER element of data. end is where it says it ends, which is
// past the data when the frame was cut short.
type berElement struct {
	tag        byte
	start, end int
}

func readElement(data []byte, at int) (berElement, bool) {
	const header = 2
	if at < 0 || at+header > len(data) {
		return berElement{}, false
	}
	length, start := int(data[at+1]), at+header
	if length&berLongForm != 0 {
		count := length & berLenMask
		if count == 0 || count > berMaxLenBytes || start+count > len(data) {
			return berElement{}, false
		}
		length = 0
		for _, b := range data[start : start+count] {
			length = length<<byteBits | int(b)
		}
		start += count
	}

	return berElement{tag: data[at], start: start, end: start + length}, true
}

// readElements reads count elements that follow each other from at.
func readElements(data []byte, at, count int) ([]berElement, bool) {
	elements := make([]berElement, 0, count)
	for range count {
		element, ok := readElement(data, at)
		if !ok {
			return elements, false
		}
		elements = append(elements, element)
		at = element.end
	}

	return elements, true
}

// maskSNMP overwrites what an SNMP message at start says about a credential. In
// SNMPv1 and v2c that is the community. In SNMPv3 it is the authentication
// parameters, which a guessed password reproduces, and the encrypted payload
// with its privacy parameters: a guess decrypts all but the first block of it
// even without them. The engine ID stays, since it is public and nothing is
// left to test a guess against.
//
// What cannot be read is overwritten whole when snmpPort says it is SNMP.
func maskSNMP(data []byte, start int, snmpPort bool) {
	message, ok := readElement(data, start)
	if ok && message.tag == berSequence {
		if head, read := readElements(data, message.start, 1); read && head[0].tag == berInteger &&
			head[0].end == head[0].start+1 && head[0].start < len(data) {
			switch int64(data[head[0].start]) {
			case snmpVersion1, snmpVersion2c:
				if community, found := readElement(data, head[0].end); found && community.tag == berOctetString {
					fillRange(data, community.start, community.end, maskByte)
					return
				}
			case snmpVersion3:
				maskSNMPv3(data, head[0].end)
				return
			}
		}
	}
	if snmpPort {
		fillRange(data, start, len(data), 0)
	}
}

// maskSNMPv3 masks the message from its header data on.
func maskSNMPv3(data []byte, at int) {
	parts, _ := readElements(data, at, v3Parts)
	if len(parts) < 2 || parts[1].tag != berOctetString {
		fillRange(data, at, len(data), 0)
		return
	}
	security, payload := parts[1], parts[2:]
	usm, ok := readElement(data, security.start)
	if ok && usm.tag == berSequence {
		var fields []berElement
		if fields, ok = readElements(data, usm.start, usmFieldsTotal); ok {
			fillRange(data, fields[usmAuth].start, fields[usmAuth].end, 0)
			fillRange(data, fields[usmPriv].start, fields[usmPriv].end, 0)
		}
	}
	if !ok {
		fillRange(data, security.start, len(data), 0)
		return
	}
	// A sequence is a payload sent in the clear.
	if len(payload) == 0 || payload[0].tag != berSequence {
		fillRange(data, security.end, len(data), 0)
	}
}

func fillRange(data []byte, start, end int, with byte) {
	start = min(max(start, 0), len(data))
	fill(data[start:min(max(end, start), len(data))], with)
}

// udpPayloads is where the payload of each UDP datagram in the tree starts.
func udpPayloads(tree []Node) []int {
	var starts []int
	for _, node := range tree {
		if node.Field == "udp.checksum" {
			starts = append(starts, node.End)
		}
		starts = slices.Concat(starts, udpPayloads(node.Children))
	}

	return starts
}
