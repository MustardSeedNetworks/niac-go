package daemon

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/content"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

func TestBackupLibraryNamesALibraryWithoutFiles(t *testing.T) {
	root := t.TempDir()
	if _, err := backupLibrary(root, io.Discard); !errors.Is(err, api.ErrNothingToBackUp) {
		t.Errorf("without directories: %v, want %v", err, api.ErrNothingToBackUp)
	}
	if err := os.Mkdir(filepath.Join(root, libraryroot.NetworksDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := backupLibrary(root, io.Discard); !errors.Is(err, api.ErrNothingToBackUp) {
		t.Errorf("without files: %v, want %v", err, api.ErrNothingToBackUp)
	}
}

// Everything NIAC creates in a library has to be in [libraryroot.Contents], or
// a backup would leave it out. A content pack can only write to the kinds.
func TestEveryDirectoryNIACCreatesInALibraryIsBackedUp(t *testing.T) {
	root := t.TempDir()
	lib, err := library.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	compressed := gzip.NewWriter(&archive)
	pack := tar.NewWriter(compressed)
	for _, kind := range library.AllKinds() {
		if !slices.Contains(libraryroot.Contents(), string(kind)) {
			t.Errorf("the kind %s is not in libraryroot.Contents", kind)
		}
		if err = pack.WriteHeader(&tar.Header{Name: string(kind) + "/pack/file", Mode: 0o644, Size: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err = pack.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err = errors.Join(pack.Close(), compressed.Close()); err != nil {
		t.Fatal(err)
	}
	if _, err = InstallPack(&archive, root, content.ExtractOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err = lib.CreateDraft("office", "devices: []\n"); err != nil {
		t.Fatal(err)
	}
	if err = scenario.SaveCustomProfile(root, scenario.DeviceProfile{
		Role: "captured-access", DeviceType: "switch", Vendor: "cisco", Model: "Catalyst 9300",
		Platform: "Cisco IOS XE", WalkName: "captured/captured-access.walk", Source: "captured",
	}); err != nil {
		t.Fatal(err)
	}

	others, err := support.Backup(root, io.Discard)
	if err != nil || len(others) != 0 {
		t.Errorf("Backup left out %q, %v", others, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range libraryroot.Contents() {
		if !slices.ContainsFunc(entries, func(entry fs.DirEntry) bool { return entry.Name() == name }) {
			t.Errorf("nothing here creates %s, so this test does not cover it", name)
		}
	}
}
