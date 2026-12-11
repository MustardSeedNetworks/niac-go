package packwalks_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/packwalks"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/sanitize"
)

func TestFindingsReportsWhatMustNotShip(t *testing.T) {
	tests := []struct {
		name string
		line string
		want string
	}{
		{
			"usm user", `.1.3.6.1.6.3.15.1.2.2.1.2.5.128.0.0.9.3.5.97.100.109.105.110 = STRING: "admin"`,
			"cut subtree 1.3.6.1.6.3",
		},
		{"community", `.1.3.6.1.6.3.18.1.1.1.2.6.112.117.98 = STRING: "s3cr3t"`, "cut subtree 1.3.6.1.6.3"},
		{"captured sysName", `.1.3.6.1.2.1.1.5.0 = STRING: "core.customer.example"`, "cut subtree 1.3.6.1.2.1.1"},
		{
			"process arguments",
			`.1.3.6.1.2.1.25.4.2.1.5.812 = STRING: "--user ops"`,
			"cut subtree 1.3.6.1.2.1.25.4.2.1.5",
		},
		{"captured neighbour", `.1.0.8802.1.1.2.1.4.1.1.9.0.5.1 = STRING: "dist-sw-2"`, "cut subtree 1.0.8802.1.1.2"},
		{"private key", `.1.3.6.1.4.1.9999.1.0 = STRING: "-----BEGIN RSA PRIVATE KEY-----"`, "key material"},
		{"password assignment", `.1.3.6.1.4.1.9999.2.0 = STRING: "ftp password=hunter2"`, "key material"},
		{"public address", `.1.3.6.1.4.1.9999.3.0 = IpAddress: 8.8.4.4`, "public address 8.8.4.4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			findings := packwalks.Findings([]byte(tt.line + "\n"))
			if len(findings) != 1 || !strings.Contains(findings[0].Reason, tt.want) {
				t.Fatalf("Findings(%q) = %v, want one finding containing %q", tt.line, findings, tt.want)
			}
		})
	}
}

func TestFindingsPassesWhatMayShip(t *testing.T) {
	tests := []struct {
		name string
		line string
	}{
		{"comment", "# Recording: password=not-a-value"},
		{"vendor counter", `.1.3.6.1.4.1.25461.2.1.2.3.1.0 = Gauge32: 412`},
		{"sanitized address", `.1.3.6.1.4.1.9999.3.0 = IpAddress: 10.71.4.2`},
		{"documentation address", `.1.3.6.1.4.1.9999.3.0 = IpAddress: 192.0.2.10`},
		{"mask", `.1.3.6.1.4.1.9999.3.1 = IpAddress: 255.255.255.0`},
		{"prose mentioning a password", `.1.3.6.1.4.1.9999.4.0 = STRING: "password policy enabled"`},
		{"system group sibling", `.1.3.6.1.2.1.10000.1.0 = INTEGER: 1`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if findings := packwalks.Findings([]byte(tt.line + "\n")); len(findings) != 0 {
				t.Fatalf("Findings(%q) = %v, want none", tt.line, findings)
			}
		})
	}
}

// Every walk the binary ships passes both gates and still answers as a walk.
// If one ever fails, the walk is the bug: regenerate it with cmd/niac-packwalk.
func TestShippedPackWalksAreSafeToShip(t *testing.T) {
	names := packwalks.Names()
	if len(names) == 0 {
		t.Fatal("no pack walks shipped; this test would pass by checking nothing")
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			content, err := packwalks.Content(name)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(content, []byte("# Source: captured\n# Recording: ")) {
				t.Error("walk does not open with its provenance header")
			}
			if findings := sanitize.Check(content); len(findings) > 0 {
				t.Errorf("%d sanitize finding(s), first: %s", len(findings), findings[0])
			}
			if findings := packwalks.Findings(content); len(findings) > 0 {
				t.Errorf("%d pack walk finding(s), first: %s", len(findings), findings[0])
			}
			entries, err := snmp.ParseWalkContent(content)
			if err != nil || len(entries) == 0 {
				t.Errorf("parse: %d entries, err %v", len(entries), err)
			}
		})
	}
}

func TestHasNamesOnlyAShippedWalk(t *testing.T) {
	shipped := packwalks.Names()[0]
	tests := []struct {
		name string
		walk string
		want bool
	}{
		{"shipped", shipped, true},
		{"unknown", "pack-nothing.walk", false},
		{"with a directory", "walks/" + shipped, false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := packwalks.Has(tt.walk); got != tt.want {
				t.Errorf("Has(%q) = %v, want %v", tt.walk, got, tt.want)
			}
		})
	}
}

// Install fills in what is missing and never touches a file that is there: a
// library upgraded from a release without pack walks gains them, and an
// operator's own file of the same name survives.
func TestInstallWritesOnlyMissingWalks(t *testing.T) {
	names := packwalks.Names()
	kept := names[0]
	dir := t.TempDir()
	operatorCopy := []byte(".1.3.6.1.4.1.9999.1.0 = STRING: \"mine\"\n")
	if err := os.WriteFile(filepath.Join(dir, kept), operatorCopy, 0o600); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := packwalks.Install(dir); err != nil {
			t.Fatalf("Install: %v", err)
		}
	}

	for _, name := range names {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("%s not installed: %v", name, err)
		}
		want, _ := packwalks.Content(name)
		if name == kept {
			want = operatorCopy
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s holds %d bytes, want %d", name, len(got), len(want))
		}
	}
}
