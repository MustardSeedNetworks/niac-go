package snmp

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/packwalks"
	"github.com/MustardSeedNetworks/niac-go/internal/pathconfine"
)

// SNMP type name constants for walk file parsing and formatting.
const (
	snmpTypeSTRING  = "STRING"
	snmpTypeINTEGER = "INTEGER"
	snmpTypeOID     = "OID"
	snmpTypeUnknown = "Unknown"
)

// Walk-file scanner buffer sizes. Long Hex-STRING and multi-line values in a
// large device walk can exceed bufio.Scanner's 64KiB default token size.
const (
	walkScanBufInitial = 64 * 1024
	walkScanBufMax     = 4 * 1024 * 1024
	hexOctetWidth      = 2
	endOfMIBMarker     = "No more variables left in this MIB View"
)

// isEndOfMIBLine reports whether net-snmp emitted its terminal walk marker.
// The marker is traversal metadata, not an SNMP variable binding.
func isEndOfMIBLine(line string) bool {
	if line == "End of MIB" {
		return true
	}
	_, value, ok := strings.Cut(line, "=")

	return ok && strings.HasPrefix(strings.TrimSpace(value), endOfMIBMarker)
}

// isHexStringLine reports whether a parsed walk line declared a Hex-STRING
// value, and therefore may be continued on following bare-hex lines.
func isHexStringLine(line string) bool {
	_, rest, ok := strings.Cut(line, "=")
	if !ok {
		return false
	}

	typeTok, _, ok := strings.Cut(rest, ":")
	if !ok {
		return false
	}

	switch strings.ToUpper(strings.TrimSpace(typeTok)) {
	case "HEX-STRING", "HEX":
		return true
	default:
		return false
	}
}

// isHexContinuation reports whether a line is a bare Hex-STRING continuation:
// one or more whitespace-separated pairs of hex digits and nothing else. These
// lines are emitted by net-snmp when a Hex-STRING value wraps across lines.
func isHexContinuation(line string) bool {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return false
	}

	for _, f := range fields {
		if len(f) != 2 || !isHexByte(f) {
			return false
		}
	}

	return true
}

func isHexByte(s string) bool {
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}

	return true
}

// appendHexContinuation folds a Hex-STRING continuation line's octets into the
// preceding entry. Values are kept as binary octets so SNMP marshaling emits
// the captured bytes rather than their hexadecimal text representation.
func appendHexContinuation(entry *WalkEntry, line string) {
	if entry.Type != gosnmp.OctetString {
		return
	}

	prev, ok := entry.Value.([]byte)
	if !ok {
		return
	}

	continuation, err := decodeHexOctets(line)
	if err != nil {
		return
	}
	combined := append([]byte(nil), prev...)
	combined = append(combined, continuation...)
	entry.Value = combined
}

// WalkEntry represents a single entry from an SNMP walk file.
type WalkEntry struct {
	OID   string
	Type  gosnmp.Asn1BER
	Value any
}

// FormatWalkEntries writes captured variable bindings in numeric net-snmp
// format. Text octets remain strings; binary octets use Hex-STRING so replay
// preserves their exact bytes.
func FormatWalkEntries(entries []WalkEntry) []byte {
	var out bytes.Buffer
	for _, entry := range entries {
		_, _ = fmt.Fprintln(&out, formatCapturedEntry(entry))
	}
	return out.Bytes()
}

// ParseWalkFile parses an SNMP walk file
// Walk files are typically in the format:
// OID = TYPE: VALUE
// For example:
// .1.3.6.1.2.1.1.1.0 = STRING: "Cisco IOS Software"
// .1.3.6.1.2.1.1.3.0 = Timeticks: (12345) 0:02:03.45
//
// SECURITY: This function validates the file path to prevent directory traversal attacks.
func ParseWalkFile(filename string) ([]WalkEntry, error) {
	walk, err := readWalkFile(filename)
	if err != nil {
		return nil, err
	}

	return walk.entries, nil
}

