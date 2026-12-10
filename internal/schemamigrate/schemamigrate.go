// Package schemamigrate brings scenario YAML written by an earlier NIAC up to
// the current authoring schema.
//
// The parser stays strict and has no aliases (pre-1.0, owner §29). An upgrade
// must still leave the operator's own saved files loadable, so the daemon runs
// every registered migration over them once at start. Each migration is a
// targeted text edit located through the YAML tree, so the rest of an
// operator's file keeps its exact text and comments. A migration that finds
// nothing to change leaves the document alone, which is what makes a second
// run a no-op.
package schemamigrate

import (
	"bytes"
	"fmt"
	"slices"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Migration is one schema change an older file may still carry.
type Migration struct {
	// ID names the change in logs and in the release that made it.
	ID string
	// Apply returns the document migrated, and whether it changed.
	Apply func(source []byte, root *yaml.Node) ([]byte, bool, error)
}

// Registry is every migration, oldest first. A rename appends its entry here
// in the same change that renames the key.
func Registry() []Migration {
	return []Migration{
		{ID: "dhcp-domain-name-servers", Apply: dhcpDomainNameServers},
	}
}

// YAML runs every migration over one scenario document and returns the IDs
// that changed it. A document that does not parse is returned unchanged: it
// was not loadable before either, and the loader reports it with a position.
func YAML(source []byte) ([]byte, []string, error) {
	var applied []string
	for _, migration := range Registry() {
		root, parsed := parse(source)
		if !parsed {
			return source, applied, nil
		}
		migrated, changed, err := migration.Apply(source, root)
		if err != nil {
			return source, applied, fmt.Errorf("%s: %w", migration.ID, err)
		}
		if changed {
			source = migrated
			applied = append(applied, migration.ID)
		}
	}
	return source, applied, nil
}

func parse(source []byte) (*yaml.Node, bool) {
	var root yaml.Node
	return &root, yaml.Unmarshal(source, &root) == nil
}

// dhcpDomainNameServers rewrites dhcp.domain_name_server, one address, as the
// list dhcp.domain_name_servers that replaced it in v0.144.0 (#3362). An empty
// value is dropped: it offered no resolver, and an empty list entry is not an
// address.
//
// The edit is made in the source text so the rest of the operator's file keeps
// its exact bytes. When a node's position does not lead back to the key in the
// text, the document is re-encoded from the tree instead: less faithful to the
// operator's formatting, but migrated.
func dhcpDomainNameServers(source []byte, root *yaml.Node) ([]byte, bool, error) {
	var found []dnsKey
	walkMappings(root, func(key string, value *yaml.Node) {
		if key != "dhcp" || value.Kind != yaml.MappingNode {
			return
		}
		for index := 0; index+1 < len(value.Content); index += 2 {
			if value.Content[index].Value == legacyDNSKey {
				found = append(found, dnsKey{mapping: value, index: index})
			}
		}
	})
	if len(found) == 0 {
		return source, false, nil
	}
	for _, key := range found {
		if value := key.value(); value.Kind != yaml.ScalarNode {
			return nil, false, fmt.Errorf("line %d: %s is not a single address", value.Line, legacyDNSKey)
		}
	}
	if edited, ok := editDNSKeys(source, found); ok {
		return edited, true, nil
	}
	return reencodeDNSKeys(root, found)
}

const (
	legacyDNSKey  = "domain_name_server"
	currentDNSKey = "domain_name_servers"
	// mappingPair is a key node and its value node in Content.
	mappingPair = 2
	// encodeIndent matches the indentation NIAC writes scenarios with.
	encodeIndent = 2
)

// dnsKey is one legacy key: its mapping and the key's index in Content.
type dnsKey struct {
	mapping *yaml.Node
	index   int
}

func (k dnsKey) key() *yaml.Node   { return k.mapping.Content[k.index] }
func (k dnsKey) value() *yaml.Node { return k.mapping.Content[k.index+1] }

func emptyValue(value *yaml.Node) bool { return value.Value == "" || value.Tag == "!!null" }

// span is a byte range of the source and its replacement.
type span struct {
	start, end int
	text       string
}

// editDNSKeys rewrites each key in the text. It reports false, changing
// nothing, when any position fails to lead back to the key it names.
func editDNSKeys(source []byte, found []dnsKey) ([]byte, bool) {
	lines := indexLines(source)
	spans := make([]span, 0, len(found))
	for _, key := range found {
		edit, ok := lines.dnsEdit(source, key)
		if !ok {
			return nil, false
		}
		spans = append(spans, edit)
	}
	slices.SortFunc(spans, func(a, b span) int { return b.start - a.start })
	edited := slices.Clone(source)
	for index, edit := range spans {
		if index > 0 && edit.end > spans[index-1].start {
			return nil, false
		}
		edited = slices.Concat(edited[:edit.start], []byte(edit.text), edited[edit.end:])
	}
	if _, parsed := parse(edited); !parsed {
		return nil, false
	}
	return edited, true
}

// dnsEdit is the replacement for one key: the key and its value become the
// list, or, for an empty value, are removed with a flow comma or the whole
// line they stood on.
func (l lineIndex) dnsEdit(source []byte, key dnsKey) (span, bool) {
	start, ok := l.offset(source, key.key().Line, key.key().Column)
	if !ok || !bytes.HasPrefix(source[start:], []byte(legacyDNSKey)) {
		return span{}, false
	}
	lineEnd := l.lineEnd(source, key.key().Line)
	after := start + len(legacyDNSKey)
	colon := after + len(source[after:lineEnd]) - len(bytes.TrimLeft(source[after:lineEnd], " \t"))
	if colon >= lineEnd || source[colon] != ':' {
		return span{}, false
	}
	value := key.value()
	if emptyValue(value) {
		end := colon + 1
		end += len(source[end:lineEnd]) - len(bytes.TrimLeft(source[end:lineEnd], " \t"))
		end += emptyScalarWidth(source[end:lineEnd])
		return dropSpan(source, l, key.key().Line, start, end), true
	}
	valueStart, ok := l.offset(source, value.Line, value.Column)
	if !ok || value.Line != key.key().Line || valueStart <= colon || valueStart >= lineEnd {
		return span{}, false
	}
	valueEnd := valueStart + scalarWidth(source[valueStart:lineEnd])
	return span{start, valueEnd, currentDNSKey + ": [" + string(source[valueStart:valueEnd]) + "]"}, true
}

// dropSpan removes start..end, a following flow comma, and the whole line
// when nothing else was on it.
func dropSpan(source []byte, l lineIndex, line, start, end int) span {
	lineStart, lineEnd := l.starts[line-1], l.lineEnd(source, line)
	rest := bytes.TrimLeft(source[end:lineEnd], " \t")
	if len(bytes.TrimSpace(source[lineStart:start])) == 0 && len(bytes.TrimSpace(rest)) == 0 {
		next := len(source)
		if line < len(l.starts) {
			next = l.starts[line]
		}
		return span{lineStart, next, ""}
	}
	if bytes.HasPrefix(rest, []byte(",")) {
		end = lineEnd - len(bytes.TrimLeft(rest[1:], " \t"))
	}
	return span{start, end, ""}
}

// reencodeDNSKeys renames each key in the tree and encodes the document.
func reencodeDNSKeys(root *yaml.Node, found []dnsKey) ([]byte, bool, error) {
	for _, key := range slices.Backward(found) {
		value := key.value()
		if emptyValue(value) {
			key.mapping.Content = slices.Delete(key.mapping.Content, key.index, key.index+mappingPair)
			continue
		}
		key.key().Value = currentDNSKey
		item := *value
		*value = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle, Content: []*yaml.Node{&item}}
	}
	var out bytes.Buffer
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(encodeIndent)
	if err := encoder.Encode(root); err != nil {
		return nil, false, err
	}
	if err := encoder.Close(); err != nil {
		return nil, false, err
	}
	return out.Bytes(), true, nil
}

