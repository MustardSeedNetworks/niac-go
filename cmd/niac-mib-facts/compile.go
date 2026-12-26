package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"

	"github.com/sleepinggenius2/gosmi"
	"github.com/sleepinggenius2/gosmi/smi"
	"github.com/sleepinggenius2/gosmi/types"

	"github.com/MustardSeedNetworks/niac-go/internal/mibfacts"
)

// networkAddress is SMIv1's CHOICE of address families. The compiler has no
// type for it, and IPv4 is the only family it ever gained.
const networkAddress = "NetworkAddress"

// compile turns module text into the facts file. Modules come first to last in
// order of authority: when two define the same OID the first one speaks.
func compile(modules []module) ([]byte, error) {
	files := fstest.MapFS{}
	for _, mib := range modules {
		files[mib.name] = &fstest.MapFile{Data: []byte(mib.text)}
	}
	records := map[string]mibfacts.Record{}
	var failures []error
	for _, mib := range modules {
		if err := compileModule(mib, files, records); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", mib.name, err))
		}
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}

	return encode(records)
}

// compileModule starts the compiler afresh for each module, because it cannot
// place a second module under an OID arc that an earlier one spelled out.
func compileModule(mib module, files fs.ReadDirFS, records map[string]mibfacts.Record) error {
	gosmi.Init()
	defer gosmi.Exit()
	gosmi.SetFS(gosmi.NamedFS("sources", files))
	if _, err := gosmi.LoadModule(mib.name); err != nil {
		return fmt.Errorf("load: %w", err)
	}
	loaded, err := gosmi.GetModule(mib.name)
	if err != nil {
		return fmt.Errorf("load: %w", err)
	}

	nodes := map[string]gosmi.SmiNode{}
	for _, node := range loaded.GetNodes() {
		nodes[node.Name] = node
	}
	// The compiler skips what it cannot place without saying so, and a missing
	// object would read as "not in any MIB". Hold it to the source text.
	var failures []error
	for _, name := range declaredObjects(mib.text) {
		node, ok := nodes[name]
		if !ok || node.OidLen == 0 {
			failures = append(failures, fmt.Errorf("%s was not compiled", name))

			continue
		}
		oid := node.Oid.String()
		if _, taken := records[oid]; taken {
			continue
		}
		record, recordErr := describeNode(node, mib)
		if recordErr != nil {
			failures = append(failures, fmt.Errorf("%s: %w", name, recordErr))
		}
		if record.Object != nil || record.Row != nil {
			records[oid] = record
		}
	}
	for _, name := range slices.Sorted(maps.Keys(nodes)) {
		node := nodes[name]
		oid := node.Oid.String()
		if _, taken := records[oid]; taken || !namesNoObject(node) {
			continue
		}
		records[oid] = mibfacts.Record{Node: &mibfacts.Node{OID: oid, Name: name, Module: mib.name}}
	}

	return errors.Join(failures...)
}

func namesNoObject(node gosmi.SmiNode) bool {
	const kinds = types.NodeNode | types.NodeNotification | types.NodeGroup | types.NodeCompliance |
		types.NodeCapabilities | types.NodeTable

	return node.OidLen > 0 && node.Kind&kinds != 0
}

// declaredObjects lists the names a module defines with OBJECT-TYPE.
func declaredObjects(text string) []string {
	comment := regexp.MustCompile(`--[^\n]*`)
	declaration := regexp.MustCompile(`(?m)^\s*([a-z][A-Za-z0-9-]*)\s+OBJECT-TYPE\s`)
	var names []string
	for _, match := range declaration.FindAllStringSubmatch(comment.ReplaceAllString(text, ""), -1) {
		names = append(names, match[1])
	}

	return names
}

func describeNode(node gosmi.SmiNode, mib module) (mibfacts.Record, error) {
	if node.Kind == types.NodeRow {
		row, err := describeRow(node, mib)

		return mibfacts.Record{Row: row}, err
	}
	if node.Kind == types.NodeScalar || node.Kind == types.NodeColumn {
		object, err := describeObject(node, mib)

		return mibfacts.Record{Object: object}, err
	}

	return mibfacts.Record{}, nil
}

func describeRow(node gosmi.SmiNode, mib module) (*mibfacts.Row, error) {
	row := &mibfacts.Row{OID: node.Oid.String(), Name: node.Name, Implied: node.GetImplied()}
	for _, column := range node.GetIndex() {
		declared, err := describeType(column, mib)
		if err != nil {
			return nil, fmt.Errorf("index %s: %w", column.Name, err)
		}
		row.Index = append(row.Index, mibfacts.IndexPart{Name: column.Name, Type: declared})
	}
	if len(row.Index) == 0 {
		return nil, errors.New("row has no INDEX")
	}

	return row, nil
}