func readWalkFile(filename string) (*parsedWalk, error) {
	// SECURITY FIX #2.8.1: Prevent path traversal attacks
	// Clean the path and check for traversal sequences
	cleanPath := filepath.Clean(filename)

	// Check for directory traversal attempts
	if strings.Contains(cleanPath, "..") {
		return nil, ErrDirectoryTraversal
	}

	// Convert to absolute path for validation
	absPath, err := filepath.Abs(cleanPath)
	if err != nil {
		return nil, fmt.Errorf("invalid walk file path: %w", err)
	}

	// Ensure file exists and is a regular file (not a symlink or directory).
	// ParseWalkFile is shared by CLI tools that intentionally accept an
	// arbitrary operator-named file (mibzip, analyze) and by config/API paths
	// that already confine the path to a base directory before calling in
	// (internal/config.validateWalkFilePath, internal/api.Server.validateWalkFilePath).
	// pathconfine.Lstat/Open resolve absPath through an os.Root rooted at its
	// own parent directory, so even a symlink swapped in between the two
	// calls below cannot resolve to a location outside that directory; the
	// cleanPath ".." check above and the symlink/directory rejection below
	// remain this function's own defense-in-depth, not the sole guard.
	fileInfo, err := pathconfine.Lstat(absPath)
	if err != nil {
		return nil, fmt.Errorf("failed to access walk file: %w", err)
	}

	// Reject symlinks to prevent symlink attacks
	if fileInfo.Mode()&os.ModeSymlink != 0 {
		return nil, ErrWalkFileSymlink
	}

	// Reject directories
	if fileInfo.IsDir() {
		return nil, ErrWalkFileIsDirectory
	}

	file, err := pathconfine.Open(absPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open walk file: %w", err)
	}

	defer func() { _ = file.Close() }()

	return parseWalk(file)
}

// readWalk parses filename. A walk NIAC ships whose library copy is missing
// is served from the binary instead: the content library restores the file
// the next time it opens, and until then the device keeps its recording
// rather than losing everything the walk supplies.
func readWalk(filename string) (*parsedWalk, error) {
	walk, err := readWalkFile(filename)
	name := filepath.Base(filename)
	if !errors.Is(err, fs.ErrNotExist) || !packwalks.Has(name) {
		return walk, err
	}
	content, contentErr := packwalks.Content(name)
	if contentErr != nil {
		return nil, contentErr
	}
	return parseWalk(bytes.NewReader(content))
}

// ParseWalkContent parses in-memory net-snmp content without first placing
// unreviewed capture data on disk.
func ParseWalkContent(content []byte) ([]WalkEntry, error) {
	entries, _, err := ReadWalk(content)

	return entries, err
}

// ReadWalk is [ParseWalkContent] that also says which rows it left out.
func ReadWalk(content []byte) ([]WalkEntry, LeftOut, error) {
	walk, err := parseWalk(bytes.NewReader(content))
	if err != nil {
		return nil, LeftOut{}, err
	}

	return walk.entries, walk.leftOut, nil
}

func parseWalk(reader io.Reader) (*parsedWalk, error) {
	// snmpsim recordings and net-snmp walks both reach every caller through
	// here, and the format is decided by content rather than by file name: a
	// caller may hold either under any extension.
	buffered := bufio.NewReaderSize(reader, snmprecSniffWindow)
	if contentIsSnmprec(buffered) {
		return parseSnmprec(buffered)
	}
	walk, err := parseWalkText(buffered)
	if err != nil {
		return nil, err
	}
	walk.leftOut.warn(walk.physicalLines)

	return walk, nil
}

// parsedWalk is a net-snmp walk's bindings and the line each one starts on.
type parsedWalk struct {
	entries       []WalkEntry
	lines         []int
	leftOut       LeftOut
	physicalLines int
}

