// SPDX-License-Identifier: BUSL-1.1

package pathconfine_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/fulldisktest"
	"github.com/MustardSeedNetworks/niac-go/internal/pathconfine"
)

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestWriteFileKeepsTheOldFileOnAFullDisk(t *testing.T) {
	fulldisktest.Run(t, func(full func(func())) {
		path := filepath.Join(t.TempDir(), "net.yaml")
		if err := pathconfine.WriteFile(path, []byte("the saved content"), 0o600); err != nil {
			t.Fatal(err)
		}
		var err error
		full(func() { err = pathconfine.WriteFile(path, []byte("the new content"), 0o600) })
		if err == nil {
			t.Fatal("WriteFile() reported success on a full disk")
		}
		if got := read(t, path); got != "the saved content" {
			t.Errorf("content = %q after a failed write", got)
		}
	})
}

func TestWriteFileKeepsPermissionsAndLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no POSIX modes, and links need a privilege")
	}
	dir := t.TempDir()
	target, link := filepath.Join(dir, "target.walk"), filepath.Join(dir, "link.walk")
	// A library walk is readable by the daemon's account; a fix must leave it so.
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.walk", link); err != nil {
		t.Fatal(err)
	}

	if err := pathconfine.WriteFile(link, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := read(t, target); got != "new" {
		t.Errorf("link target = %q, want the new content", got)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v, %v", info, err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("target mode = %v, %v, want 0644 kept", info, err)
	}
}
