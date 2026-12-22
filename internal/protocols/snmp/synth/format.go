package synth

import (
	"fmt"
	"io"
	"strings"
)

// Walk-file line emission helpers. The format the simulator's walk
// parser accepts is:
//
//   .1.3.6.1.2.1.1.5.0 = STRING: "router-1"
//
// We always include the leading dot. Whitespace + quoting match what
// `snmpwalk -OnQ` emits so the simulator's existing parser handles
// these lines without special-casing.

func emitString(w io.Writer, oid, value string) {
	fmt.Fprintf(w, ".%s = STRING: %q\n", oid, value)
}

func emitOID(w io.Writer, oid, value string) {
	fmt.Fprintf(w, ".%s = OID: .%s\n", oid, value)
}

func emitInteger(w io.Writer, oid string, value int) {
	fmt.Fprintf(w, ".%s = INTEGER: %d\n", oid, value)
}

func emitCounter32(w io.Writer, oid string, value uint32) {
	fmt.Fprintf(w, ".%s = Counter32: %d\n", oid, value)
}

func emitGauge32(w io.Writer, oid string, value uint32) {
	fmt.Fprintf(w, ".%s = Gauge32: %d\n", oid, value)
}

func emitTimeticks(w io.Writer, oid string, value uint32) {
	fmt.Fprintf(w, ".%s = Timeticks: (%d) 0:00:00.00\n", oid, value)
}

func emitIPAddress(w io.Writer, oid, value string) {
	fmt.Fprintf(w, ".%s = IpAddress: %s\n", oid, value)
}

// emitPhysAddress writes a colon-separated MAC as the six octets it stands for.
// As a STRING it would replay as 17 characters of text.
func emitPhysAddress(w io.Writer, oid, value string) {
	fmt.Fprintf(w, ".%s = Hex-STRING: %s\n", oid, strings.ReplaceAll(value, ":", " "))
}