func parseWalkText(reader io.Reader) (*parsedWalk, error) {
	walk := &parsedWalk{}

	scanner := bufio.NewScanner(reader)
	// net-snmp wraps long Hex-STRING and multi-line octet-string values across
	// several lines; a 30k-OID switch walk can carry lines well over the 64KiB
	// default token size, so grow the buffer to avoid a mid-walk scan error.
	scanner.Buffer(make([]byte, 0, walkScanBufInitial), walkScanBufMax)

	lastWasHex := false // previous entry came from a Hex-STRING (may continue)

	records := walkRecordScanner{scanner: scanner}
	for records.Scan() {
		line := records.text

		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if isEndOfMIBLine(line) {
			continue
		}

		// net-snmp continues long Hex-STRING values on subsequent lines that
		// carry only whitespace-separated hex octets (no "OID = TYPE:" prefix).
		// Fold such a line into the previous entry instead of dropping it —
		// otherwise the parent value is silently truncated and the line lost.
		if lastWasHex && len(walk.entries) > 0 && isHexContinuation(line) {
			appendHexContinuation(&walk.entries[len(walk.entries)-1], line)

			continue
		}

		entry, parseErr := parseWalkLine(line)
		if parseErr != nil {
			walk.leftOut.note(records.line, extractLineOID(line), parseErr)

			continue
		}

		lastWasHex = isHexStringLine(line)
		walk.entries = append(walk.entries, *entry)
		walk.lines = append(walk.lines, records.line)
	}

	scanErr := records.Err()
	if scanErr != nil {
		return nil, fmt.Errorf("error reading walk file: %w", scanErr)
	}
	walk.physicalLines = records.physicalLine

	return walk, nil
}

// extractLineOID extracts the OID portion of a raw walk-file line (everything
// before the first "="), trimmed of whitespace. Returns "" if the line has no
// "=" separator. Shared between ParseWalkFile's line parser and the walk
// validator so both agree on what counts as "the OID for this line".
func extractLineOID(line string) string {
	parts := strings.SplitN(strings.TrimSpace(line), "=", OIDPartsMinPDU)
	if len(parts) != OIDPartsMinPDU {
		return ""
	}

	return strings.TrimSpace(parts[0])
}

// parseWalkLine parses a single line from a walk file.
func parseWalkLine(line string) (*WalkEntry, error) {
	// Match pattern: OID = TYPE: VALUE
	// Example: .1.3.6.1.2.1.1.1.0 = STRING: "Cisco IOS"
	parts := strings.SplitN(line, "=", OIDPartsMinPDU)
	if len(parts) != OIDPartsMinPDU {
		return nil, ErrInvalidWalkFormat
	}

	// The MIB is keyed by numeric OID and nothing downstream can recover from a
	// name: a symbolic key breaks GET-NEXT ordering and cannot be marshalled
	// onto the wire. Resolve what the SMI allows, refuse the rest here — the one
	// point both ParseWalkFile and ParseWalkContent pass through.
	oid, resolved := NormalizeWalkOID(extractLineOID(line))
	if !resolved {
		return nil, fmt.Errorf("%w: %s", ErrSymbolicOID, extractLineOID(line))
	}
	if !validWireOID(oid) {
		return nil, fmt.Errorf("%w: invalid numeric OID %q", ErrInvalidOIDComponent, oid)
	}
	rest := strings.TrimSpace(parts[1])

	// net-snmp emits zero-length octet strings with no type prefix, as
	// `OID = ""` (or a bare `OID = `). Treat these as an empty OctetString
	// rather than dropping the OID — a c3750 walk carries ~1,275 of them
	// (empty ifAlias, LLDP remote fields, etc.).
	if rest == "" || rest == `""` {
		return &WalkEntry{OID: oid, Type: gosnmp.OctetString, Value: ""}, nil
	}

	if rest == "NULL" {
		return &WalkEntry{OID: oid, Type: gosnmp.Null, Value: nil}, nil
	}

	// Parse TYPE: VALUE
	typeParts := strings.SplitN(rest, ":", OIDPartsMinPDU)
	if len(typeParts) != OIDPartsMinPDU {
		return nil, ErrMissingColon
	}

	typeStr := strings.ToUpper(strings.TrimSpace(typeParts[0]))
	valueStr := strings.TrimSpace(typeParts[1])

	// Determine SNMP type and parse value
	asnType, value, err := parseTypeAndValue(typeStr, valueStr)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFailedToParseValue, err)
	}

	return &WalkEntry{
		OID:   oid,
		Type:  asnType,
		Value: value,
	}, nil
}

