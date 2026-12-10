package schemamigrate

import (
	"strings"
	"testing"
)

// A node position the text does not agree with must not be indexed blindly:
// the edit falls back to re-encoding the tree, and the key is still migrated.
func TestMalformedPositionFallsBackToTheTree(t *testing.T) {
	source := []byte("dhcp:\n  domain_name_server: 10.0.0.10\n")
	for name, move := range map[string]func(line, column *int){
		"line past the end":   func(line, _ *int) { *line = 99 },
		"line zero":           func(line, _ *int) { *line = 0 },
		"column past the end": func(_, column *int) { *column = 500 },
		"column on another key": func(line, column *int) {
			*line, *column = 1, 1
		},
	} {
		t.Run(name, func(t *testing.T) {
			root, _ := parse(source)
			key := root.Content[0].Content[1].Content[0]
			move(&key.Line, &key.Column)
			migrated, changed, err := dhcpDomainNameServers(source, root)
			if err != nil || !changed {
				t.Fatalf("changed = %v, err = %v", changed, err)
			}
			if !strings.Contains(string(migrated), "domain_name_servers:") ||
				strings.Contains(string(migrated), "domain_name_server:") {
				t.Fatalf("not migrated:\n%s", migrated)
			}
		})
	}
}
