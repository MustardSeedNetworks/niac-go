package packwalks

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
)

// Cuts lists the subtrees no pack walk carries. Each is either authored by the
// pack, so a recording's copy would contradict it, or must not ship.
func Cuts() []string {
	return []string{
		"1.3.6.1.2.1.1",          // system: the pack authors identity
		"1.3.6.1.2.1.2",          // interfaces: the pack authors its ports
		"1.3.6.1.2.1.3",          // at: captured addresses
		"1.3.6.1.2.1.4",          // ip: addresses, routes, ARP
		"1.3.6.1.2.1.5",          // icmp: served live
		"1.3.6.1.2.1.6",          // tcp: connections name captured peers
		"1.3.6.1.2.1.7",          // udp: listeners and peers
		"1.3.6.1.2.1.10",         // transmission: indexed by captured ifIndex
		"1.3.6.1.2.1.11",         // snmp: served live
		"1.3.6.1.2.1.16",         // RMON: captured hosts and MACs
		"1.3.6.1.2.1.17",         // bridge: captured forwarding table and bridge IDs
		"1.3.6.1.2.1.25.1.4",     // hrSystemInitialLoadParameters: boot command line and UUIDs
		"1.3.6.1.2.1.25.4.2.1.5", // hrSWRunParameters: command lines can carry secrets
		"1.3.6.1.2.1.31",         // IF-MIB: the pack authors its ports
		"1.3.6.1.2.1.47",         // ENTITY-MIB: model and serials of the captured unit
		"1.3.6.1.2.1.48",         // IP-MIB (v6): captured addresses
		"1.3.6.1.2.1.49",         // TCP-MIB: captured peers
		"1.3.6.1.2.1.50",         // UDP-MIB: captured peers
		"1.3.6.1.2.1.55",         // IPV6-MIB: captured addresses
		"1.3.6.1.2.1.99",         // ENTITY-SENSOR-MIB: indexed by the cut entities
		"1.3.6.1.2.1.105",        // POWER-ETHERNET-MIB: the pack authors PoE
		"1.0.8802.1.1.2",         // LLDP: captured neighbours
		"1.3.111.2.802.1.1",      // IEEE 802.1 MIBs: bridge, Q-bridge and LLDP-V2, keyed by captured ports
		"1.2.840.10006.300.43",   // IEEE8023-LAG-MIB: captured aggregators and their MACs
		"1.3.6.1.4.1.9.9.23",     // CDP: captured neighbours
		"1.3.6.1.6.3",            // SNMP framework: engine ID, USM, VACM, communities, targets
	}
}

// Finding is one reason a pack walk must not ship.
type Finding struct {
	Line   int
	Reason string
}

func (f Finding) String() string { return fmt.Sprintf("line %d: %s", f.Line, f.Reason) }

var (
	privateKeyRe = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)
	credentialRe = regexp.MustCompile(`(?i)\b(?:password|passwd|passphrase|secret|psk)\s*[=:]\s*\S`)
	ipAddressRe  = regexp.MustCompile(`= IpAddress: ([0-9.]+)`)
)

// Findings reports why walk must not ship as a pack walk: an object under one
// of Cuts, key material or a credential in a value, or a captured public
// address. It complements sanitize.Check, which a pack walk must also pass.
func Findings(walk []byte) []Finding {
	var findings []Finding
	cuts := Cuts()
	scanner := bufio.NewScanner(bytes.NewReader(walk))
	scanner.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxLineBytes)
	for number := 1; scanner.Scan(); number++ {
		line := scanner.Text()
		oid, value, found := strings.Cut(line, " = ")
		if !found || strings.HasPrefix(line, "#") {
			continue
		}
		if root, cut := cutRoot(oid, cuts); cut {
			findings = append(findings, Finding{number, "object under cut subtree " + root})
		}
		if privateKeyRe.MatchString(value) || credentialRe.MatchString(value) {
			findings = append(findings, Finding{number, "key material or a credential in a value"})
		}
		if match := ipAddressRe.FindStringSubmatch(line); match != nil && isPublic(match[1]) {
			findings = append(findings, Finding{number, "captured public address " + match[1]})
		}
	}
	if err := scanner.Err(); err != nil {
		findings = append(findings, Finding{0, "unreadable: " + err.Error()})
	}
	return findings
}

// maxLineBytes bounds one walk line; a Hex-STRING of a large octet string is
// the longest legitimate one.
const maxLineBytes = 1 << 20

func cutRoot(oid string, cuts []string) (string, bool) {
	oid = strings.TrimPrefix(oid, ".")
	for _, root := range cuts {
		if oid == root || strings.HasPrefix(oid, root+".") {
			return root, true
		}
	}
	return "", false
}

func isPublic(text string) bool {
	addr, err := netip.ParseAddr(text)
	if err != nil || !addr.Is4() || !addr.IsGlobalUnicast() || addr.IsPrivate() || isMask(addr) {
		return false
	}
	// TEST-NET-1/2/3 (RFC 5737) are what example content may use.
	for _, prefix := range []netip.Prefix{
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
	} {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

// isMask reports whether addr is a contiguous netmask, which an IpAddress
// column such as ipAdEntNetMask carries and which names no host.
func isMask(addr netip.Addr) bool {
	inverted := ^binary.BigEndian.Uint32(addr.AsSlice())
	return inverted&(inverted+1) == 0
}