// parseOIDValue parses an OID-typed value, which net-snmp names symbolically
// under exactly the same rules as the OID on the left of the `=`. sysObjectID.0
// is the common case — `OID: SNMPv2-SMI::enterprises.9.12.3.1.3.1008` — and a
// name here fails gosnmp's marshaller just as surely as a name in the key, so
// the row cannot be served either way.
func parseOIDValue(valueStr string) (gosnmp.Asn1BER, any, error) {
	// net-snmp writes an identifier the device sent with no content as `.0`.
	// 0.0 is the null identifier, and the shortest that can be sent.
	if valueStr == ".0" {
		return gosnmp.ObjectIdentifier, "0.0", nil
	}
	numeric, resolved := NormalizeWalkOID(valueStr)
	if !resolved {
		return 0, nil, fmt.Errorf("%w: %s", ErrSymbolicOID, valueStr)
	}
	if !validWireOID(numeric) {
		return 0, nil, fmt.Errorf("%w: invalid numeric OID value %q", ErrInvalidOIDComponent, numeric)
	}

	return gosnmp.ObjectIdentifier, strings.TrimPrefix(numeric, "."), nil
}

func parseIPAddressValue(value string) (gosnmp.Asn1BER, any, error) {
	// A device answers an address nobody set with no octets at all.
	if value == "" {
		return gosnmp.IPAddress, []byte{}, nil
	}
	address, err := netip.ParseAddr(value)
	if err != nil || !address.Is4() {
		return 0, nil, fmt.Errorf("%w: invalid IPv4 address", ErrFailedToParseValue)
	}
	return gosnmp.IPAddress, address.String(), nil
}

// parseTypeAndValue parses the type and value from a walk file entry.
func parseTypeAndValue(typeStr, valueStr string) (gosnmp.Asn1BER, any, error) {
	switch typeStr {
	case snmpTypeSTRING, "OCTET STRING":
		if strings.HasPrefix(valueStr, "\"") {
			if len(valueStr) < 2 || !hasClosingWalkQuote(valueStr) {
				return 0, nil, ErrInvalidWalkFormat
			}
			valueStr = valueStr[1 : len(valueStr)-1]
		}
		return gosnmp.OctetString, valueStr, nil
	case snmpTypeINTEGER, "INT":
		return parseIntegerValue(valueStr)
	case "GAUGE", "GAUGE32":
		return parseGaugeValue(valueStr)
	case "UINTEGER", "UINTEGER32", "UNSIGNED32":
		return parseUnsignedValue(valueStr)
	case "COUNTER", "COUNTER32":
		return parseCounter32Value(valueStr)
	case "COUNTER64":
		return parseCounter64Value(valueStr)
	case "TIMETICKS":
		return parseTimeticksValue(valueStr)
	case snmpTypeOID, "OBJECT IDENTIFIER":
		return parseOIDValue(valueStr)
	case "IPADDRESS", "IP ADDRESS", "IPADDR":
		return parseIPAddressValue(valueStr)
	case "BITS", "BIT STRING":
		return parseBitStringValue(valueStr)
	case "HEX-STRING", "HEX":
		return parseHexStringValue(valueStr)
	case "OPAQUE":
		return parseOpaqueValue(valueStr)
	case "OPAQUE FLOAT":
		return parseOpaqueFloat(valueStr)
	case "OPAQUE DOUBLE":
		return parseOpaqueDouble(valueStr)
	case "NULL":
		return gosnmp.Null, nil, nil
	default:
		return gosnmp.OctetString, valueStr, nil
	}
}

// walkNumber returns the number of an integer-family value. With the MIB
// loaded, net-snmp appends the object's UNITS clause after a space
// ("3 seconds", "500 0.1 Hertz"); the number before it is the wire value.
func walkNumber(valueStr string) string {
	number, _, _ := strings.Cut(valueStr, " ")

	return number
}

