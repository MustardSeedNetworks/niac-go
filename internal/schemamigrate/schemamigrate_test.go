package schemamigrate_test

import (
	"os"
	"path/filepath"
	"slices"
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

	migrated, err := schemamigrate.Tree(root, backups)
	if err != nil || !slices.Equal(migrated, []string{stale}) {
		t.Fatalf("migrated %v, %v; want only %s", migrated, err, stale)
	}
	data, _ := os.ReadFile(stale)
	if _, loadErr := config.LoadYAMLBytes(data); loadErr != nil {
		t.Fatalf("migrated file does not load: %v\n%s", loadErr, data)
	}
	if info, _ := os.Stat(stale); info.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v, want the original 0640", info.Mode().Perm())
	}
	absolute, _ := filepath.Abs(stale)
	backup, err := os.ReadFile(filepath.Join(backups, absolute[len(filepath.VolumeName(absolute)):]))
	if err != nil || string(backup) != old {
		t.Fatalf("backup = %q, %v; want the original", backup, err)
	}
	if again, _ := schemamigrate.Tree(root, backups); len(again) != 0 {
		t.Fatalf("second run migrated %v", again)
	}
}
