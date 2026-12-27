//go:build !windows

package tokenfile_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
)

const editorEnv = "NIAC_TEST_EDIT_TOKENS"

// TestMain lets the test binary be a second `niac token` process.
func TestMain(m *testing.M) {
	if os.Getenv(editorEnv) == "" {
		os.Exit(m.Run())
	}
	for i := range editsPerProcess {
		entry, err := tokenfile.NewEntry(fmt.Sprintf("p%d-%d", os.Getpid(), i), tokenfile.NewToken(), "read-only")
		if err == nil {
			err = tokenfile.EditFile("tokens.json", func(f *tokenfile.File) error { return f.Add(entry) })
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	os.Exit(0)
}

const editsPerProcess = 25

// Two commands at once must both take effect, and a daemon that reads
// meanwhile must see a whole file every time.
func TestEditsAtOnceAreAllKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	const processes = 4
	var (
		running []*exec.Cmd
		output  strings.Builder
	)
	for range processes {
		cmd := exec.CommandContext(t.Context(), os.Args[0])
		cmd.Env = append(os.Environ(), editorEnv+"=1")
		cmd.Dir = filepath.Dir(path)
		cmd.Stderr = &output
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		running = append(running, cmd)
	}
	done := make(chan struct{})
	read := make(chan error, 1)
	go func() {
		seen := false
		for {
			_, err := tokenfile.ReadFile(path)
			seen = seen || err == nil
			if err != nil && (seen || !errors.Is(err, os.ErrNotExist)) {
				read <- err
				return
			}
			select {
			case <-done:
				read <- nil
				return
			default:
			}
		}
	}()
	for _, cmd := range running {
		if err := cmd.Wait(); err != nil {
			t.Errorf("an edit failed: %v %s", err, output.String())
		}
	}
	close(done)
	if err := <-read; err != nil {
		t.Errorf("a reader saw %v", err)
	}
	file, err := tokenfile.ReadFile(path)
	if err != nil || len(file.Tokens) != processes*editsPerProcess {
		t.Errorf("%d tokens, %v; want %d", len(file.Tokens), err, processes*editsPerProcess)
	}
}

func TestEditFileKeepsModeAndLeavesNothingBehind(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tokens.json")
	if err := os.WriteFile(path, mustEncode(t), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	entry := mustEntry(t, "a", keptToken, "admin")
	if err := tokenfile.EditFile(path, func(f *tokenfile.File) error { return f.Add(entry) }); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o400 {
		t.Errorf("mode = %v, %v; want 0400", info.Mode(), err)
	}
	// A change that is refused leaves the file as it was.
	err = tokenfile.EditFile(path, func(f *tokenfile.File) error { return f.Add(entry) })
	if !errors.Is(err, tokenfile.ErrTokenExists) {
		t.Errorf("EditFile = %v, want tokenfile.ErrTokenExists", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if !slices.Equal(names, []string{".tokens.json.lock", "tokens.json"}) {
		t.Errorf("files = %v", names)
	}
}

// The command runs as root and the service reads the file as its own account.
func TestEditFileKeepsTheOwner(t *testing.T) {
	if os.Geteuid() != 0 {
		// The CI job "Approval helper under systemd (Linux)" runs this as root.
		if os.Getenv("NIAC_TEST_NEED_ROOT") != "" {
			t.Fatal("this test has to run as root here")
		}
		t.Skip("only root can give a file away")
	}
	const service = 1234
	dir := t.TempDir()
	if err := os.Chown(dir, service, service); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "tokens.json")
	owner := func(name string) uint32 {
		t.Helper()
		info, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			t.Fatal("no owner")
		}
		return stat.Uid
	}
	for i, token := range []string{keptToken, removedToken} {
		entry := mustEntry(t, fmt.Sprint("t", i), token, "admin")
		if err := tokenfile.EditFile(path, func(f *tokenfile.File) error { return f.Add(entry) }); err != nil {
			t.Fatal(err)
		}
		if got := owner(path); got != service {
			t.Errorf("after edit %d the owner is %d, want the service's %d", i, got, service)
		}
	}
	if got := owner(filepath.Join(dir, ".tokens.json.lock")); got != service {
		t.Errorf("the lock belongs to %d, want the service's %d", got, service)
	}
	if err := os.Chown(dir, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := tokenfile.EditFile(path, func(f *tokenfile.File) error { f.Revoke("t0"); return nil }); err != nil {
		t.Fatal(err)
	}
	if got := owner(path); got != service {
		t.Errorf("in root's directory the owner became %d", got)
	}
}

func TestEditFileRefusesALink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.json")
	if err := os.WriteFile(target, mustEncode(t), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "tokens.json")
	if err := os.Symlink("target.json", link); err != nil {
		t.Fatal(err)
	}
	if err := tokenfile.EditFile(link, func(*tokenfile.File) error { return nil }); err == nil {
		t.Error("a link was replaced")
	}
}
