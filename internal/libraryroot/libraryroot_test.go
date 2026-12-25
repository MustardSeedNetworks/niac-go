package libraryroot_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
)

func TestDefaultHonoursEnv(t *testing.T) {
	t.Setenv("NIAC_LIBRARY_ROOT", "/tmp/custom-niac-library-root")
	if got := libraryroot.Default(); got != "/tmp/custom-niac-library-root" {
		t.Errorf("Default = %q, want /tmp/custom-niac-library-root", got)
	}
}

func TestWalksIsUnderTheRoot(t *testing.T) {
	if got, want := libraryroot.Walks("/srv/lib"), filepath.Join("/srv/lib", "walks"); got != want {
		t.Errorf("Walks = %q, want %q", got, want)
	}
}

// However the library is written, its data directory is the one it is in, never
// the library itself.
func TestDataOfIsTheLibrarysParent(t *testing.T) {
	parent := t.TempDir()
	library := filepath.Join(parent, "library")
	if err := os.Mkdir(library, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(library)
	// macOS reaches its temporary directory through a link.
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for root, want := range map[string]string{
		library:                              parent,
		library + string(filepath.Separator): parent,
		filepath.Join(parent, "x", "..", "library") + "/.": parent,
		".":  filepath.Dir(here),
		"..": filepath.Dir(filepath.Dir(here)),
	} {
		if got := libraryroot.DataOf(root); got != want {
			t.Errorf("DataOf(%q) = %q, want %q", root, got, want)
		}
		t.Setenv("NIAC_LIBRARY_ROOT", root)
		if got := libraryroot.Data(); got != want {
			t.Errorf("Data() with NIAC_LIBRARY_ROOT=%q = %q, want %q", root, got, want)
		}
	}
}
