// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package updatepolicy

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func openTestRoot(t *testing.T) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

// The power goes right after the other release's tokens are written. They must not be
// where NIAC reads them.
func TestACutWhileAFileIsKeptLeavesNoTokens(t *testing.T) {
	from, to := openTestRoot(t), openTestRoot(t)
	if err := from.WriteFile("tokens.json", []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var beside asides
	beside.created = func(name string) {
		if data, err := to.ReadFile(name); err != nil || string(data) != "{" {
			t.Errorf("%s = %q, %v", name, data, err)
		}
		panic("power cut")
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("nothing was written")
			}
		}()
		beside.copy(from, to, "tokens.json")
	}()
	if _, err := to.Lstat("tokens.json"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the token file is there after the cut (%v)", err)
	}
}

// The service can put something at a name that was free a moment ago. Root does not
// write into it.
func TestAFileIsOnlyWrittenWhereNothingIs(t *testing.T) {
	from, to := openTestRoot(t), openTestRoot(t)
	if err := errors.Join(
		from.WriteFile("tokens.json", []byte("{"), 0o600), to.WriteFile("other", []byte("kept"), 0o600),
		to.Symlink("other", "free"),
	); err != nil {
		t.Fatal(err)
	}
	if err := create(from, "tokens.json", to, "free", []byte("x")); !errors.Is(err, fs.ErrExist) {
		t.Errorf("create = %v, want %v", err, fs.ErrExist)
	}
	if name, err := createBeside(from, "tokens.json", to, "free", []byte("x")); err != nil || name != "free-2" {
		t.Errorf("createBeside = %q, %v; want the next name", name, err)
	}
	if data, err := to.ReadFile("other"); err != nil || string(data) != "kept" {
		t.Errorf("the file behind the link = %q, %v", data, err)
	}
}

func TestAPipeForATokenFileHoldsNothingUp(t *testing.T) {
	root := openTestRoot(t)
	if err := syscall.Mkfifo(filepath.Join(root.Name(), "tokens.json"), 0o600); err != nil {
		t.Skipf("no pipes here: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := readCapped(root, "tokens.json")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a pipe was read as a token file")
		}
	case <-time.After(5 * time.Second):
		t.Error("reading a pipe waits for its other end")
	}
}
