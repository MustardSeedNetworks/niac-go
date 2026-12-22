package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

func runConfigDiff(args []string) error {
	documents := make([]map[string]any, len(args))
	for i, file := range args {
		document, err := diffDocument(file)
		if err != nil {
			return err
		}
		documents[i] = document
	}

	differences := diffScenarios(documents[0], documents[1])
	if len(differences) == 0 {
		differences = []string{"No differences found"}
	}
	_, err := io.WriteString(os.Stdout, strings.Join(differences, "\n")+"\n")

	return err
}

// diffDocument is a file as the loader understood it, in the form NIAC saves:
// that has every authored field, and none of the ways to spell the same thing.
func diffDocument(file string) (map[string]any, error) {
	absolute, err := filepath.Abs(file)
	if err != nil {
		return nil, fmt.Errorf("resolving %s: %w", file, err)
	}
	cfg, err := config.Load(absolute)
	if err != nil {
		return nil, fmt.Errorf("loading %s: %w", file, err)
	}

	return scenarioDocument(cfg, filepath.Dir(absolute))
}

func scenarioDocument(cfg *config.Config, dir string) (map[string]any, error) {
	data, err := config.MarshalConfigYAMLIn(cfg, dir)
	if err != nil {
		return nil, fmt.Errorf("rendering the configuration: %w", err)
	}
	var document map[string]any
	if err = yaml.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("reading the rendered configuration: %w", err)
	}

	return document, nil
}

// diffScenarios lists what differs, one line each: "-" for what only the first
// document has, "+" for what only the second has, "~" for a changed value.
func diffScenarios(first, second map[string]any) []string {
	var d scenarioDiff
	d.mappings("", first, second)

	return d.lines
}

type scenarioDiff struct {
	lines []string
}

func (d *scenarioDiff) mappings(path string, first, second map[string]any) {
	keys := make([]string, 0, len(first)+len(second))
	for key := range first {
		keys = append(keys, key)
	}
	for key := range second {
		if _, both := first[key]; !both {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)

	for _, key := range keys {
		at := strings.TrimPrefix(path+"."+key, ".")
		before, inFirst := first[key]
		after, inSecond := second[key]
		switch {
		case !inSecond:
			d.oneSided("-", at, before)
		case !inFirst:
			d.oneSided("+", at, after)
		default:
			d.values(at, before, after)
		}
	}
}

func (d *scenarioDiff) values(path string, before, after any) {
	if reflect.DeepEqual(before, after) {
		return
	}
	firstMap, firstIsMap := before.(map[string]any)
	secondMap, secondIsMap := after.(map[string]any)
	if firstIsMap && secondIsMap {
		d.mappings(path, firstMap, secondMap)
		return
	}
	firstList, firstNamed := namedEntries(before)
	secondList, secondNamed := namedEntries(after)
	if firstNamed && secondNamed {
		d.entries(path, firstList, secondList)
		return
	}
	if isSecret(path) {
		d.lines = append(d.lines, "~ "+path+": changed (value not shown)")
		return
	}
	d.lines = append(d.lines, fmt.Sprintf("~ %s: %v -> %v", path, before, after))
}

// entries compares two lists of mappings, pairing entries by name.
func (d *scenarioDiff) entries(path string, first, second []namedEntry) {
	reported := len(d.lines)
	for _, entry := range first {
		at := path + "[" + entry.name + "]"
		if match := slices.IndexFunc(second, entry.sameName); match >= 0 {
			d.mappings(at, entry.fields, second[match].fields)
			continue
		}
		d.lines = append(d.lines, "- "+at)
	}
	for _, entry := range second {
		if !slices.ContainsFunc(first, entry.sameName) {
			d.lines = append(d.lines, "+ "+path+"["+entry.name+"]")
		}
	}
	if len(d.lines) == reported {
		d.lines = append(d.lines, "~ "+path+": the same entries in another order")
	}
}

// oneSided reports a value only one document has. A list or a mapping is named
// without its content.
func (d *scenarioDiff) oneSided(sign, path string, value any) {
	if entries, named := namedEntries(value); named && len(entries) > 0 {
		for _, entry := range entries {
			d.lines = append(d.lines, sign+" "+path+"["+entry.name+"]")
		}
		return
	}
	line := sign + " " + path
	if _, isMap := value.(map[string]any); !isMap && !isSecret(path) {
		line += fmt.Sprintf(": %v", value)
	}
	d.lines = append(d.lines, line)
}

type namedEntry struct {
	name   string
	fields map[string]any
}

func (e namedEntry) sameName(other namedEntry) bool { return e.name == other.name }

// namedEntries reads a list of mappings. An entry goes by its name, a segment
// by its tag, and one with neither, or repeating a name, by its position.
// An empty list is one of no entries.
func namedEntries(value any) ([]namedEntry, bool) {
	list, isList := value.([]any)
	if !isList {
		return nil, false
	}
	entries := make([]namedEntry, 0, len(list))
	for i, item := range list {
		fields, isMap := item.(map[string]any)
		if !isMap {
			return nil, false
		}
		entry := namedEntry{name: strconv.Itoa(i), fields: fields}
		for _, key := range []string{"name", "tag"} {
			if name, stated := fields[key]; stated {
				entry.name = fmt.Sprint(name)
				break
			}
		}
		if slices.ContainsFunc(entries, entry.sameName) {
			entry.name = fmt.Sprintf("%s #%d", entry.name, i)
		}
		entries = append(entries, entry)
	}

	return entries, true
}

// isSecret reports whether a field holds a credential, whose value does not
// belong in a terminal log or a ticket.
func isSecret(path string) bool {
	field := path[strings.LastIndex(path, ".")+1:]

	return strings.Contains(field, "community") || strings.Contains(field, "password") ||
		strings.Contains(field, "secret")
}
