package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/sanitize"
)

const mappingTestWalk = `.1.3.6.1.2.1.1.5.0 = STRING: "core-sw-real"
.1.3.6.1.2.1.4.20.1.1.192.168.7.9 = IpAddress: 192.168.7.9
`

// A mapping that cannot be read is the only way back from the walks sanitized
// with it, so the run must stop before it writes anything.
func TestSanitizeStopsOnAMappingItCannotRead(t *testing.T) {
	for name, content := range map[string]string{
		"truncated":         `{"ip_mappings": {"192.168.7.9": "10.0`,
		"empty":             "",
		"another JSON file": `{"name": "ui", "version": "1.0.0"}`,
		"trailing content":  `{"ip_mappings": {}} {"ip_mappings": {}}`,
	} {
		t.Run(name, func(t *testing.T) {
			assertSanitizeLeavesMapping(t, content, func(string) {})
		})
	}
	t.Run("no permission", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("a file mode does not deny this user")
		}
		assertSanitizeLeavesMapping(t, `{"ip_mappings": {}}`, func(mapping string) {
			if err := os.Chmod(mapping, 0); err != nil {
				t.Fatal(err)
			}
		})
	})
}

func assertSanitizeLeavesMapping(t *testing.T, content string, prepare func(mapping string)) {
	t.Helper()
	dir := t.TempDir()
	mapping, walk := filepath.Join(dir, "mapping.json"), filepath.Join(dir, "a.walk")
	writeForTest(t, walk, mappingTestWalk)
	writeForTest(t, mapping, content)
	prepare(mapping)
	before, err := os.Stat(mapping)
	if err != nil {
		t.Fatal(err)
	}

	output := filepath.Join(dir, "out")
	for _, batch := range []bool{false, true} {
		options := &sanitizeOptions{mappingFile: mapping, batch: batch, inputDir: dir, outputDir: output}
		if err = runSanitize([]string{walk, output}, options); err == nil {
			t.Fatalf("batch %t: the run succeeded", batch)
		}
		if _, statErr := os.Stat(output); !errors.Is(statErr, fs.ErrNotExist) {
			t.Errorf("batch %t: output exists: %v", batch, statErr)
		}
		after, statErr := os.Stat(mapping)
		if statErr != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
			t.Errorf("batch %t: the mapping file was replaced or written: %v", batch, statErr)
		}
	}
}

// A first run names a mapping that does not exist yet, and a second one keeps
// the answers of the first.
func TestSanitizeMappingCarriesOver(t *testing.T) {
	dir := t.TempDir()
	mapping, walk := filepath.Join(dir, "mapping.json"), filepath.Join(dir, "a.walk")
	options := &sanitizeOptions{mappingFile: mapping}
	run := func(content, output string) *sanitize.Mapping {
		writeForTest(t, walk, content)
		if err := runSanitize([]string{walk, filepath.Join(dir, output)}, options); err != nil {
			t.Fatalf("%s: %v", output, err)
		}
		saved := sanitize.NewMapping()
		if err := loadMapping(mapping, saved); err != nil {
			t.Fatal(err)
		}
		return saved
	}

	first := run(mappingTestWalk, "one.walk")
	second := run(".1.3.6.1.2.1.1.5.0 = STRING: \"other-real\"\n", "two.walk")
	if len(first.IPMappings) == 0 || len(second.Hostnames) <= len(first.Hostnames) {
		t.Fatalf("mappings: first %v %v, second %v", first.IPMappings, first.Hostnames, second.Hostnames)
	}
	for original, sanitized := range first.IPMappings {
		if second.IPMappings[original] != sanitized {
			t.Errorf("%s was %s and is now %q", original, sanitized, second.IPMappings[original])
		}
	}
}

func writeForTest(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