func describeObject(node gosmi.SmiNode, mib module) (*mibfacts.Object, error) {
	declared, err := describeType(node, mib)
	if err != nil {
		return nil, err
	}
	access, err := describeAccess(node, mib)
	if err != nil {
		return nil, err
	}
	object := &mibfacts.Object{
		OID: node.Oid.String(), Name: node.Name, Module: mib.name, Access: access,
		Obsolete: node.Status == types.StatusObsolete, Type: declared,
		OnceInteger: mib.retaggedInteger && declared.Syntax == mibfacts.SyntaxUnsigned,
	}
	if node.Kind == types.NodeColumn {
		object.Row = object.OID[:strings.LastIndexByte(object.OID, '.')]
	}

	return object, nil
}

func describeAccess(node gosmi.SmiNode, mib module) (mibfacts.Access, error) {
	if node.Access == types.AccessReadOnly || node.Access == types.AccessReadWrite {
		return mibfacts.AccessReadable, nil
	}
	if node.Access == types.AccessNotAccessible {
		return mibfacts.AccessNotAccessible, nil
	}
	// The compiler misspells accessible-for-notify and so loses it.
	if node.Access == types.AccessUnknown && declaresNotify(node.Name, mib.text) {
		return mibfacts.AccessNotify, nil
	}

	return "", fmt.Errorf("access %s", node.Access)
}

// describeType walks from the object's own type up through the textual
// conventions it is derived from. The nearest constraint wins, because a
// refinement narrows the convention it refines.
func describeType(node gosmi.SmiNode, mib module) (mibfacts.Type, error) {
	declared := mibfacts.Type{}
	nearest := smi.GetNodeType(node.GetRaw())
	if nearest == nil {
		if usesNetworkAddress(node.Name, mib.text) {
			return mibfacts.Type{Syntax: mibfacts.SyntaxNetworkAddress}, nil
		}

		return declared, errors.New("no type")
	}

	// The compiler files a BITS convention under enumerations.
	if derivesFromBits(nearest) {
		return mibfacts.Type{Syntax: mibfacts.SyntaxBits}, nil
	}

	hint := ""
	for smiType := nearest; smiType != nil; smiType = smi.GetParentType(smiType) {
		if err := inheritType(&declared, smiType); err != nil {
			return declared, err
		}
		if hint == "" {
			hint = smiType.Format
		}
	}
	if declared.Syntax == "" {
		declared.Syntax = baseSyntax(nearest.BaseType)
	}
	switch declared.Syntax {
	case "":
		return declared, fmt.Errorf("base type %s", nearest.BaseType)
	case mibfacts.SyntaxOctets:
		declared.Text = hintText(hint)
	case mibfacts.SyntaxInteger, mibfacts.SyntaxUnsigned:
	case mibfacts.SyntaxCounter32, mibfacts.SyntaxCounter64, mibfacts.SyntaxTimeTicks, mibfacts.SyntaxIPAddress,
		mibfacts.SyntaxNetworkAddress, mibfacts.SyntaxOID, mibfacts.SyntaxBits, mibfacts.SyntaxOpaque:
		// The syntax already fixes the size; the compiler restates it as a range.
		declared.Ranges = nil
	}

	return declared, nil
}

// inheritType fills in what no nearer type has declared.
func inheritType(declared *mibfacts.Type, smiType *types.SmiType) error {
	var err error
	if declared.Syntax == "" {
		declared.Syntax = applicationSyntax(smiType)
	}
	if declared.Ranges == nil {
		if declared.Ranges, err = ranges(smiType); err != nil {
			return err
		}
	}
	if declared.Enum == nil && smiType.BaseType == types.BaseTypeEnum {
		declared.Enum, err = enumRuns(smiType)
	}

	return err
}

func derivesFromBits(smiType *types.SmiType) bool {
	for ; smiType != nil; smiType = smi.GetParentType(smiType) {
		if smiType.BaseType == types.BaseTypeBits {
			return true
		}
	}

	return false
}

func declaresNotify(name, text string) bool {
	declaration := regexp.MustCompile(
		`(?m)^\s*` + regexp.QuoteMeta(name) + `\s+OBJECT-TYPE\s+SYNTAX[^"]*?MAX-ACCESS\s+accessible-for-notify\s`)

	return declaration.MatchString(text)
}

