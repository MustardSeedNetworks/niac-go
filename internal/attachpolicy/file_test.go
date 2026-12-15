// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package attachpolicy_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/ifpolicy"

	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
)

// The trust check, locking and atomic write are foundation's (ifpolicy has
// their tests); these pin niac's grammar through them.

// trustSelf makes the files a test creates count as the operator's.
func trustSelf() ifpolicy.Trust { return ifpolicy.ProcessTrust() }

// writePolicy writes content to a fresh policy file; "" leaves it absent.
func writePolicy(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), attachpolicy.FileName)
	if content == "" {
		return path
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// assertPolicyFile checks path holds want, or does not exist when want is "".
func assertPolicyFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if want == "" {
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("file = %q, %v; want none", data, err)
		}
		return
	}
	if err != nil || string(data) != want {
		t.Fatalf("file = %q (%v), want %q", data, err, want)
	}
}

func TestLoadParsesEntries(t *testing.T) {
	content := "# lab NICs\r\n\r\neth0=access:200\r\n  eth1=direct  \n# eth2=trunk:200\neth3=trunk:200,201\n"
	got, err := attachpolicy.File(writePolicy(t, content), trustSelf()).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := []string{"eth0=access:200", "eth1=direct", "eth3=trunk:200,201"}
	if values := formats(got); !slices.Equal(values, want) {
		t.Fatalf("Load() = %v, want %v", values, want)
	}
}

func TestLoadRejectsBadContent(t *testing.T) {
	tests := []struct {
		name    string
		content string
		match   string
	}{
		{name: "syntax names the line", content: "eth0=direct\nbogus\n", match: "line 2"},
		{name: "bad VLAN", content: "eth0=access:5000\n", match: "between 1 and 4094"},
		{name: "contradiction in the file", content: "eth0=direct\neth0=access:200\n", match: "cannot combine direct"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := attachpolicy.File(writePolicy(t, tt.content), trustSelf()).Load()
			if !errors.Is(err, ifpolicy.ErrMalformed) || !strings.Contains(err.Error(), tt.match) {
				t.Fatalf("Load() = %v, want ErrMalformed containing %q", err, tt.match)
			}
		})
	}
}

func TestDefaultPathIsFixedPerOS(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("NIAC_LIBRARY_ROOT", t.TempDir())
	got := attachpolicy.DefaultPath()
	if !filepath.IsAbs(got) || filepath.Base(got) != attachpolicy.FileName {
		t.Fatalf("DefaultPath() = %q, want an absolute path ending in %s", got, attachpolicy.FileName)
	}
	for _, env := range []string{"HOME", "XDG_DATA_HOME", "NIAC_LIBRARY_ROOT"} {
		if value := os.Getenv(env); strings.HasPrefix(got, value) {
			t.Errorf("DefaultPath() = %q follows %s", got, env)
		}
	}
}

func TestAdd(t *testing.T) {
	tests := []struct {
		name     string
		existing string
		policy   string
		want     ifpolicy.Outcome
		wantErr  error
		wantFile string
	}{
		{name: "creates the file", policy: "en10=direct", want: ifpolicy.Added, wantFile: "en10=direct\n"},
		{
			name: "keeps comments and appends", existing: "# lab\neth0=access:200\n", policy: "eth1=direct",
			want: ifpolicy.Added, wantFile: "# lab\neth0=access:200\neth1=direct\n",
		},
		{
			name: "a held policy changes nothing", existing: "en10=direct\n", policy: "en10=direct",
			want: ifpolicy.Present, wantFile: "en10=direct\n",
		},
		{
			name: "a contradiction is refused whole", existing: "en10=access:200\n", policy: "en10=direct",
			wantErr: ifpolicy.ErrConflict, wantFile: "en10=access:200\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writePolicy(t, tt.existing)
			got, err := attachpolicy.File(path, trustSelf()).Add(mustParse(t, tt.policy)[0])
			if !errors.Is(err, tt.wantErr) || got != tt.want {
				t.Fatalf("Add() = %q, %v; want %q, %v", got, err, tt.want, tt.wantErr)
			}
			assertPolicyFile(t, path, tt.wantFile)
		})
	}
}
