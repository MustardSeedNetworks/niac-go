package mibfacts

import (
	"fmt"
	"math"
	"net/netip"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gosnmp/gosnmp"
)

// Kind says which declaration a binding breaks.
type Kind string

// The declarations a binding is checked against.
const (
	KindType   Kind = "type"
	KindValue  Kind = "value"
	KindSize   Kind = "size"
	KindText   Kind = "text"
	KindAccess Kind = "access"
	KindIndex  Kind = "index"
)

// Finding is one way a binding contradicts its MIB module.
type Finding struct {
	Kind   Kind
	OID    string
	Object string
	Module string
	// Field is the declaration broken: the object itself, or for an index the
	// INDEX object that does not fit.
	Field   string
	Message string
}

// String renders the finding for a report or a test failure.
func (f Finding) String() string {
	return fmt.Sprintf("%s %s::%s: %s", f.OID, f.Module, f.Object, f.Message)
}

// Check compares one binding with what its MIB module declares. known is false
// when no standard module defines the object, which is not a pass: nothing was
// checked.
func (f *Facts) Check(oid string, wireType gosnmp.Asn1BER, value any) ([]Finding, bool) {
	object, instance := f.find(oid)
	if object == nil {
		return nil, false
	}

	var findings []Finding
	report := func(kind Kind, field, message string) {
		if message == "" {
			return
		}
		findings = append(findings, Finding{
			Kind: kind, OID: strings.TrimPrefix(oid, "."), Object: object.Name, Module: object.Module,
			Field: field, Message: message,
		})
	}

	if object.Access != AccessReadable {
		report(KindAccess, object.Name, fmt.Sprintf("declared %s, so no agent returns it", object.Access))
	}
	field, message := f.checkInstance(object, instance)
	report(KindIndex, field, message)
	if message = checkWireType(object, wireType); message != "" {
		report(KindType, object.Name, message)

		return findings, true
	}
	kind, message := checkValue(object.Type, value)
	report(kind, object.Name, message)

	return findings, true
}

// checkWireType reports a binding encoded with a tag its syntax cannot have.
func checkWireType(object *Object, wireType gosnmp.Asn1BER) string {
	valid := object.OnceInteger && wireType == gosnmp.Integer
	if valid {
		return ""
	}
	switch object.Syntax {
	case SyntaxInteger:
		valid = wireType == gosnmp.Integer
	case SyntaxUnsigned:
		// SMIv2 gives Unsigned32 and Gauge32 the same tag.
		valid = wireType == gosnmp.Gauge32 || wireType == gosnmp.Uinteger32
	case SyntaxCounter32:
		valid = wireType == gosnmp.Counter32
	case SyntaxCounter64:
		valid = wireType == gosnmp.Counter64
	case SyntaxTimeTicks:
		valid = wireType == gosnmp.TimeTicks
	case SyntaxIPAddress, SyntaxNetworkAddress:
		valid = wireType == gosnmp.IPAddress
	case SyntaxOID:
		valid = wireType == gosnmp.ObjectIdentifier
	case SyntaxOctets, SyntaxBits:
		// BITS is encoded as an OCTET STRING; net-snmp prints it apart.
		valid = wireType == gosnmp.OctetString || wireType == gosnmp.BitString
	case SyntaxOpaque:
		valid = wireType == gosnmp.Opaque || wireType == gosnmp.OpaqueFloat || wireType == gosnmp.OpaqueDouble
	}
	if valid {
		return ""
	}

	return fmt.Sprintf("declared %s, recorded as %s", object.Syntax, wireType)
}

// checkValue reports a value outside its declared enumeration, range, length
// or character set.
func checkValue(declared Type, value any) (Kind, string) {
	switch declared.Syntax {
	case SyntaxInteger, SyntaxUnsigned, SyntaxCounter32, SyntaxTimeTicks:
		number, ok := asInt64(value)
		if !ok {
			return KindValue, fmt.Sprintf("value %v is not a number", value)
		}

		return KindValue, checkNumber(declared, number)
	case SyntaxIPAddress, SyntaxNetworkAddress:
		text, _ := value.(string)
		if address, err := netip.ParseAddr(text); err != nil || !address.Is4() {
			return KindValue, fmt.Sprintf("value %v is not an IPv4 address", value)
		}
	case SyntaxOctets, SyntaxBits:
		octets, ok := asOctets(value)
		if !ok {
			return KindValue, fmt.Sprintf("value %v is not an octet string", value)
		}
		if !within(declared.Ranges, int64(len(octets))) {
			return KindSize, fmt.Sprintf("%d octets, declared %s", len(octets), describe(declared.Ranges))
		}

		return KindText, checkText(declared.Text, octets)
	case SyntaxCounter64, SyntaxOID, SyntaxOpaque:
		// The tag already bounds these.
	}

	return KindValue, ""
}

func checkNumber(declared Type, number int64) string {
	if len(declared.Enum) > 0 {
		if within(declared.Enum, number) {
			return ""
		}

		return fmt.Sprintf("%d is not one of the declared values %s", number, describe(declared.Enum))
	}
	lowest, highest := int64(0), int64(math.MaxUint32)
	if declared.Syntax == SyntaxInteger {
		lowest, highest = math.MinInt32, math.MaxInt32
	}
	if number < lowest || number > highest {
		return fmt.Sprintf("%d does not fit %s", number, declared.Syntax)
	}
	if !within(declared.Ranges, number) {
		return fmt.Sprintf("%d is outside the declared range %s", number, describe(declared.Ranges))
	}

	return ""
}

func checkText(text Text, octets []byte) string {
	switch text {
	case TextASCII:
		for position, octet := range octets {
			if octet > unicode.MaxASCII {
				return fmt.Sprintf("octet %d is 0x%02X, declared ASCII text", position, octet)
			}
		}
	case TextUTF8:
		if !utf8.Valid(octets) {
			return "not valid UTF-8, declared UTF-8 text"
		}
	}

	return ""
}

// within reports whether a number falls in one of the ranges. No range means
// the declaration does not constrain it.
func within(ranges [][2]int64, number int64) bool {
	for _, bounds := range ranges {
		if number >= bounds[0] && number <= bounds[1] {
			return true
		}
	}

	return len(ranges) == 0
}

func describe(ranges [][2]int64) string {
	parts := make([]string, 0, len(ranges))
	for _, bounds := range ranges {
		if bounds[0] == bounds[1] {
			parts = append(parts, strconv.FormatInt(bounds[0], 10))

			continue
		}
		parts = append(parts, fmt.Sprintf("%d..%d", bounds[0], bounds[1]))
	}

	return strings.Join(parts, "|")
}

func asInt64(value any) (int64, bool) {
	switch number := value.(type) {
	case int:
		return int64(number), true
	case int32:
		return int64(number), true
	case int64:
		return number, true
	case uint32:
		return int64(number), true
	case uint:
		return clampUint64(uint64(number)), true
	case uint64:
		return clampUint64(number), true
	}

	return 0, false
}

// clampUint64 keeps a number too large for int64 too large for any 32-bit
// syntax, which is all the callers ask.
func clampUint64(number uint64) int64 {
	return int64(min(number, math.MaxInt64))
}

func asOctets(value any) ([]byte, bool) {
	switch octets := value.(type) {
	case []byte:
		return octets, true
	case string:
		return []byte(octets), true
	}

	return nil, false
}