func usesNetworkAddress(name, text string) bool {
	declaration := regexp.MustCompile(
		`(?m)^\s*` + regexp.QuoteMeta(name) + `\s+OBJECT-TYPE\s+SYNTAX\s+` + networkAddress + `\s`)

	return declaration.MatchString(text)
}

// applicationSyntax recognizes the types the SMI modules define, which share a
// base type and differ only in the tag they put on the wire.
func applicationSyntax(smiType *types.SmiType) mibfacts.Syntax {
	owner := smi.GetTypeModule(smiType)
	if owner == nil || (owner.Name != "SNMPv2-SMI" && owner.Name != "RFC1155-SMI") {
		return ""
	}
	switch smiType.Name {
	case "Counter32", "Counter":
		return mibfacts.SyntaxCounter32
	case "Counter64":
		return mibfacts.SyntaxCounter64
	case "Gauge32", "Gauge", "Unsigned32":
		return mibfacts.SyntaxUnsigned
	case "TimeTicks":
		return mibfacts.SyntaxTimeTicks
	case "IpAddress":
		return mibfacts.SyntaxIPAddress
	case "Opaque":
		return mibfacts.SyntaxOpaque
	default:
		return ""
	}
}

// baseSyntax covers what no SMI application type claimed. The compiler calls
// INTEGER (0..65535) unsigned because of its range, but only Unsigned32 and
// Gauge32 carry that tag: a bare number is an INTEGER whatever its bounds.
func baseSyntax(base types.BaseType) mibfacts.Syntax {
	numbers := []types.BaseType{
		types.BaseTypeInteger32, types.BaseTypeInteger64, types.BaseTypeUnsigned32, types.BaseTypeUnsigned64,
		types.BaseTypeEnum,
	}
	if slices.Contains(numbers, base) {
		return mibfacts.SyntaxInteger
	}
	if base == types.BaseTypeOctetString {
		return mibfacts.SyntaxOctets
	}
	if base == types.BaseTypeObjectIdentifier {
		return mibfacts.SyntaxOID
	}

	return ""
}

// hintText reads the character set out of a DISPLAY-HINT such as "255a".
func hintText(hint string) mibfacts.Text {
	switch strings.TrimLeft(hint, "0123456789") {
	case "a":
		return mibfacts.TextASCII
	case "t":
		return mibfacts.TextUTF8
	default:
		return ""
	}
}

func ranges(smiType *types.SmiType) ([][2]int64, error) {
	var bounds [][2]int64
	for current := smi.GetFirstRange(smiType); current != nil; current = smi.GetNextRange(current) {
		lowest, lowErr := number(current.MinValue)
		highest, highErr := number(current.MaxValue)
		if err := errors.Join(lowErr, highErr); err != nil {
			return nil, err
		}
		bounds = append(bounds, [2]int64{lowest, highest})
	}
	if len(bounds) == 1 && bounds[0] == [2]int64{0, math.MaxUint32} {
		return nil, nil
	}

	return bounds, nil
}

func enumRuns(smiType *types.SmiType) ([][2]int64, error) {
	var values []int64
	for current := smi.GetFirstNamedNumber(smiType); current != nil; current = smi.GetNextNamedNumber(current) {
		value, err := number(current.Value)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", current.Name, err)
		}
		values = append(values, value)
	}
	slices.Sort(values)

	var runs [][2]int64
	for _, value := range values {
		if last := len(runs) - 1; last >= 0 && value <= runs[last][1]+1 {
			runs[last][1] = value

			continue
		}
		runs = append(runs, [2]int64{value, value})
	}

	return runs, nil
}

func number(value types.SmiValue) (int64, error) {
	switch typed := value.Value.(type) {
	case int32:
		return int64(typed), nil
	case uint32:
		return int64(typed), nil
	case int64:
		return typed, nil
	case uint64:
		return int64(min(typed, math.MaxInt64)), nil
	default:
		return 0, fmt.Errorf("the compiler gave %T for a number", value.Value)
	}
}

func encode(records map[string]mibfacts.Record) ([]byte, error) {
	oids := make([]string, 0, len(records))
	for oid := range records {
		oids = append(oids, oid)
	}
	slices.SortFunc(oids, compareOIDs)

	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	for _, oid := range oids {
		if err := encoder.Encode(records[oid]); err != nil {
			return nil, fmt.Errorf("encode %s: %w", oid, err)
		}
	}

	return out.Bytes(), nil
}

func compareOIDs(left, right string) int {
	return slices.CompareFunc(strings.Split(left, "."), strings.Split(right, "."), func(a, b string) int {
		first, _ := strconv.Atoi(a)
		second, _ := strconv.Atoi(b)

		return cmp.Compare(first, second)
	})
}
