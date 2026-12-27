// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package fulldisktest

import (
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"testing"
)

// room is how many bytes of a file still fit on the full disk.
const room = 4

// childVar names the test a child process was started for.
const childVar = "NIAC_TEST_FULL_DISK"

// Run runs test, handing it a function that calls another with the disk full:
// the first bytes of each write land and the rest fail.
//
// The limit is the whole process's, and the go command's own test log would
// run into it, so the test runs again in a process of its own.
func Run(t *testing.T, test func(full func(func()))) {
	t.Helper()
	if os.Getenv(childVar) == t.Name() {
		test(func(fn func()) { whileFull(t, fn) })
		return
	}

	parts := strings.Split(t.Name(), "/")
	for i, part := range parts {
		parts[i] = "^" + regexp.QuoteMeta(part) + "$"
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.CommandContext(t.Context(), executable)
	child.Args = append(child.Args, "-test.run="+strings.Join(parts, "/"))
	child.Env = append(os.Environ(), childVar+"="+t.Name())
	if output, runErr := child.CombinedOutput(); runErr != nil {
		t.Fatalf("with a full disk: %v\n%s", runErr, output)
	}
}

func whileFull(t *testing.T, fn func()) {
	t.Helper()
	// Without this the kernel's signal for the refused write ends the process.
	signal.Ignore(syscall.SIGXFSZ)
	defer signal.Reset(syscall.SIGXFSZ)

	var before syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &before); err != nil {
		t.Fatalf("read the file size limit: %v", err)
	}
	limited := before
	limited.Cur = room
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limited); err != nil {
		t.Fatalf("lower the file size limit: %v", err)
	}
	defer func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &before); err != nil {
			t.Fatalf("restore the file size limit: %v", err)
		}
	}()
	fn()
}
