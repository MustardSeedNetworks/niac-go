package snmp

import (
	"encoding/hex"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/mibfacts"
)

// indexPart is one part of a table index as net-snmp writes it with the MIB
// loaded: a quoted string, or arcs and labels between dots.
var indexPart = regexp.MustCompile(`^("[^"]*"|'[^']*'|[^.'"]+)(?:\.|$)`)

// numericIndex turns an index such as `ipv4."192.0.2.1"` into its arcs. It
// refuses what net-snmp doesn't write unambiguously.
func numericIndex(index string, clause []mibfacts.IndexPart) (string, bool) {
	var arcs []string
	family := "" // the label just before, which says what kind of address follows
	for index != "" {
		found := indexPart.FindStringSubmatch(index)
		if found == nil {
			return "", false
		}
		index = index[len(found[0]):]
		part := found[1]

		var next, label string
		var known bool
		switch {
		case !strings.ContainsAny(part, `"'`):
			next, known = arcOrLabel(part, clause)
			if next != part {
				label = part
			}
		case family != "":
			next, known = addressArcs(family, strings.Trim(part, `"`))
		default:
			next, known = textArcs(part, clause)
		}
		if !known {
			return "", false
		}
		arcs = append(arcs, next)
		family = label
	}

	return strings.Join(arcs, "."), true
}

// arcOrLabel reads a number, or a label of InetAddressType or InetVersion.
// Those number their labels alike, and no other enumeration in an index is
// known here.
func arcOrLabel(part string, clause []mibfacts.IndexPart) (string, bool) {
	if _, err := strconv.ParseUint(part, 10, 32); err == nil {
		return part, true
	}
	number := slices.Index([]string{"unknown", "ipv4", "ipv6", "ipv4z", "ipv6z"}, part)
	if part == "dns" {
		number = 16
	}
	if number < 0 {
		return "", false
	}
	allowed := slices.ContainsFunc(clause, func(field mibfacts.IndexPart) bool {
		version := slices.Equal(field.Enum, [][2]int64{{0, 2}})
		addressType := slices.Equal(field.Enum, [][2]int64{{0, 4}, {16, 16}})

		return (version && number <= 2) || addressType
	})

	return strconv.Itoa(number), allowed
}

// addressArcs reads the address after its type: its length, then its octets.
func addressArcs(family, text string) (string, bool) {
	if text == "" {
		return "0", true
	}
	switch family {
	case "ipv4":
		address, err := netip.ParseAddr(text)
		if err != nil || !address.Is4() {
			return "", false
		}

		return octetArcs(address.AsSlice(), true), true
	case "ipv6":
		// Sixteen pairs of digits, which is no way to write an address elsewhere.
		octets, err := hex.DecodeString(strings.ReplaceAll(text, ":", ""))
		if err != nil || len(octets) != 16 || strings.Count(text, ":") != 15 {
			return "", false
		}

		return octetArcs(octets, true), true
	default:
		return "", false
	}
}

// textArcs reads a string index. net-snmp puts double quotes around one that
// carries its length and single ones around the others, and writes a dot for
// every octet it can't print, so a string with a dot could be another one.
func textArcs(part string, clause []mibfacts.IndexPart) (string, bool) {
	text := part[1 : len(part)-1]
	hasText := slices.ContainsFunc(clause, func(field mibfacts.IndexPart) bool { return field.Text != "" })
	if !hasText || strings.ContainsAny(text, `.\`) || (text == "" && part[0] == '\'') {
		return "", false
	}

	return octetArcs([]byte(text), part[0] == '"'), true
}

func octetArcs(octets []byte, withLength bool) string {
	arcs := make([]string, 0, len(octets)+1)
	if withLength {
		arcs = append(arcs, strconv.Itoa(len(octets)))
	}
	for _, octet := range octets {
		arcs = append(arcs, strconv.Itoa(int(octet)))
	}

	return strings.Join(arcs, ".")
}
