package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/mibfacts"
)

// The compiler resolves base types and arcs from these two modules, so the
// fixture brings the little of them it uses.
const (
	fixtureSMI = `SNMPv2-SMI DEFINITIONS ::= BEGIN
org OBJECT IDENTIFIER ::= { iso 3 }
dod OBJECT IDENTIFIER ::= { org 6 }
internet OBJECT IDENTIFIER ::= { dod 1 }
private OBJECT IDENTIFIER ::= { internet 4 }
enterprises OBJECT IDENTIFIER ::= { private 1 }
Integer32 ::= INTEGER (-2147483648..2147483647)
Gauge32 ::= [APPLICATION 2] IMPLICIT INTEGER (0..4294967295)
END
`
	fixtureTC = `SNMPv2-TC DEFINITIONS ::= BEGIN
DisplayString ::= TEXTUAL-CONVENTION
    DISPLAY-HINT "255a"
    STATUS current
    DESCRIPTION "test"
    SYNTAX OCTET STRING (SIZE (0..255))
END
`
)

const fixtureMIB = `TEST-MIB DEFINITIONS ::= BEGIN
IMPORTS
    MODULE-IDENTITY, OBJECT-TYPE, Integer32, Gauge32, enterprises FROM SNMPv2-SMI
    DisplayString FROM SNMPv2-TC;
testMIB MODULE-IDENTITY
    LAST-UPDATED "202601010000Z"
    ORGANIZATION "test"
    CONTACT-INFO "test"
    DESCRIPTION "test"
    ::= { enterprises 99999 }
testTable OBJECT-TYPE
    SYNTAX SEQUENCE OF TestEntry
    MAX-ACCESS not-accessible
    STATUS current
    DESCRIPTION "test"
    ::= { testMIB 1 }
testEntry OBJECT-TYPE
    SYNTAX TestEntry
    MAX-ACCESS not-accessible
    STATUS current
    DESCRIPTION "test"
    INDEX { testPort, IMPLIED testName }
    ::= { testTable 1 }
TestEntry ::= SEQUENCE { testPort Integer32, testName DisplayString, testState INTEGER, testLoad Gauge32 }
testPort OBJECT-TYPE
    SYNTAX Integer32 (1..48)
    MAX-ACCESS not-accessible
    STATUS current
    DESCRIPTION "test"
    ::= { testEntry 1 }
testName OBJECT-TYPE
    SYNTAX DisplayString (SIZE (1..8))
    MAX-ACCESS not-accessible
    STATUS current
    DESCRIPTION "test"
    ::= { testEntry 2 }
testState OBJECT-TYPE
    SYNTAX INTEGER { up(1), down(2), unknown(4) }
    MAX-ACCESS read-only
    STATUS current
    DESCRIPTION "test"
    ::= { testEntry 3 }
testLoad OBJECT-TYPE
    SYNTAX Gauge32 (0..100)
    MAX-ACCESS read-only
    STATUS current
    DESCRIPTION "test"
    ::= { testEntry 4 }
END
`

func fixtureModules(text string) []module {
	return []module{
		{name: "SNMPv2-SMI", text: fixtureSMI},
		{name: "SNMPv2-TC", text: fixtureTC},
		{name: "TEST-MIB", text: text, retaggedInteger: true},
	}
}

func TestCompileCarriesEveryConstraint(t *testing.T) {
	content, err := compile(fixtureModules(fixtureMIB))
	if err != nil {
		t.Fatal(err)
	}
	facts, err := mibfacts.Parse(content)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		oid   string
		tag   gosnmp.Asn1BER
		value any
		want  mibfacts.Kind
	}{
		{name: "clean row", oid: "1.3.6.1.4.1.99999.1.1.3.48.97", tag: gosnmp.Integer, value: 4},
		{
			name: "gap in the enumeration", oid: "1.3.6.1.4.1.99999.1.1.3.48.97", tag: gosnmp.Integer, value: 3,
			want: mibfacts.KindValue,
		},
		{
			name: "index out of range", oid: "1.3.6.1.4.1.99999.1.1.3.49.97", tag: gosnmp.Integer, value: 1,
			want: mibfacts.KindIndex,
		},
		{
			name: "implied name missing", oid: "1.3.6.1.4.1.99999.1.1.3.48", tag: gosnmp.Integer, value: 1,
			want: mibfacts.KindIndex,
		},
		{
			name: "not accessible", oid: "1.3.6.1.4.1.99999.1.1.1.48.97", tag: gosnmp.Integer, value: 48,
			want: mibfacts.KindAccess,
		},
		{name: "gauge", oid: "1.3.6.1.4.1.99999.1.1.4.48.97", tag: gosnmp.Gauge32, value: uint32(100)},
		{name: "retagged gauge", oid: "1.3.6.1.4.1.99999.1.1.4.48.97", tag: gosnmp.Integer, value: 100},
		{
			name: "gauge out of range", oid: "1.3.6.1.4.1.99999.1.1.4.48.97", tag: gosnmp.Gauge32, value: uint32(101),
			want: mibfacts.KindValue,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			findings, known := facts.Check(test.oid, test.tag, test.value)
			if !known {
				t.Fatal("object was not compiled")
			}
			if test.want == "" && len(findings) != 0 {
				t.Fatalf("clean binding reported %v", findings)
			}
			if test.want != "" && (len(findings) != 1 || findings[0].Kind != test.want) {
				t.Fatalf("findings = %v, want one %s", findings, test.want)
			}
		})
	}
}

