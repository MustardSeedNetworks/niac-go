package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/securedirtest"
)

// commandEnv makes the test binary run its arguments as the niac command, in a
// process of its own, since a command that root runs gives root up for good.
const commandEnv = "NIAC_TEST_RUN_COMMAND"

func TestMain(m *testing.M) {
	if os.Getenv(commandEnv) != "" {
		main()
		return
	}
	os.Exit(runIsolated(m))
}

// runIsolated runs the package's tests against a content library of their
// own: a command that opens the default library would otherwise write to the
// developer's real one.
func runIsolated(m *testing.M) int {
	root, err := os.MkdirTemp("", "niac-cli-library-")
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