func parseIntegerValue(valueStr string) (gosnmp.Asn1BER, any, error) {
	number := walkNumber(valueStr)
	if label, closed := strings.CutSuffix(number, ")"); closed {
		if _, numeric, named := strings.Cut(label, "("); named {
			number = numeric
		}
	}
	value, err := strconv.ParseInt(number, 10, 32)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to parse integer: %w", err)
	}

	return gosnmp.Integer, int(value), nil
}

func parseGaugeValue(valueStr string) (gosnmp.Asn1BER, any, error) {
	value, err := strconv.ParseUint(walkNumber(valueStr), 10, 32)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to parse gauge: %w", err)
	}

	return gosnmp.Gauge32, uint(value), nil
}

func parseUnsignedValue(valueStr string) (gosnmp.Asn1BER, any, error) {
	value, err := strconv.ParseUint(walkNumber(valueStr), 10, 32)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to parse unsigned integer: %w", err)
	}
	return gosnmp.Uinteger32, uint(value), nil
}

func parseCounter32Value(valueStr string) (gosnmp.Asn1BER, any, error) {
	value, err := strconv.ParseUint(walkNumber(valueStr), 10, 32)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to parse counter32: %w", err)
	}

	return gosnmp.Counter32, uint(value), nil
}

func parseCounter64Value(valueStr string) (gosnmp.Asn1BER, any, error) {
	value, err := strconv.ParseUint(walkNumber(valueStr), 10, 64)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to parse counter64: %w", err)
	}

	return gosnmp.Counter64, value, nil
}

func parseTimeticksValue(valueStr string) (gosnmp.Asn1BER, any, error) {
	// The parenthesized wire value may carry net-snmp's human uptime display.
	re := regexp.MustCompile(`^(?:\(([0-9]+)\)(?:[ \t]+` +
		`(?:[0-9]+ days?,[ \t]+)?[0-9]+:[0-5][0-9]:[0-5][0-9]\.[0-9]{2})?|([0-9]+))$`)

	matches := re.FindStringSubmatch(valueStr)
	if len(matches) == 0 {
		return 0, nil, fmt.Errorf("%w: %s", ErrInvalidTimeticksFormat, valueStr)
	}

	var numStr string
	if matches[1] != "" {
		numStr = matches[1]
	} else {
		numStr = matches[2]
	}

	value, err := strconv.ParseUint(numStr, 10, 32)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to parse timeticks: %w", err)
	}

	return gosnmp.TimeTicks, uint32(value), nil
}

func parseHexStringValue(valueStr string) (gosnmp.Asn1BER, any, error) {
	value, err := decodeHexOctets(valueStr)
	if err != nil {
		return 0, nil, err
	}

	return gosnmp.OctetString, value, nil
}

func parseBitStringValue(valueStr string) (gosnmp.Asn1BER, any, error) {
	value, err := decodeHexOctets(strings.TrimPrefix(valueStr, "HEX "))
	if err != nil {
		return 0, nil, err
	}
	return gosnmp.BitString, value, nil
}

func parseOpaqueValue(valueStr string) (gosnmp.Asn1BER, any, error) {
	if encoded, ok := strings.CutPrefix(valueStr, "HEX "); ok {
		value, err := decodeHexOctets(encoded)
		return gosnmp.Opaque, value, err
	}
	return gosnmp.Opaque, []byte(valueStr), nil
}

func parseOpaqueFloat(valueStr string) (gosnmp.Asn1BER, any, error) {
	value, err := strconv.ParseFloat(valueStr, 32)
	return gosnmp.OpaqueFloat, float32(value), err
}

func parseOpaqueDouble(valueStr string) (gosnmp.Asn1BER, any, error) {
	value, err := strconv.ParseFloat(valueStr, 64)
	return gosnmp.OpaqueDouble, value, err
}

func decodeHexOctets(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(strings.TrimPrefix(value, "0x"), "0X")
	value = strings.ReplaceAll(value, " ", "")
	value = strings.ReplaceAll(value, "\t", "")

	decoded, err := hex.DecodeString(value)
	if err != nil {
		return nil, fmt.Errorf("failed to decode hexadecimal octets: %w", err)
	}

	return decoded, nil
}