// lineIndex holds the byte offset each line starts at, breaking lines where the
// YAML scanner does: LF, CR, CRLF, NEL, LS and PS.
type lineIndex struct{ starts []int }

func indexLines(source []byte) lineIndex {
	starts := []int{0}
	for offset := 0; offset < len(source); {
		r, size := utf8.DecodeRune(source[offset:])
		offset += size
		if r == '\r' && offset < len(source) && source[offset] == '\n' {
			offset++
		}
		if isBreak(r) {
			starts = append(starts, offset)
		}
	}
	return lineIndex{starts: starts}
}

func isBreak(r rune) bool {
	return r == '\n' || r == '\r' || r == '\u0085' || r == '\u2028' || r == '\u2029'
}

// offset converts a 1-based line and rune column to a byte offset.
func (l lineIndex) offset(source []byte, line, column int) (int, bool) {
	if line < 1 || line > len(l.starts) || column < 1 {
		return 0, false
	}
	offset := l.starts[line-1]
	for range column - 1 {
		if offset >= len(source) {
			return 0, false
		}
		r, size := utf8.DecodeRune(source[offset:])
		if isBreak(r) {
			return 0, false
		}
		offset += size
	}
	return offset, offset <= len(source)
}

// lineEnd is the byte offset of the line break ending line, or the end of the
// source.
func (l lineIndex) lineEnd(source []byte, line int) int {
	for offset := l.starts[line-1]; offset < len(source); {
		r, size := utf8.DecodeRune(source[offset:])
		if isBreak(r) {
			return offset
		}
		offset += size
	}
	return len(source)
}

// walkMappings calls visit for every key and value of every mapping below node.
func walkMappings(node *yaml.Node, visit func(key string, value *yaml.Node)) {
	if node.Kind == yaml.MappingNode {
		for index := 0; index+1 < len(node.Content); index += 2 {
			visit(node.Content[index].Value, node.Content[index+1])
		}
	}
	for _, child := range node.Content {
		walkMappings(child, visit)
	}
}

// scalarWidth is the source width of the scalar text starts with: a quoted
// scalar runs to its closing quote, a plain one to a comment, a flow
// delimiter or the end of the line.
func scalarWidth(text []byte) int {
	if len(text) > 0 && (text[0] == '"' || text[0] == '\'') {
		quote := text[0]
		for index := 1; index < len(text); index++ {
			if text[index] == '\\' && quote == '"' {
				index++
				continue
			}
			if text[index] == quote {
				return index + 1
			}
		}
		return len(text)
	}
	end := len(text)
	if comment := bytes.Index(text, []byte(" #")); comment >= 0 {
		end = comment
	}
	if flow := bytes.IndexAny(text[:end], ",}]"); flow >= 0 {
		end = flow
	}
	return len(bytes.TrimRight(text[:end], " \t"))
}

// emptyScalarWidth is the width of an empty or null scalar at the start of
// text: "", ”, ~ or null, or nothing at all.
func emptyScalarWidth(text []byte) int {
	for _, empty := range []string{`""`, "''", "~", "null", "Null", "NULL"} {
		if bytes.HasPrefix(text, []byte(empty)) {
			return len(empty)
		}
	}
	return 0
}
