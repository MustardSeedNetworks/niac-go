package mibfacts_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/mibfacts"
)

func standard(t *testing.T) *mibfacts.Facts {
	t.Helper()
	facts, err := mibfacts.Standard()
	if err != nil {
		t.Fatal(err)
	}

	return facts
}

func TestCheck(t *testing.T) {
	const (
		integer = gosnmp.Integer
		octets  = gosnmp.OctetString
		gauge   = gosnmp.Gauge32
	)
	mac := []byte{0, 1, 2, 3, 4, 5}
	tests := []struct {
		name  string
		oid   string
		tag   gosnmp.Asn1BER
		value any
		// want is empty for a clean binding.
		want    mibfacts.Kind
		message string
	}{
		{name: "enumeration", oid: ".1.3.6.1.2.1.2.2.1.8.1", tag: integer, value: 1},
		{
			name: "outside the enumeration", oid: ".1.3.6.1.2.1.2.2.1.8.1", tag: integer, value: 9,
			want: mibfacts.KindValue, message: "9 is not one of the declared values 1..7",
		},
		{name: "OID without a leading dot", oid: "1.3.6.1.2.1.2.2.1.8.1", tag: integer, value: 1},
		{
			name: "outside the range", oid: ".1.3.6.1.2.1.1.7.0", tag: integer, value: 128,
			want: mibfacts.KindValue, message: "128 is outside the declared range 0..127",
		},
		{
			name: "counter above 32 bits", oid: ".1.3.6.1.2.1.2.2.1.10.1", tag: gosnmp.Counter32,
			value: uint64(1) << 32, want: mibfacts.KindValue, message: "4294967296 does not fit Counter32",
		},
		{
			name: "gauge served as a counter", oid: ".1.3.6.1.2.1.2.2.1.21.1", tag: gosnmp.Counter32,
			value: uint32(0), want: mibfacts.KindType, message: "recorded as Counter32",
		},
		{name: "ASCII text", oid: ".1.3.6.1.2.1.1.1.0", tag: octets, value: "switch"},
		{
			name: "non-ASCII DisplayString", oid: ".1.3.6.1.2.1.1.1.0", tag: octets, value: "caf\xc3\xa9",
			want: mibfacts.KindText, message: "octet 3 is 0xC3",
		},
		{
			name: "text longer than declared", oid: ".1.3.6.1.2.1.1.5.0", tag: octets,
			value: strings.Repeat("a", 256), want: mibfacts.KindSize, message: "256 octets",
		},
		{name: "bridge address", oid: ".1.3.6.1.2.1.17.1.1.0", tag: octets, value: mac},
		{
			name: "MAC address spelled out", oid: ".1.3.6.1.2.1.17.1.1.0", tag: octets, value: "00:01:02:03:04:05",
			want: mibfacts.KindSize, message: "17 octets, declared 6",
		},
		{
			name: "scalar without its instance", oid: ".1.3.6.1.2.1.1.7.1", tag: integer, value: 2,
			want: mibfacts.KindIndex, message: "a scalar has instance 0",
		},
		{
			name: "not-accessible column", oid: ".1.3.6.1.2.1.17.7.1.2.2.1.1.10.0.1.2.3.4.5", tag: octets, value: mac,
			want: mibfacts.KindAccess, message: "no agent returns it",
		},
		{
			name: "SMIv1 NetworkAddress index", oid: ".1.3.6.1.2.1.3.1.1.2.7.1.10.0.0.1", tag: octets, value: mac,
		},
		{
			name: "SMIv1 NetworkAddress index without its tag", oid: ".1.3.6.1.2.1.3.1.1.2.7.10.0.0.1", tag: octets,
			value: mac, want: mibfacts.KindIndex, message: "starts with arc 1",
		},
		{name: "row that AUGMENTS ifEntry", oid: ".1.3.6.1.2.1.31.1.1.1.15.3", tag: gauge, value: uint32(1000)},
		{
			name: "row that AUGMENTS ifEntry with a spare arc", oid: ".1.3.6.1.2.1.31.1.1.1.15.3.1", tag: gauge,
			value: uint32(1000), want: mibfacts.KindIndex, message: "1 arcs left over",
		},
		{
			name: "length prefix no OID can hold", oid: ".1.3.6.1.6.3.16.1.4.1.4.4294967295.97", tag: integer,
			value: 1, want: mibfacts.KindIndex, message: "more than an OID can hold",
		},
		{name: "IMPLIED name index", oid: ".1.3.6.1.6.3.13.1.1.1.2.97.98", tag: octets, value: "tag"},
		{
			name:  "802.11 value under its earlier INTEGER tag",
			oid:   ".1.2.840.10036.2.1.1.2.1",
			tag:   integer,
			value: 2347,
		},
		{
			name: "802.11 value under neither tag", oid: ".1.2.840.10036.2.1.1.2.1", tag: gosnmp.Counter32,
			value: uint32(2347), want: mibfacts.KindType, message: "recorded as Counter32",
		},
	}
	facts := standard(t)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			findings, known := facts.Check(test.oid, test.tag, test.value)
			if !known {
				t.Fatalf("%s is not in the facts", test.oid)
			}
			if test.want == "" {
				if len(findings) != 0 {
					t.Fatalf("clean binding reported %v", findings)
				}

				return
			}
			if len(findings) != 1 {
				t.Fatalf("findings = %v, want one", findings)
			}
			if got := findings[0]; got.Kind != test.want || !strings.Contains(got.Message, test.message) {
				t.Errorf("got %s %q, want %s containing %q", got.Kind, got.Message, test.want, test.message)
			}
		})
	}
}

