package daemon

import (
	"fmt"
	"os"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/securedirtest"
)

func TestMain(m *testing.M) {
	os.Exit(runIsolated(m))
}

// runIsolated runs the package's tests against a content library of their
// own: a daemon started with no library root opens the default one, which on
// a developer's machine is their real library.
func runIsolated(m *testing.M) int {
	root, err := os.MkdirTemp("", "niac-daemon-library-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "create test library root:", err)
		return 1
	}
	defer os.RemoveAll(root)
	if err = os.Setenv("NIAC_LIBRARY_ROOT", root); err != nil {
		fmt.Fprintln(os.Stderr, "isolate test library root:", err)
		return 1
	}
	return securedirtest.RunAdminOnly(m)
}
