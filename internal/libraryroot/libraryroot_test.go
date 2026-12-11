package libraryroot_test

import (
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
