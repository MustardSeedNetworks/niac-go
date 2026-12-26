package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/packwalks"
)

func shippedWalkConfig(walk string) []byte {
	return []byte(`
devices:
  - name: walk-backed
    type: firewall
    mac: "00:11:22:33:44:55"
    ips:
      - "192.0.2.1"
    snmp_agent:
      walk_file: '` + walk + `'
`)
}

// A pack names its walk bare and is loaded from wherever it was saved or
// staged, or from no directory at all while it is generated. A shipped walk
// resolves to the library's copy unless the config's own directory has one.
func TestShippedPackWalkResolvesInTheLibrary(t *testing.T) {
	shipped := packwalks.Names()[0]
	tests := []struct {
		name      string
		walk      string
		installed bool
		local     bool
		wantIn    string // "library", "config", or "" for an error
		wantErr   error
	}{
		{"installed in the library", shipped, true, false, "library", nil},
		{"not installed yet", shipped, false, false, "library", nil},
		{"the config directory's copy wins", shipped, true, true, "config", nil},
		{"an unshipped bare name is still missing", "pack-nothing.walk", true, false, "", ErrWalkFileNotFound},
		{"the library copy read back by path", "LIBRARY/" + shipped, true, false, "library", nil},
		{
			"another directory's copy is outside the base",
			"ELSEWHERE/" + shipped,
			true,
			false,
			"",
			ErrPathOutsideBaseDir,
		},
		{
			"a shipped name under a directory is not the shipped walk",
			"walks/" + shipped,
			true,
			false,
			"",
			ErrWalkFileNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			walks := libraryWalks(t, tt.installed)
			configDir := t.TempDir()
			if tt.local {
				writeFile(t, filepath.Join(configDir, tt.walk), "# local\n")
			}

			walk := strings.NewReplacer("LIBRARY", walks, "ELSEWHERE", t.TempDir()).Replace(tt.walk)
			cfg, err := LoadYAMLBytesManaged(shippedWalkConfig(walk), configDir, nil)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			want := filepath.Join(walks, filepath.Base(tt.walk))
			if tt.wantIn == "config" {
				want = filepath.Join(configDir, tt.walk)
			}
			if got := cfg.Devices[0].SNMPConfig.WalkFile; got != want {
				t.Errorf("WalkFile = %q, want %q", got, want)
			}
		})
	}
}

// libraryWalks points the content library at a fresh root and returns its
// walks directory, with the shipped walks installed in it or not.
func libraryWalks(t *testing.T, installed bool) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("NIAC_LIBRARY_ROOT", root)
	walks := filepath.Join(root, "walks")
	if err := os.MkdirAll(walks, 0o755); err != nil {
		t.Fatal(err)
	}
	if installed {
		if err := packwalks.Install(walks); err != nil {
			t.Fatal(err)
		}
	}
	return walks
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The library's copy is held to the same rules as any walk: a symlink planted
// under a shipped name is refused, not followed.
func TestShippedPackWalkRefusesALibrarySymlink(t *testing.T) {
	shipped := packwalks.Names()[0]
	walks := libraryWalks(t, false)
	target := filepath.Join(t.TempDir(), "elsewhere.walk")
	writeFile(t, target, "# elsewhere\n")
	if err := os.Symlink(target, filepath.Join(walks, shipped)); err != nil {
		t.Fatal(err)
	}

	_, err := LoadYAMLBytesManaged(shippedWalkConfig(shipped), t.TempDir(), nil)
	if !errors.Is(err, ErrWalkFileIsSymlink) {
		t.Fatalf("err = %v, want %v", err, ErrWalkFileIsSymlink)
	}
}
