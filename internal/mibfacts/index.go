package mibfacts

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	ipv4Arcs = 4
	// networkAddressIPv4 is the CHOICE tag SMIv1 puts before an IPv4 address
	// in an index (RFC 1212 section 4.1.6).
	networkAddressIPv4 = 1
	// maxArcs is the most sub-identifiers an OID can have (RFC 2578 section
	// 3.5), so no length prefix can exceed it.
	maxArcs = 128
)

// checkInstance reports an instance that does not match the object: a scalar
// without its .0, or a column whose index is not the row's INDEX clause. It
// names the object at fault, then what is wrong.
func (f *Facts) checkInstance(object *Object, instance string) (string, string) {
	if object.Row == "" {
		if instance != "0" {
			return object.Name, fmt.Sprintf("a scalar has instance 0, recorded %q", instance)
		}

		return "", ""
	}
	if instance == "" {
		return object.Name, "a column needs a row index"
	}
	arcs, err := parseArcs(instance)
	if err != nil {
		return object.Name, err.Error()
	}

	return f.rows[object.Row].checkIndex(arcs)
}

// checkIndex consumes the arcs one INDEX object at a time. The clause fixes
// both how many arcs a row has and how wide each field is, so an index one
// field short cannot pass as a different row.
func (r *Row) checkIndex(arcs []uint32) (string, string) {
	rest := arcs
	for position, part := range r.Index {
		implied := r.Implied && position == len(r.Index)-1
		used, message := part.consume(rest, implied)
		if message != "" {
			return part.Name, fmt.Sprintf("index of %d arcs does not fit INDEX { %s }: %s: %s",
				len(arcs), r.clause(), part.Name, message)
		}
		rest = rest[used:]
	}
	if len(rest) > 0 {
		return r.Name, fmt.Sprintf("index of %d arcs does not fit INDEX { %s }: %d arcs left over",
			len(arcs), r.clause(), len(rest))
	}

	return "", ""
}

func (r *Row) clause() string {
	names := make([]string, 0, len(r.Index))
	for position, part := range r.Index {
		name := part.Name
		if r.Implied && position == len(r.Index)-1 {
			name = "IMPLIED " + name
		}
		names = append(names, name)
	}

	return strings.Join(names, ", ")
}

// consume returns how many arcs this field takes, or why it cannot.
func (p IndexPart) consume(arcs []uint32, implied bool) (int, string) {
	switch p.Syntax {
	case SyntaxIPAddress:
		return consumeOctets(arcs, 0, ipv4Arcs)
	case SyntaxNetworkAddress:
		if len(arcs) == 0 || arcs[0] != networkAddressIPv4 {
			return 0, "an IPv4 NetworkAddress starts with arc 1"
		}

		return consumeOctets(arcs, 1, ipv4Arcs)
	case SyntaxOctets, SyntaxBits, SyntaxOpaque:
		return p.consumeString(arcs, implied)
	case SyntaxOID:
		return consumeOID(arcs, implied)
	case SyntaxInteger, SyntaxUnsigned, SyntaxCounter32, SyntaxCounter64, SyntaxTimeTicks:
		if len(arcs) == 0 {
			return 0, "missing"
		}

		return 1, checkNumber(p.Type, int64(arcs[0]))
	}

	return 0, fmt.Sprintf("unknown syntax %s", p.Syntax)
}

// consumeString takes a fixed-length string as its octets alone, and a
// variable-length one behind its length unless the clause says IMPLIED.
func (p IndexPart) consumeString(arcs []uint32, implied bool) (int, string) {
	if len(p.Ranges) == 1 && p.Ranges[0][0] == p.Ranges[0][1] {
		return consumeOctets(arcs, 0, int(p.Ranges[0][0]))
	}
	prefix, length := 0, len(arcs)
	if !implied {
		var message string
		if length, message = lengthPrefix(arcs); message != "" {
			return 0, message
		}
		prefix = 1
	}
	if !within(p.Ranges, int64(length)) {
		return 0, fmt.Sprintf("length %d, declared %s", length, describe(p.Ranges))
	}

	return consumeOctets(arcs, prefix, length)
}

func lengthPrefix(arcs []uint32) (int, string) {
	if len(arcs) == 0 {
		return 0, "missing"
	}
	length := arcs[0]
	if length > maxArcs {
		return 0, fmt.Sprintf("length %d is more than an OID can hold", length)
	}

	return int(length), ""
}

func consumeOctets(arcs []uint32, prefix, length int) (int, string) {
	if len(arcs)-prefix < length {
		return 0, fmt.Sprintf("needs %d arcs, %d left", length, len(arcs)-prefix)
	}
	for _, arc := range arcs[prefix : prefix+length] {
		if arc > math.MaxUint8 {
			return 0, fmt.Sprintf("arc %d is not an octet", arc)
		}
	}

	return prefix + length, ""
}

func consumeOID(arcs []uint32, implied bool) (int, string) {
	if implied {
		return len(arcs), ""
	}
	length, message := lengthPrefix(arcs)
	if message != "" {
		return 0, message
	}
	if len(arcs)-1 < length {
		return 0, fmt.Sprintf("needs %d arcs, %d left", length, len(arcs)-1)
	}

	return length + 1, ""
}

func parseArcs(instance string) ([]uint32, error) {
	fields := strings.Split(instance, ".")
	arcs := make([]uint32, 0, len(fields))
	for _, field := range fields {
		arc, err := strconv.ParseUint(field, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("index arc %q is not a 32-bit number", field)
		}
		arcs = append(arcs, uint32(arc))
	}

	return arcs, nil
}
