package library_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/fulldisktest"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

// assertOnlyFiles fails when a failed write left its scratch file behind.
func assertOnlyFiles(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "router") {
			got = append(got, entry.Name())
		}
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("files in %s = %v, want %v", dir, got, want)
	}
}

// TestFailedSaveKeepsTheOldFile covers #3670: a save emptied the old file
// before writing the new one, so a full disk lost both.
func TestFailedSaveKeepsTheOldFile(t *testing.T) {
	const saved, replacement = "devices: [] # saved\n", "devices: [] # a longer replacement\n"
	tests := []struct {
		name, file string
		save       func(*library.Library, string) error
	}{
		{"network", "networks/router.yaml", func(lib *library.Library, content string) error {
			return lib.WriteNetwork("router", content)
		}},
		{"walk", "walks/router.walk", func(lib *library.Library, content string) error {
			return lib.WriteFile(library.KindWalks, "router.walk", []byte(content))
		}},
		{"walk in a folder", "walks/cisco/router.walk", func(lib *library.Library, content string) error {
			return lib.WriteFile(library.KindWalks, "cisco/router.walk", []byte(content))
		}},
		{"capture", "pcaps/router.pcap", func(lib *library.Library, content string) error {
			return lib.WriteFile(library.KindPcaps, "router.pcap", []byte(content))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fulldisktest.Run(t, func(full func(func())) {
				lib := openTempLibrary(t)
				path := filepath.Join(lib.Root(), filepath.FromSlash(tt.file))
				if err := tt.save(lib, saved); err != nil {
					t.Fatal(err)
				}

				var err error
				full(func() { err = tt.save(lib, replacement) })
				if err == nil {
					t.Fatal("the save reported success on a full disk")
				}
				assertFileContent(t, path, saved)
				assertOnlyFiles(t, filepath.Dir(path), filepath.Base(path))

				if err = tt.save(lib, replacement); err != nil {
					t.Fatalf("save once there is room: %v", err)
				}
				assertFileContent(t, path, replacement)
			})
		})
	}
}

func TestFailedPreserveLeavesNoPartialOriginal(t *testing.T) {
	fulldisktest.Run(t, func(full func(func())) {
		lib := openTempLibrary(t)
		const pristine = "a pristine walk\n"
		if err := lib.WriteFile(library.KindWalks, "router.walk", []byte(pristine)); err != nil {
			t.Fatal(err)
		}
		walks := lib.SubDir(library.KindWalks)

		var err error
		full(func() { err = lib.PreserveOriginal(library.KindWalks, "router.walk") })
		if err == nil {
			t.Fatal("the preserve reported success on a full disk")
		}
		assertOnlyFiles(t, walks, "router.walk")

		if err = lib.PreserveOriginal(library.KindWalks, "router.walk"); err != nil {
			t.Fatal(err)
		}
		assertFileContent(t, filepath.Join(walks, "router.walk.orig"), pristine)
	})
}

func TestFailedRevertKeepsBothFiles(t *testing.T) {
	fulldisktest.Run(t, func(full func(func())) {
		lib := openTempLibrary(t)
		walks := lib.SubDir(library.KindWalks)
		for _, content := range []string{"a pristine walk\n", "an edited walk\n"} {
			if err := lib.PreserveOriginal(library.KindWalks, "router.walk"); err != nil {
				t.Fatal(err)
			}
			if err := lib.WriteFile(library.KindWalks, "router.walk", []byte(content)); err != nil {
				t.Fatal(err)
			}
		}

		var err error
		full(func() { err = lib.RevertToOriginal(library.KindWalks, "router.walk") })
		if err == nil {
			t.Fatal("the revert reported success on a full disk")
		}
		assertFileContent(t, filepath.Join(walks, "router.walk"), "an edited walk\n")
		assertFileContent(t, filepath.Join(walks, "router.walk.orig"), "a pristine walk\n")
	})
}
