package library_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

// openBenchLibrary is openTempLibrary for a benchmark: a library whose
// networks/ holds a saved copy of every shipped scenario pack, the layout
// that made the list take tens of seconds on an installed daemon.
func openBenchLibrary(b *testing.B) *library.Library {
	b.Helper()
	root := b.TempDir()
	walks := filepath.Join(root, "walks")
	if err := os.MkdirAll(walks, 0o755); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(walks, ".keep"), nil, 0o644); err != nil {
		b.Fatal(err)
	}
	lib, err := library.Open(root)
	if err != nil {
		b.Fatal(err)
	}
	entries, err := lib.ListNetworks()
	if err != nil {
		b.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Source != library.SourceExample || entry.SizeBytes != 0 {
			continue
		}
		if _, dupErr := lib.DuplicateExample(entry.Name, ""); dupErr != nil {
			b.Fatal(dupErr)
		}
	}
	return lib
}

// BenchmarkListNetworksWithPackCopies lists a library holding a copy of every
// pack. "cold" is the first list a freshly opened Library answers, which loads
// every file; "repeat" is every list after it, which is what the Simulation
// page pays on each visit.
func BenchmarkListNetworksWithPackCopies(b *testing.B) {
	lib := openBenchLibrary(b)
	b.Run("cold", func(b *testing.B) {
		for b.Loop() {
			fresh, err := library.Open(lib.Root())
			if err != nil {
				b.Fatal(err)
			}
			if _, err = fresh.ListNetworks(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("repeat", func(b *testing.B) {
		if _, err := lib.ListNetworks(); err != nil {
			b.Fatal(err)
		}
		for b.Loop() {
			if _, err := lib.ListNetworks(); err != nil {
				b.Fatal(err)
			}
		}
	})
}
