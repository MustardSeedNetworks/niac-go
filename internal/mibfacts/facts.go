// Package mibfacts says what the standard MIB modules declare about an object:
// its syntax, its access and, for a table, its INDEX clause.
//
// It is an oracle for checking walks and never a source of values. A MIB does
// not say what a device would answer, only which answers are well formed, so
// nothing here can supply one (plan row F9).
//
// facts.jsonl is written by cmd/niac-mib-facts from the IETF, IANA and
// IEEE modules. Vendor modules are absent, so a vendor OID has no facts and is
// reported as such rather than as valid.
package mibfacts

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// Syntax is the declared SMI type of an object, reduced to what decides its
// encoding on the wire.
type Syntax string

// The syntaxes an object can be declared with.
const (
	SyntaxInteger        Syntax = "Integer32"
	SyntaxUnsigned       Syntax = "Unsigned32"
	SyntaxCounter32      Syntax = "Counter32"
	SyntaxCounter64      Syntax = "Counter64"
	SyntaxTimeTicks      Syntax = "TimeTicks"
	SyntaxIPAddress      Syntax = "IpAddress"
	SyntaxNetworkAddress Syntax = "NetworkAddress"
	SyntaxOID            Syntax = "OBJECT IDENTIFIER"
	SyntaxOctets         Syntax = "OCTET STRING"
	SyntaxBits           Syntax = "BITS"
	SyntaxOpaque         Syntax = "Opaque"
)

// Text is the character set a textual convention restricts an octet string to.
type Text string

// The character sets a DISPLAY-HINT can declare.
const (
	TextASCII Text = "ascii"
	TextUTF8  Text = "utf8"
)

// Access is the declared MAX-ACCESS, reduced to whether a manager can read it.
type Access string

// The access levels that decide whether an object may appear in a walk.
const (
	AccessReadable      Access = "readable"
	AccessNotAccessible Access = "not-accessible"
	AccessNotify        Access = "notify"
)

// Type is a declared syntax with its constraints.
type Type struct {
	Syntax Syntax `json:"syntax"`
	Text   Text   `json:"text,omitempty"`
	// Ranges bounds the value of a number, or the length of an octet string.
	Ranges [][2]int64 `json:"ranges,omitempty"`
	// Enum lists an enumerated INTEGER's values as inclusive runs.
	Enum [][2]int64 `json:"enum,omitempty"`
}

// IndexPart is one object of a table's INDEX clause.
type IndexPart struct {
	Type

	Name string `json:"name"`
}

// Object is one scalar or columnar object.
type Object struct {
	Type

	OID    string `json:"oid"`
	Name   string `json:"name"`
	Module string `json:"module"`
	Access Access `json:"access"`
	// Obsolete objects are still checked but not expected in coverage.
	Obsolete bool `json:"obsolete,omitempty"`
	// OnceInteger marks an Unsigned32 that an earlier edition of its module
	// declared INTEGER. IEEE 802.11 changed the tag without a new OID, and
	// agents built to the earlier edition are not wrong.
	OnceInteger bool `json:"onceInteger,omitempty"`
	// Row is the entry a column belongs to, empty for a scalar.
	Row string `json:"row,omitempty"`
}

// Row is a conceptual row: the INDEX clause its columns share.
type Row struct {
	OID     string      `json:"oid"`
	Name    string      `json:"name"`
	Implied bool        `json:"implied,omitempty"`
	Index   []IndexPart `json:"index"`
}

// Node is a name that is no object: a branch, a table, a notification or a
// conformance statement. A walk names one where it has no name for a row, and
// as the value of sysORID.
type Node struct {
	OID    string `json:"oid"`
	Name   string `json:"name"`
	Module string `json:"module"`
}

// Record is one line of the facts file: an object, a row or another name.
type Record struct {
	Object *Object `json:"object,omitempty"`
	Row    *Row    `json:"row,omitempty"`
	Node   *Node   `json:"node,omitempty"`
}

// Facts is a set of declarations, addressed by OID.
type Facts struct {
	objects map[string]*Object
	rows    map[string]*Row
	ordered []*Object
	// names holds every object, row and node by its lower-case name, which no two
	// standard modules give to different OIDs. modules says whose names they are.
	names   map[string]string
	modules map[string]bool
}

//go:embed facts.jsonl
var embedded []byte

// standard parses the embedded facts once; every caller shares the result,
// which nothing mutates.
var standard = sync.OnceValues(func() (*Facts, error) {
	return Parse(embedded)
})

// Standard returns the facts for the standard modules.
func Standard() (*Facts, error) { return standard() }

// Parse reads a facts file.
func Parse(content []byte) (*Facts, error) {
	facts := &Facts{
		objects: map[string]*Object{}, rows: map[string]*Row{},
		names: map[string]string{}, modules: map[string]bool{},
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	for number := 1; decoder.More(); number++ {
		var record Record
		var err error
		if err = decoder.Decode(&record); err != nil {
			return nil, fmt.Errorf("MIB facts record %d: %w", number, err)
		}
		switch {
		case record.Object != nil:
			facts.objects[record.Object.OID] = record.Object
			facts.ordered = append(facts.ordered, record.Object)
			facts.modules[strings.ToLower(record.Object.Module)] = true
			err = facts.name(record.Object.Name, record.Object.OID)
		case record.Row != nil:
			facts.rows[record.Row.OID] = record.Row
			err = facts.name(record.Row.Name, record.Row.OID)
		case record.Node != nil:
			facts.modules[strings.ToLower(record.Node.Module)] = true
			err = facts.name(record.Node.Name, record.Node.OID)
		}
		if err != nil {
			return nil, fmt.Errorf("MIB facts record %d: %w", number, err)
		}
	}
	for _, object := range facts.ordered {
		if object.Row != "" && facts.rows[object.Row] == nil {
			return nil, fmt.Errorf("MIB facts: %s has no row %s", object.Name, object.Row)
		}
	}

	return facts, nil
}

func (f *Facts) name(name, oid string) error {
	key := strings.ToLower(name)
	if other, taken := f.names[key]; taken && other != oid {
		return fmt.Errorf("%s names both %s and %s", name, other, oid)
	}
	f.names[key] = oid

	return nil
}

// Resolve returns the OID of a name such as IF-MIB::ifDescr and, for a column,
// the INDEX clause of its row. A newer module often takes over an object
// without a new name, so any standard module may stand before it. A vendor's
// may not: its object of the same name can be another one.
func (f *Facts) Resolve(module, name string) (string, []IndexPart, bool) {
	oid, known := f.names[strings.ToLower(name)]
	if !known || !f.modules[strings.ToLower(module)] {
		return "", nil, false
	}
	if object := f.objects[oid]; object != nil && object.Row != "" {
		return oid, f.rows[object.Row].Index, true
	}

	return oid, nil, true
}

// find returns the object an instance OID belongs to and the instance part
// after it. It returns nil when no standard module defines the object.
func (f *Facts) find(oid string) (*Object, string) {
	oid = strings.TrimPrefix(oid, ".")
	for prefix := oid; prefix != ""; {
		if object, ok := f.objects[prefix]; ok {
			return object, strings.TrimPrefix(strings.TrimPrefix(oid, prefix), ".")
		}
		cut := strings.LastIndexByte(prefix, '.')
		if cut < 0 {
			break
		}
		prefix = prefix[:cut]
	}

	return nil, ""
}
