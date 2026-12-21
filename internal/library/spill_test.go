package library_test

import (
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

// A session's staged configuration lives in networks/ on an installed daemon
// but is never one of the operator's networks: valid, invalid or old-format,
// the list leaves it out (#3615).
func TestListNetworksLeavesOutSessionSpills(t *testing.T) {
	root := seedUpgradedLibrary(t)
	networks := filepath.Join(root, "networks")
	writeFile(t, filepath.Join(networks, "_running.hospital.0123456789abcdef0123456789abcdef.inline.yaml"), sampleYAML)
	writeFile(t, filepath.Join(networks, "_running.lab-01.inline.yaml"), staleSchemaNetwork)
	writeFile(t, filepath.Join(networks, "_running-notes.yaml"), sampleYAML)
	lib, err := library.Open(root)
	if err != nil {
		t.Fatal(err)
	}

	entries, err := lib.ListNetworks()
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, entry := range entries {
		listed[entry.Name] = true
	}
	for _, spill := range []string{
		"_running.hospital.0123456789abcdef0123456789abcdef.inline",
		"_running.lab-01.inline",
	} {
		if listed[spill] {
			t.Errorf("%s is listed as a network", spill)
		}
	}
	if !listed["my-lab"] || !listed["_running-notes"] {
		t.Errorf("an operator's own network is missing: %v", listed)
	}
}

func TestIsSessionSpill(t *testing.T) {
	for name, want := range map[string]bool{
		"_running.default.0123456789abcdef0123456789abcdef.inline.yaml": true,
		"_running.lab-01.inline.yaml":                                   true,
		"_running-notes.yaml":                                           false,
		"running.lab-01.inline.yaml":                                    false,
		"_running.lab-01.yaml":                                          false,
	} {
		if got := library.IsSessionSpill(name); got != want {
			t.Errorf("IsSessionSpill(%q) = %v, want %v", name, got, want)
		}
	}
}