// ExportToWalkFile exports MIB entries to a walk file format.
func ExportToWalkFile(filename string, mib *MIB) error {
	// SECURITY FIX #163: Create file with restricted permissions (owner-only)
	file, err := os.OpenFile(filepath.Clean(filename), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrFailedToCreateWalkFile, err)
	}

	defer func() { _ = file.Close() }()

	writer := bufio.NewWriter(file)

	defer func() { _ = writer.Flush() }()

	// Get all OIDs in sorted order
	oids := mib.AllOIDs()

	for _, oid := range oids {
		value := mib.Get(oid)
		if value == nil {
			continue
		}

		// Format as OID = TYPE: VALUE
		line := formatWalkEntry(oid, value)

		_, writeErr := writer.WriteString(line + "\n")
		if writeErr != nil {
			return fmt.Errorf("%w: %w", ErrFailedToWriteEntry, writeErr)
		}
	}

	return nil
}

// formatWalkEntry formats a MIB entry as a walk file line.
func formatWalkEntry(oid string, value *OIDValue) string {
	// Ensure OID has leading dot
	if !strings.HasPrefix(oid, ".") {
		oid = "." + oid
	}

	// Format type name
	typeName := formatTypeName(value.Type)

	// Format value
	valueStr := formatValue(value.Type, value.Value)

	return fmt.Sprintf("%s = %s: %s", oid, typeName, valueStr)
}

// formatTypeName returns the walk file type name for an ASN.1 type.
func formatTypeName(asnType gosnmp.Asn1BER) string {
	switch asnType {
	case gosnmp.OctetString:
		return snmpTypeSTRING
	case gosnmp.Integer:
		return snmpTypeINTEGER
	case gosnmp.Gauge32:
		return "Gauge32"
	case gosnmp.Uinteger32:
		return "UInteger32"
	case gosnmp.Counter32:
		return "Counter32"
	case gosnmp.Counter64:
		return "Counter64"
	case gosnmp.TimeTicks:
		return "Timeticks"
	case gosnmp.ObjectIdentifier:
		return snmpTypeOID
	case gosnmp.IPAddress:
		return "IpAddress"
	case gosnmp.Opaque:
		return "Opaque"
	case gosnmp.Null:
		return "NULL"
	case gosnmp.EndOfContents, // Also covers UnknownType (same value)
		gosnmp.Boolean,
		gosnmp.BitString,
		gosnmp.ObjectDescription,
		gosnmp.NsapAddress,
		gosnmp.OpaqueFloat,
		gosnmp.OpaqueDouble,
		gosnmp.NoSuchObject,
		gosnmp.NoSuchInstance,
		gosnmp.EndOfMibView:
		return snmpTypeUnknown
	}

	// Unreachable - all cases handled above
	return snmpTypeUnknown
}

// formatValue formats a value for walk file output.
func formatValue(asnType gosnmp.Asn1BER, value any) string {
	switch asnType {
	case gosnmp.OctetString:
		return fmt.Sprintf("\"%v\"", value)
	case gosnmp.Integer, gosnmp.Gauge32, gosnmp.Counter32, gosnmp.Counter64, gosnmp.Uinteger32:
		return fmt.Sprintf("%v", value)
	case gosnmp.TimeTicks:
		return fmt.Sprintf("(%v)", value)
	case gosnmp.ObjectIdentifier:
		oid := fmt.Sprintf("%v", value)
		if !strings.HasPrefix(oid, ".") {
			oid = "." + oid
		}

		return oid
	case gosnmp.IPAddress:
		return fmt.Sprintf("%v", value)
	case gosnmp.Null:
		return ""
	case gosnmp.EndOfContents, // Also covers UnknownType (same value)
		gosnmp.Boolean,
		gosnmp.BitString,
		gosnmp.ObjectDescription,
		gosnmp.Opaque,
		gosnmp.NsapAddress,
		gosnmp.OpaqueFloat,
		gosnmp.OpaqueDouble,
		gosnmp.NoSuchObject,
		gosnmp.NoSuchInstance,
		gosnmp.EndOfMibView:
		return fmt.Sprintf("%v", value)
	}

	// Unreachable - all cases handled above
	return fmt.Sprintf("%v", value)
}