// ipCidrRouteTable is indexed by destination, mask, TOS and next hop: 13 arcs.
// The clause comes from the MIB, so a table indexed with any other count is
// caught however plausible its rows look.
func TestCheckRequiresTheFullRouteIndex(t *testing.T) {
	const column = ".1.3.6.1.2.1.4.24.4.1.5"
	index := []string{"10", "1", "0", "0", "255", "255", "0", "0", "0", "10", "0", "0", "1"}
	facts := standard(t)

	findings, known := facts.Check(column+"."+strings.Join(index, "."), gosnmp.Integer, 3)
	if !known || len(findings) != 0 {
		t.Fatalf("13-arc index: known=%v findings=%v, want a clean check", known, findings)
	}
	for drop := range index {
		short := strings.Join(slices.Concat(index[:drop], index[drop+1:]), ".")
		findings, _ = facts.Check(column+"."+short, gosnmp.Integer, 3)
		if len(findings) != 1 || findings[0].Kind != mibfacts.KindIndex {
			t.Errorf("12-arc index %s: findings = %v, want one index finding", short, findings)
		}
	}
	findings, _ = facts.Check(column+"."+strings.Join(index, ".")+".1", gosnmp.Integer, 3)
	if len(findings) != 1 || findings[0].Kind != mibfacts.KindIndex {
		t.Errorf("14-arc index: findings = %v, want one index finding", findings)
	}
}

func TestCheckLeavesVendorObjectsUnjudged(t *testing.T) {
	findings, known := standard(t).Check(".1.3.6.1.4.1.9.9.23.1.2.1.1.4.1.1", gosnmp.OctetString, "x")
	if known || findings != nil {
		t.Errorf("vendor object: known=%v findings=%v, want unknown and none", known, findings)
	}
}

func TestCoverage(t *testing.T) {
	facts := standard(t)
	scores := facts.Coverage([]string{
		".1.3.6.1.2.1.2.1.0",
		".1.3.6.1.2.1.2.2.1.8.1", ".1.3.6.1.2.1.2.2.1.8.2",
		".1.3.6.1.4.1.9.1.1.0",
	})
	if len(scores) != 1 || scores[0].Module != "IF-MIB" {
		t.Fatalf("scores = %+v, want IF-MIB alone", scores)
	}
	if scores[0].Answered != 2 || scores[0].Readable < 40 {
		t.Errorf("IF-MIB = %+v, want 2 answered of its 40 or more readable objects", scores[0])
	}
}

func TestParseRejectsDamagedFacts(t *testing.T) {
	if _, err := mibfacts.Parse([]byte("{\"object\":\n")); err == nil {
		t.Error("truncated facts parsed")
	}
	twice := `{"node":{"oid":".1.3.1","name":"twice","module":"A-MIB"}}
{"node":{"oid":".1.3.2","name":"Twice","module":"B-MIB"}}`
	if _, err := mibfacts.Parse([]byte(twice)); err == nil {
		t.Error("a name with two meanings parsed")
	}
}
