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
	"fmt"
	"slices"
	"strings"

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
func dhcpDomainNameServers(source []byte, root *yaml.Node) ([]byte, bool, error) {
	lines := strings.SplitAfter(string(source), "\n")
	type edit struct{ key, value *yaml.Node }
	var edits []edit
	walkMappings(root, func(key string, value *yaml.Node) {
		if key != "dhcp" || value.Kind != yaml.MappingNode {
			return
		}
		for index := 0; index+1 < len(value.Content); index += 2 {
			if value.Content[index].Value == "domain_name_server" {
				edits = append(edits, edit{value.Content[index], value.Content[index+1]})
			}
		}
	})
	// Bottom-up, so an edit never moves a line a later one still points at.
	for _, found := range slices.Backward(edits) {
		key, value := found.key, found.value
		if value.Kind != yaml.ScalarNode || key.Line != value.Line {
			return nil, false, fmt.Errorf("line %d: domain_name_server is not a single address", key.Line)
		}
		line := lines[key.Line-1]
		start, end := key.Column-1, value.Column-1+scalarWidth(line[value.Column-1:])
		if value.Value == "" || value.Tag == "!!null" {
			lines[key.Line-1] = dropKey(line, start, end)
			continue
		}
		lines[key.Line-1] = line[:start] + "domain_name_servers: [" + line[value.Column-1:end] + "]" + line[end:]
	}
	if len(edits) == 0 {
		return source, false, nil
	}
	return []byte(strings.Join(lines, "")), true, nil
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
func scalarWidth(text string) int {
	if text != "" && (text[0] == '"' || text[0] == '\'') {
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
	end := len(strings.TrimRight(text, "\r\n"))
	if comment := strings.Index(text, " #"); comment >= 0 && comment < end {
		end = comment
	}
	if flow := strings.IndexAny(text, ",}]"); flow >= 0 && flow < end {
		end = flow
	}
	return len(strings.TrimRight(text[:end], " \t"))
}

// dropKey removes one key: value pair, and the whole line when that pair was
// all it held.
func dropKey(line string, start, end int) string {
	if strings.TrimSpace(line[:start]) == "" && strings.TrimSpace(line[end:]) == "" {
		return ""
	}
	rest := strings.TrimLeft(line[end:], " \t")
	rest = strings.TrimPrefix(rest, ",")
	return line[:start] + strings.TrimLeft(rest, " \t")
}
