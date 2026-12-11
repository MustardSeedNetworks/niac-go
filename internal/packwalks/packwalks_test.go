package packwalks_test

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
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
		{"comment", "# Device: password=not-a-value"},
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
			assertHeader(t, content)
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

// headerRe is the whole header a pack walk may carry: its provenance, then
// the device it was recorded from. Anything else in a comment (where it was
// obtained, whose terms it came under) does not belong in a shipped walk.
var (
	headerRe  = regexp.MustCompile(`\A# Source: captured\n# Device: [^\n#]+, sanitized capture\n`)
	foreignRe = regexp.MustCompile(
		`(?i)copyright|licen[cs]e|redistribut|rights reserved|warrant|https?://`,
	)
)

func assertHeader(t *testing.T, content []byte) {
	t.Helper()
	header := headerRe.Find(content)
	if header == nil {
		t.Fatalf("walk does not open with the pack walk header:\n%s", firstLines(content, 3))
	}
	if match := foreignRe.Find(header); match != nil {
		t.Errorf("header names %q", match)
	}
	for line := range strings.Lines(string(content[len(header):])) {
		if strings.HasPrefix(line, "#") {
			t.Fatalf("comment past the header: %q", line)
		}
	}
}

func firstLines(content []byte, n int) string {
	lines := strings.SplitAfterN(string(content), "\n", n+1)
	return strings.Join(lines[:min(n, len(lines))], "")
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

// Install leaves a library holding exactly the shipped walks: it fills in
// what is missing, replaces a copy an earlier release prepared differently or
// an operator edited, replaces a link in a walk's place without writing
// through it, and leaves every other file alone.
func TestInstallLeavesTheShippedWalks(t *testing.T) {
	names := packwalks.Names()
	stale := []byte("# Source: captured\n# Recording: an earlier release\n.1.3.6.1.4.1.9999.1.0 = STRING: \"old\"\n")
	tests := []struct {
		name    string
		prepare func(t *testing.T, dir, outside string)
	}{
		{"empty library", func(*testing.T, string, string) {}},
		{"stale copy", func(t *testing.T, dir, _ string) {
			writeFile(t, filepath.Join(dir, names[0]), stale)
		}},
		{"link in a walk's place", func(t *testing.T, dir, outside string) {
			writeFile(t, outside, stale)
			if err := os.Symlink(outside, filepath.Join(dir, names[0])); err != nil {
				t.Skipf("symlink: %v", err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			outside := filepath.Join(t.TempDir(), "target.walk")
			operator := filepath.Join(dir, "site-core.walk")
			writeFile(t, operator, stale)
			tt.prepare(t, dir, outside)

			for range 2 {
				if err := packwalks.Install(dir); err != nil {
					t.Fatalf("Install: %v", err)
				}
			}

			assertInstalled(t, dir, names)
			for _, untouched := range []string{operator, outside} {
				if got, err := os.ReadFile(untouched); err == nil && !bytes.Equal(got, stale) {
					t.Errorf("%s was rewritten", untouched)
				}
			}
		})
	}
}

// assertInstalled fails unless dir holds every named walk as a regular file
// with the shipped content.
func assertInstalled(t *testing.T, dir string, names []string) {
	t.Helper()
	for _, name := range names {
		info, err := os.Lstat(filepath.Join(dir, name))
		if err != nil || !info.Mode().IsRegular() {
			t.Fatalf("%s is not an installed file: %v", name, err)
		}
		got, _ := os.ReadFile(filepath.Join(dir, name))
		want, _ := packwalks.Content(name)
		if !bytes.Equal(got, want) {
			t.Errorf("%s holds %d bytes, want the shipped %d", name, len(got), len(want))
		}
	}
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
