package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

// supportLibrary builds a library holding one scenario, so a round trip has
// something to prove it moved.
func supportLibrary(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	networks := filepath.Join(root, "networks")
	if err := os.MkdirAll(networks, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", networks, err)
	}
	if err := os.WriteFile(filepath.Join(networks, "office.yaml"),
		[]byte("devices:\n  - name: sw1\n"), 0o600); err != nil {
		t.Fatalf("write scenario: %v", err)
	}
	return root
}

func TestBackupThenRestoreThroughTheCLI(t *testing.T) {
	source := supportLibrary(t)
	archive := filepath.Join(t.TempDir(), "library.tar.gz")

	if err := runBackup(archive, &supportOptions{libraryRoot: source}); err != nil {
		t.Fatalf("runBackup: %v", err)
	}

	target := filepath.Join(t.TempDir(), "restored")
	if err := runRestore(archive, &supportOptions{libraryRoot: target}); err != nil {
		t.Fatalf("runRestore: %v", err)
	}

	restored, err := os.ReadFile(filepath.Join(target, "networks", "office.yaml"))
	if err != nil {
		t.Fatalf("read restored scenario: %v", err)
	}
	if !strings.Contains(string(restored), "sw1") {
		t.Errorf("restored scenario is %q", restored)
	}
}

// Restore replaces the whole library, so a populated target is refused until
// the operator says they meant it.
func TestRestoreRefusesAPopulatedLibraryWithoutForce(t *testing.T) {
	source := supportLibrary(t)
	archive := filepath.Join(t.TempDir(), "library.tar.gz")
	if err := runBackup(archive, &supportOptions{libraryRoot: source}); err != nil {
		t.Fatalf("runBackup: %v", err)
	}

	target := supportLibrary(t)
	err := runRestore(archive, &supportOptions{libraryRoot: target})
	if err == nil {
		t.Fatal("restore replaced a populated library without --force")
	}
	if !strings.Contains(err.Error(), "--force") || !strings.Contains(err.Error(), "1 files") {
		t.Errorf("error does not name the way forward: %v", err)
	}

	if forceErr := runRestore(archive, &supportOptions{libraryRoot: target, force: true}); forceErr != nil {
		t.Fatalf("runRestore --force: %v", forceErr)
	}
}

// A backup must not overwrite an archive already on disk -- the common
// mistake is re-running the command and losing the earlier backup.
func TestBackupRefusesAnExistingArchive(t *testing.T) {
	source := supportLibrary(t)
	archive := filepath.Join(t.TempDir(), "library.tar.gz")
	if err := os.WriteFile(archive, []byte("existing"), 0o600); err != nil {
		t.Fatalf("seed archive: %v", err)
	}

	if err := runBackup(archive, &supportOptions{libraryRoot: source}); err == nil {
		t.Fatal("backup overwrote an existing archive")
	}
	content, err := os.ReadFile(archive)
	if err != nil {
		t.Fatalf("read archive: %v", err)
	}
	if string(content) != "existing" {
		t.Error("backup overwrote the existing archive's content")
	}
}

func TestLibraryScenariosListsOnlyScenarioFiles(t *testing.T) {
	root := supportLibrary(t)
	networks := filepath.Join(root, "networks")
	for _, name := range []string{"notes.txt", "branch.yml", "sub"} {
		path := filepath.Join(networks, name)
		if name == "sub" {
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatalf("mkdir %s: %v", path, err)
			}
			continue
		}
		if err := os.WriteFile(path, []byte("devices: []\n"), 0o600); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	scenarios, err := support.LibraryScenarios(root)
	if err != nil {
		t.Fatalf("libraryScenarios: %v", err)
	}
	want := []string{
		filepath.Join(networks, "branch.yml"),
		filepath.Join(networks, "office.yaml"),
	}
	if len(scenarios) != len(want) {
		t.Fatalf("listed %v, want %v", scenarios, want)
	}
	for i, path := range want {
		if scenarios[i] != path {
			t.Errorf("scenario %d is %s, want %s", i, scenarios[i], path)
		}
	}
}

// A library that has never been populated still produces a bundle: the
// manifest and the interface inventory are the part support asks for first.
func TestLibraryScenariosOnAMissingLibrary(t *testing.T) {
	scenarios, err := support.LibraryScenarios(filepath.Join(t.TempDir(), "absent"))
	if err != nil {
		t.Fatalf("libraryScenarios: %v", err)
	}
	if len(scenarios) != 0 {
		t.Errorf("listed %v for a missing library", scenarios)
	}
}

// Whoever reads the bundle did not see the terminal it was made in.
func TestSupportBundleSaysThatTheDataIsHalfReplaced(t *testing.T) {
	isolateDataDir(t)
	if err := os.WriteFile(filepath.Join(daemon.DefaultDataDir(), update.MixedName), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "support.tar.gz")
	if err := runSupportBundle(bundle, &supportOptions{}); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(bundle)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	packed, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(packed)
	if err != nil || !strings.Contains(string(content), "the bundle can be incomplete") {
		t.Errorf("the bundle does not say that it can be incomplete (%v)", err)
	}
}

// A directory that holds more than a library keeps the rest, whatever --library
// calls it: NIAC's own data directory, or a home directory.
func TestRestoreIntoADirectoryThatHoldsMore(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "library.tar.gz")
	if err := runBackup(archive, &supportOptions{libraryRoot: supportLibrary(t)}); err != nil {
		t.Fatalf("runBackup: %v", err)
	}
	home := t.TempDir()
	kept := []string{"niac.db", "auth/credentials.sealed", "certs/server.crt", "Documents/letter.txt", "photo.jpg"}
	for _, name := range kept {
		path := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := runRestore(archive, &supportOptions{libraryRoot: home, force: true}); err != nil {
		t.Fatalf("runRestore: %v", err)
	}
	for _, name := range append(kept, "networks/office.yaml") {
		if _, err := os.Stat(filepath.Join(home, filepath.FromSlash(name))); err != nil {
			t.Errorf("after the restore: %v", err)
		}
	}

	again := filepath.Join(t.TempDir(), "again.tar.gz")
	if err := runBackup(again, &supportOptions{libraryRoot: home}); err != nil {
		t.Fatalf("runBackup: %v", err)
	}
	if info, err := os.Stat(again); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("the archive: %v, %v; want mode 0600", info, err)
	}
	if names := archiveNames(t, again); !slices.Equal(names, []string{"backup.json", "networks/office.yaml"}) {
		t.Errorf("the backup holds %q, want the manifest and the library's file alone", names)
	}
}

func archiveNames(t *testing.T, path string) []string {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	unzipped, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for reader := tar.NewReader(unzipped); ; {
		header, nextErr := reader.Next()
		if errors.Is(nextErr, io.EOF) {
			return names
		}
		if nextErr != nil {
			t.Fatal(nextErr)
		}
		names = append(names, header.Name)
	}
}

func TestSomeNamesCountsWhatItLeavesOut(t *testing.T) {
	names := strings.Split("a b c d e f g h i j k l", " ")
	if got, want := someNames(names), "a, b, c, d, e, f, g, h, i, j and 2 more"; got != want {
		t.Errorf("someNames = %q, want %q", got, want)
	}
	if got := someNames(names[:2]); got != "a, b" {
		t.Errorf("someNames = %q", got)
	}
}