func TestCompileKeepsNamesThatHaveNoValue(t *testing.T) {
	content, err := compile(fixtureModules(fixtureMIB))
	if err != nil {
		t.Fatal(err)
	}
	facts, err := mibfacts.Parse(content)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"testMIB":   "1.3.6.1.4.1.99999",
		"testTable": "1.3.6.1.4.1.99999.1",
		"testEntry": "1.3.6.1.4.1.99999.1.1",
		"testState": "1.3.6.1.4.1.99999.1.1.3",
	} {
		got, _, known := facts.Resolve("TEST-MIB", name)
		if !known || strings.TrimPrefix(got, ".") != want {
			t.Errorf("%s = %q, %t, want %s", name, got, known, want)
		}
	}
	if oid, _, known := facts.Resolve("OTHER-MIB", "testState"); known {
		t.Errorf("a module nobody compiled resolves to %s", oid)
	}
}

// The compiler skips what it cannot follow without an error, so an object
// missing from its output has to fail the run.
func TestCompileRefusesAnIncompleteModule(t *testing.T) {
	broken := strings.Replace(fixtureMIB, "::= { testEntry 4 }", "::= { noSuchNode 4 }", 1)
	if _, err := compile(fixtureModules(broken)); err == nil {
		t.Fatal("a module with an unplaced object compiled")
	}
}

func TestExtractFromRFC(t *testing.T) {
	document := `Prose naming TEST-MIB.

   TEST-MIB DEFINITIONS ::= BEGIN
   MY-MACRO MACRO ::=
   BEGIN
   END
   first

Author                       Standards Track                    [Page 3]
` + "\f" + `RFC 9999                       Test MIB                    January 2026

   second
   END
   trailing prose
`
	text, err := extractFromRFC(document, "TEST-MIB")
	if err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{"first", "second"} {
		if !strings.Contains(text, kept) {
			t.Errorf("module lost %q: %s", kept, text)
		}
	}
	for _, dropped := range []string{"[Page", "RFC 9999", "prose", "Prose"} {
		if strings.Contains(text, dropped) {
			t.Errorf("module kept %q: %s", dropped, text)
		}
	}

	if _, err = extractFromRFC(document, "OTHER-MIB"); err == nil {
		t.Error("found a module the document does not carry")
	}
	if _, err = extractFromRFC(strings.Replace(document, "second\n   END", "second", 1), "TEST-MIB"); err == nil {
		t.Error("accepted a module with no closing END")
	}
}

// A cached file is only trusted by its digest, and a rewrite that matches
// nothing means the publisher changed the text it was written for.
func TestFetchModulesRejectsAStaleRewrite(t *testing.T) {
	cache := t.TempDir()
	pinned := source{Module: "TEST-MIB", URL: "https://example.invalid/test.mib", SHA256: digest([]byte(fixtureMIB))}
	if err := os.WriteFile(filepath.Join(cache, pinned.SHA256), []byte(fixtureMIB), outputMode); err != nil {
		t.Fatal(err)
	}

	modules, err := fetchModules(t.Context(), []source{pinned}, cache)
	if err != nil || len(modules) != 1 || modules[0].text != fixtureMIB {
		t.Fatalf("modules = %v, %v; want the cached text", modules, err)
	}
	pinned.Rewrite = [][2]string{{"not in the module", ""}}
	if _, err = fetchModules(t.Context(), []source{pinned}, cache); err == nil {
		t.Error("accepted a rewrite that matches nothing")
	}
}

// The facts checked in come from the sources listed and nowhere else.
func TestFactsNameOnlyListedModules(t *testing.T) {
	sources, err := loadSources()
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, wanted := range sources {
		listed[wanted.Module] = true
	}
	content, err := os.ReadFile("../../internal/mibfacts/facts.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(content)) {
		_, rest, found := strings.Cut(line, `"module":"`)
		if !found {
			continue
		}
		if name, _, _ := strings.Cut(rest, `"`); !listed[name] {
			t.Fatalf("facts carry %s, which sources.json does not list", name)
		}
	}
}
