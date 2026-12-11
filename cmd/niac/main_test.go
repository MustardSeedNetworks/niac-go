package main

import (
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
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
	return m.Run()
}
