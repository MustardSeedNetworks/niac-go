package schemamigrate_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/schemamigrate"
)

func TestYAMLRewritesTheSingleDNSServer(t *testing.T) {
	tests := []struct{ name, before, after string }{
		{
			"block, quoted, commented",
			"devices:\n  - name: r1\n    dhcp:\n      router: 10.0.0.1\n      domain_name_server: \"10.0.0.10\" # site resolver\n",
			"devices:\n  - name: r1\n    dhcp:\n      router: 10.0.0.1\n      domain_name_servers: [\"10.0.0.10\"] # site resolver\n",
		},
		{
			"block, plain",
			"dhcp:\n  domain_name_server: 10.0.0.10\n",
			"dhcp:\n  domain_name_servers: [10.0.0.10]\n",
		},
		{
			"flow mapping",
			"dhcp: {router: 10.0.0.1, domain_name_server: 10.0.0.10}\n",
			"dhcp: {router: 10.0.0.1, domain_name_servers: [10.0.0.10]}\n",
		},
		{
			"empty value offered no resolver",
			"dhcp:\n  router: 10.0.0.1\n  domain_name_server: \"\"\n  pool_start: 10.0.0.100\n",
			"dhcp:\n  router: 10.0.0.1\n  pool_start: 10.0.0.100\n",
		},
		{
			"the key outside a dhcp block is not this schema's",
			"notes:\n  domain_name_server: kept\n",
			"notes:\n  domain_name_server: kept\n",
		},
		{
			"already current",
			"dhcp:\n  domain_name_servers: [10.0.0.10, 10.0.0.11]\n",
			"dhcp:\n  domain_name_servers: [10.0.0.10, 10.0.0.11]\n",
		},
		{"not YAML at all", "dhcp: [unclosed\n", "dhcp: [unclosed\n"},
		{
			"CRLF line endings",
			"devices:\r\n  - dhcp:\r\n      domain_name_server: 10.0.0.10\r\n      router: 10.0.0.1\r\n",
			"devices:\r\n  - dhcp:\r\n      domain_name_servers: [10.0.0.10]\r\n      router: 10.0.0.1\r\n",
		},
		{
			"CR-only line endings",
			"dhcp:\r  router: 10.0.0.1\r  domain_name_server: 10.0.0.10\r",
			"dhcp:\r  router: 10.0.0.1\r  domain_name_servers: [10.0.0.10]\r",
		},
		{
			"multibyte text before the key on its line",
			"dhcp: {domain_search: [\"\u00e9cole.example\"], domain_name_server: 10.0.0.10}\n",
			"dhcp: {domain_search: [\"\u00e9cole.example\"], domain_name_servers: [10.0.0.10]}\n",
		},
		{
			"truncated mid-value",
			"dhcp:\n  domain_name_server: 10.0.0.",
			"dhcp:\n  domain_name_servers: [10.0.0.]",
		},
		{
			"empty flow value with a following key",
			"dhcp: {domain_name_server: '', router: 10.0.0.1}\n",
			"dhcp: {router: 10.0.0.1}\n",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, applied, err := schemamigrate.YAML([]byte(test.before))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != test.after {
				t.Fatalf("migrated:\n%s\nwant:\n%s", got, test.after)
			}
			if changed := test.before != test.after; changed != slices.Contains(applied, "dhcp-domain-name-servers") {
				t.Fatalf("applied = %v for a change of %v", applied, changed)
			}
			again, reapplied, err := schemamigrate.YAML(got)
			if err != nil || string(again) != string(got) || len(reapplied) != 0 {
				t.Fatalf("second run changed the file: %v %v", reapplied, err)
			}
		})
	}
}

func TestTreeMigratesAndBacksUpOnlyWhatChanged(t *testing.T) {
	root, backups := t.TempDir(), t.TempDir()
	old := "devices:\n  - name: r1\n    type: router\n    mac: \"02:00:00:00:00:01\"\n    ips: [10.0.0.1]\n" +
		"    dhcp:\n      router: 10.0.0.1\n      domain_name_server: 10.0.0.10\n"
	stale := filepath.Join(root, "networks", "clinic.yaml")
	current := filepath.Join(root, "networks", "current.yaml")
	for path, data := range map[string]string{stale: old, current: "devices: []\n"} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o640); err != nil {
			t.Fatal(err)
		}
	}

	result, err := schemamigrate.Tree(root, backups)
	if err != nil || !slices.Equal(result.Migrated, []string{stale}) || len(result.Failed) != 0 {
		t.Fatalf("migrated %+v, %v; want only %s", result, err, stale)
	}
	data, _ := os.ReadFile(stale)
	if _, loadErr := config.LoadYAMLBytes(data); loadErr != nil {
		t.Fatalf("migrated file does not load: %v\n%s", loadErr, data)
	}
	if info, _ := os.Stat(stale); info.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v, want the original 0640", info.Mode().Perm())
	}
	volume := filepath.VolumeName(stale)
	backup, err := os.ReadFile(filepath.Join(backups, strings.TrimSuffix(volume, ":"), stale[len(volume):]))
	if err != nil || string(backup) != old {
		t.Fatalf("backup = %q, %v; want the original", backup, err)
	}
	if again, _ := schemamigrate.Tree(root, backups); len(again.Migrated) != 0 {
		t.Fatalf("second run migrated %v", again.Migrated)
	}
}

// A file the migration cannot rewrite is reported and left as it was, and the
// walk goes on to the next file.
func TestTreeKeepsWalkingPastAFileItCannotMigrate(t *testing.T) {
	root, backups := t.TempDir(), t.TempDir()
	broken := filepath.Join(root, "a-broken.yaml")
	stale := filepath.Join(root, "b-stale.yaml")
	brokenText := "dhcp:\n  domain_name_server:\n    nested: map\n"
	for path, data := range map[string]string{broken: brokenText, stale: "dhcp:\n  domain_name_server: 10.0.0.10\n"} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	result, err := schemamigrate.Tree(root, backups)
	if err != nil || result.Failed[broken] == nil || !slices.Equal(result.Migrated, []string{stale}) {
		t.Fatalf("result = %+v, %v; want %s failed and %s migrated", result, err, broken, stale)
	}
	if data, _ := os.ReadFile(broken); string(data) != brokenText {
		t.Fatalf("the failed file changed:\n%s", data)
	}
}

// No input may panic the migration: it runs at daemon start, and a panic
// there is the outage the migration exists to prevent.
func FuzzYAML(f *testing.F) {
	for _, seed := range []string{
		"dhcp:\n  domain_name_server: 10.0.0.10\n",
		"dhcp:\r\n  domain_name_server: \"10.0.0.10\" # c\r\n",
		"dhcp:\r  domain_name_server: 10.0.0.10\r",
		"dhcp: {a: \"\u00e9\u2028\", domain_name_server: ~}\n",
		"\ufeffdhcp:\n\tdomain_name_server: 1\n",
		"dhcp:\n  domain_name_server: |\n    10.0.0.10\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, source []byte) {
		migrated, applied, err := schemamigrate.YAML(source)
		if err != nil || len(applied) == 0 {
			return
		}
		if again, reapplied, againErr := schemamigrate.YAML(migrated); againErr != nil || len(reapplied) != 0 {
			t.Fatalf("migrated output is not stable: %q -> %q (%v, %v)", migrated, again, reapplied, againErr)
		}
	})
}
