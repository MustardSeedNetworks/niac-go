package support_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

// draftLock is a runtime file the library keeps beside drafts. It is not
// content: a backup leaves it out and a restore leaves it alone.
const draftLock = "drafts/.office.yaml.lock"

// libraryFixture builds a tree shaped like a content library: the kinds, a
// nested walk, a draft and a draft lock.
func libraryFixture(t *testing.T) string {
	t.Helper()
	dataDir := t.TempDir()
	root := filepath.Join(dataDir, "library")
	files := map[string]string{
		"networks/office.yaml":       "devices:\n  - name: sw1\n",
		"walks/cisco/c2960.walk":     ".1.3.6.1.2.1.1.1.0 = STRING: sw1\n",
		"pcaps/capture.pcap":         "\xd4\xc3\xb2\xa1binary",
		"drafts/office.yaml.partial": "devices: []\n",
		"profiles/access.json":       "{}\n",
		draftLock:                    "",
	}
	for _, name := range update.NeverExported() {
		files["../"+name] = "what an undone release logged"
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	return root
}

// treeContents reads a directory into a path→content map so two trees can be
// compared as values. A link is recorded by its target, never followed.
func treeContents(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			target, linkErr := os.Readlink(path)
			out[filepath.ToSlash(rel)] = "-> " + target
			return linkErr
		}
		data, readErr := os.ReadFile(path)
		out[filepath.ToSlash(rel)] = string(data)
		return readErr
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return out
}

func assertTree(t *testing.T, root string, want map[string]string) {
	t.Helper()
	got := treeContents(t, root)
	for name, content := range want {
		if got[name] != content {
			t.Errorf("%s: now %q, want %q", name, got[name], content)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s appeared", name)
		}
	}
}

func backupOf(t *testing.T, root string) []byte {
	t.Helper()
	var archive bytes.Buffer
	if _, err := support.Backup(root, &archive); err != nil {
		t.Fatalf("Backup: %v", err)
	}
	return archive.Bytes()
}

func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create a symlink here: %v", err)
	}
}

// The archive format a restore depends on: regular-file members only, in
// lexical order after the manifest, with no time, owner or source mode, and no
// runtime files.
func TestBackupFormatIsPinned(t *testing.T) {
	gz, err := gzip.NewReader(bytes.NewReader(backupOf(t, libraryFixture(t))))
	if err != nil {
		t.Fatalf("gzip: %v", err)
	}
	tr := tar.NewReader(gz)
	var names []string
	for {
		header, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			t.Fatalf("tar: %v", nextErr)
		}
		names = append(names, header.Name)
		if header.Typeflag != tar.TypeReg || header.Mode != 0o600 || header.ModTime.Unix() != 0 ||
			header.Uid != 0 || header.Gid != 0 || header.Uname != "" || header.Gname != "" {
			t.Errorf("%s: header %+v carries more than a name and size", header.Name, header)
		}
	}
	want := []string{
		"backup.json",
		"drafts/office.yaml.partial",
		"networks/office.yaml",
		"pcaps/capture.pcap",
		"profiles/access.json",
		"walks/cisco/c2960.walk",
	}
	if !slices.Equal(names, want) {
		t.Errorf("members %q, want %q", names, want)
	}
}

func TestBackupRestoreRoundTrip(t *testing.T) {
	source := libraryFixture(t)
	target := filepath.Join(t.TempDir(), "library")
	if _, err := support.Restore(bytes.NewReader(backupOf(t, source)), target); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	want := treeContents(t, source)
	delete(want, draftLock)
	assertTree(t, target, want)

	if runtime.GOOS == "windows" {
		return
	}
	for name, mode := range map[string]fs.FileMode{
		"networks/office.yaml":       0o644,
		"drafts/office.yaml.partial": 0o600,
		"drafts":                     fs.ModeDir | 0o700,
		"profiles/access.json":       0o600,
		"profiles":                   fs.ModeDir | 0o700,
		"walks/cisco":                fs.ModeDir | 0o755,
	} {
		info, err := os.Stat(filepath.Join(target, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("stat %s: %v", name, err)
		}
		if info.Mode() != mode {
			t.Errorf("%s: mode %v, want %v", name, info.Mode(), mode)
		}
	}
}

// A backup taken twice from an unchanged tree must be byte-identical, so an
// operator can tell a real content change from archive noise.
// --library takes a path as the operator types it: a bare name, a trailing
// slash and the working directory itself all name a library.
func TestRestoreIntoARelativeLibrary(t *testing.T) {
	source := libraryFixture(t)
	archive := backupOf(t, source)
	want := treeContents(t, source)
	delete(want, draftLock)
	for _, root := range []string{"library", "library/", "./nested/library", "."} {
		t.Run(root, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if _, err := support.Restore(bytes.NewReader(archive), root); err != nil {
				t.Fatalf("Restore(%q): %v", root, err)
			}
			assertTree(t, root, want)
		})
	}
}

func TestBackupIsDeterministic(t *testing.T) {
	source := libraryFixture(t)
	if !bytes.Equal(backupOf(t, source), backupOf(t, source)) {
		t.Error("two backups of the same tree differ")
	}
}

// Restore replaces the library: a content file the archive lacks is removed,
// and a runtime file is left where it is.
func TestRestoreReplacesTheLibrary(t *testing.T) {
	archive := backupOf(t, libraryFixture(t))
	target := libraryFixture(t)
	stale := filepath.Join(target, "networks", "retired.yaml")
	if err := os.WriteFile(stale, []byte("devices: []\n"), 0o644); err != nil {
		t.Fatalf("write %s: %v", stale, err)
	}
	if _, err := support.Restore(bytes.NewReader(archive), target); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if _, err := os.Stat(stale); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s survived a restore that does not carry it (%v)", stale, err)
	}
	if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(draftLock))); err != nil {
		t.Errorf("restore removed the draft lock: %v", err)
	}
}

// Every archive here is one no honest Backup writes. Each is refused before
// anything live changes, and nothing lands beside the library.
func TestRestoreRefusesHostileArchives(t *testing.T) {
	cases := map[string][]member{
		"zip-slip parent": {{name: "../escaped.yaml", body: "x"}},
		"zip-slip nested": {{name: "networks/../../escaped.yaml", body: "x"}},
		"absolute path":   {{name: "/tmp/escaped.yaml", body: "x"}},
		"backslash climb": {{name: `..\escaped.yaml`, body: "x"}},
		"drive letter":    {{name: "C:/escaped.yaml", body: "x"}},
		"symlink escape": {{
			name: "networks/office.yaml", typeflag: tar.TypeSymlink, linkname: "../../escaped.yaml",
		}},
		"symlink then write": {
			{name: "networks", typeflag: tar.TypeSymlink, linkname: ".."},
			{name: "networks/escaped.yaml", body: "x"},
		},
		"hard link":       {{name: "networks/office.yaml", typeflag: tar.TypeLink, linkname: "/etc/passwd"}},
		"directory entry": {{name: "networks/", typeflag: tar.TypeDir}},
		"case-folded duplicate": {
			{name: "networks/office.yaml", body: "a"},
			{name: "networks/OFFICE.yaml", body: "b"},
		},
		"file under a file": {{name: "notes", body: "a"}, {name: "notes/office.yaml", body: "b"}},
		"restore side file": {{name: "networks/.office.yaml.restore-ABCDEFGHIJKLMNOPQRSTUVWXYZ", body: "x"}},
		"valid then hostile": {
			{name: "networks/office.yaml", body: "replaced"},
			{name: "../escaped.yaml", body: "x"},
		},
	}
	for name, members := range cases {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			target := filepath.Join(parent, "library")
			if err := os.CopyFS(target, os.DirFS(libraryFixture(t))); err != nil {
				t.Fatalf("copy fixture: %v", err)
			}
			before := treeContents(t, target)

			_, err := support.Restore(bytes.NewReader(craftArchive(t, members...)), target)
			if !errors.Is(err, supportbundle.ErrArchive) {
				t.Fatalf("Restore = %v, want ErrArchive", err)
			}
			assertTree(t, target, before)
			if _, statErr := os.Lstat(filepath.Join(parent, "escaped.yaml")); statErr == nil {
				t.Error("Restore wrote beside the library")
			}
		})
	}
}

// The caps stop a crafted archive before it fills the disk. Small limits stand
// in for the real ones, which are gigabytes.
func TestRestoreRefusesOversizedArchives(t *testing.T) {
	lim := supportbundle.Limits{Entries: 3, EntryBytes: 1 << 10, TotalBytes: 2 << 10}
	kib := strings.Repeat("x", 1000)
	cases := map[string][]member{
		"size bomb":  {{name: "pcaps/big.pcap", body: strings.Repeat("\x00", 1<<20)}},
		"total bomb": {{name: "a", body: kib}, {name: "b", body: kib}, {name: "c", body: kib}},
		"count bomb": {{name: "a"}, {name: "b"}, {name: "c"}, {name: "d"}},
	}
	for name, members := range cases {
		t.Run(name, func(t *testing.T) {
			target := libraryFixture(t)
			before := treeContents(t, target)
			_, err := support.RestoreWithLimits(bytes.NewReader(craftArchive(t, members...)), target, lim)
			if !errors.Is(err, supportbundle.ErrArchive) {
				t.Fatalf("Restore = %v, want ErrArchive", err)
			}
			assertTree(t, target, before)
		})
	}
}

// A link already in the library is refused, not written through: an honest
// archive must not be the way to reach a file outside it.
func TestRestoreRefusesALinkInTheLibrary(t *testing.T) {
	for name, link := range map[string]string{
		"over an archived file": "networks/office.yaml",
		"beside the archive":    "networks/elsewhere.yaml",
	} {
		t.Run(name, func(t *testing.T) {
			archive := backupOf(t, libraryFixture(t))
			outside := filepath.Join(t.TempDir(), "outside.yaml")
			if err := os.WriteFile(outside, []byte("operator data\n"), 0o644); err != nil {
				t.Fatalf("write %s: %v", outside, err)
			}
			target := libraryFixture(t)
			linkPath := filepath.Join(target, filepath.FromSlash(link))
			if err := os.Remove(linkPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("remove %s: %v", linkPath, err)
			}
			symlinkOrSkip(t, outside, linkPath)
			before := treeContents(t, target)

			_, err := support.Restore(bytes.NewReader(archive), target)
			if !errors.Is(err, supportbundle.ErrUnsafeTarget) {
				t.Fatalf("Restore = %v, want ErrUnsafeTarget", err)
			}
			assertTree(t, target, before)
			if data, _ := os.ReadFile(outside); string(data) != "operator data\n" {
				t.Errorf("the file outside the library is now %q", data)
			}
		})
	}
}

// A link in the library fails the backup rather than leaving the operator an
// archive that silently lacks part of it.
func TestBackupRefusesALink(t *testing.T) {
	source := libraryFixture(t)
	symlinkOrSkip(t, filepath.Join(source, "networks", "office.yaml"),
		filepath.Join(source, "networks", "alias.yaml"))
	if _, err := support.Backup(source, io.Discard); err == nil {
		t.Fatal("Backup skipped a link instead of refusing it")
	}
}

// A backup the restore would refuse fails when it is taken, not on the day
// the operator needs it.
func TestBackupRefusesWhatRestoreWould(t *testing.T) {
	for name, lim := range map[string]supportbundle.Limits{
		"entries": {Entries: 3, EntryBytes: 1 << 10, TotalBytes: 1 << 20},
		"entry":   {Entries: 10, EntryBytes: 16, TotalBytes: 1 << 20},
		"total":   {Entries: 10, EntryBytes: 1 << 10, TotalBytes: 40},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := support.BackupWithLimits(libraryFixture(t), io.Discard, lim); err == nil {
				t.Fatal("Backup took a library its restore would refuse")
			}
		})
	}
}

// Files beside the library's own directories are not the library's: a backup
// names them and leaves them out, and a restore neither replaces nor removes them.
func TestOnlyTheLibrarysOwnDirectoriesAreBackedUpAndRestored(t *testing.T) {
	beside := map[string]string{
		"notes.txt": "keep", "other/deep/file": "keep", "Extra/file": "keep", ".hidden": "keep",
	}
	library := libraryFixture(t)
	want := treeContents(t, library)
	for name, content := range beside {
		writeFile(t, library, name, content)
	}

	var archive bytes.Buffer
	others, err := support.Backup(library, &archive)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if got := []string{"Extra", "notes.txt", "other"}; !slices.Equal(others, got) {
		t.Errorf("Backup named %q as left out, want %q", others, got)
	}
	writeFile(t, library, "networks/later.yaml", "devices: []\n")

	skipped, err := support.Restore(bytes.NewReader(archive.Bytes()), library)
	if err != nil || len(skipped) != 0 {
		t.Fatalf("Restore = %q, %v", skipped, err)
	}
	maps.Copy(want, beside)
	assertTree(t, library, want)
}

func TestRestoreSkipsWhatIsNotTheLibrarys(t *testing.T) {
	library := libraryFixture(t)
	writeFile(t, library, "notes.txt", "mine")
	archive := craftArchive(t,
		member{name: "networks/new.yaml", body: "devices: []\n"},
		member{name: "notes.txt", body: "theirs"},
		member{name: "other/a", body: "a"},
		member{name: "other/b", body: "b"},
		member{name: "Networks/c.yaml", body: "c"},
		member{name: "walks", body: "a file, not the directory"},
	)

	skipped, err := support.Restore(bytes.NewReader(archive), library)
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if want := []string{"Networks", "notes.txt", "other", "walks"}; !slices.Equal(skipped, want) {
		t.Errorf("Restore skipped %q, want %q", skipped, want)
	}
	assertTree(t, library, map[string]string{
		"networks/new.yaml": "devices: []\n", "notes.txt": "mine", draftLock: "",
	})
}

// Removing the whole library is not what somebody wants who picked the wrong file.
func TestRestoreRefusesAnArchiveWithoutALibrary(t *testing.T) {
	for name, archive := range map[string][]byte{
		"other files only": craftArchive(t, member{name: "notes.txt", body: "x"}),
		"no files":         craftArchive(t),
		// A backup never holds a hidden name: in a library it is a lock.
		"a hidden name": craftArchive(t, member{name: "networks/new.yaml", body: "x"}, member{name: draftLock, body: "x"}),
	} {
		t.Run(name, func(t *testing.T) {
			library := libraryFixture(t)
			want := treeContents(t, library)
			if _, err := support.Restore(bytes.NewReader(archive), library); !errors.Is(err, supportbundle.ErrArchive) {
				t.Errorf("Restore = %v, want %v", err, supportbundle.ErrArchive)
			}
			assertTree(t, library, want)
		})
	}
}

func TestBackupRefusesADirectoryThatIsNoLibrary(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "notes.txt", "x")
	if _, err := support.Backup(root, io.Discard); !errors.Is(err, support.ErrNotLibrary) {
		t.Errorf("Backup = %v, want %v", err, support.ErrNotLibrary)
	}
}

func TestBackupRefusesALibraryWithoutFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "networks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := support.Backup(root, io.Discard); !errors.Is(err, support.ErrEmpty) {
		t.Errorf("Backup = %v, want %v", err, support.ErrEmpty)
	}
}

// Behind a link may be anything, even the directory the library is in.
func TestALibraryDirectoryThatIsALinkIsRefused(t *testing.T) {
	archive := backupOf(t, libraryFixture(t))
	library, elsewhere := t.TempDir(), t.TempDir()
	writeFile(t, elsewhere, "file", "keep")
	symlinkOrSkip(t, elsewhere, filepath.Join(library, "walks"))

	if _, err := support.Backup(library, io.Discard); err == nil {
		t.Error("Backup followed the link")
	}
	if _, err := support.Restore(bytes.NewReader(archive), library); err == nil {
		t.Error("Restore followed the link")
	}
	if _, err := support.CountFiles(library); err == nil {
		t.Error("CountFiles followed the link")
	}
	assertTree(t, elsewhere, map[string]string{"file": "keep"})
}

// A link to a directory beside the library's own stays inside the directory that
// holds them all, so only the check for links keeps a restore out of it.
func TestRestoreRefusesALinkToADirectoryBesideTheLibrary(t *testing.T) {
	source := libraryFixture(t)
	writeFile(t, source, "networks/sub/file.yaml", "from the archive")
	writeFile(t, source, "networks/sub/deeper/file.yaml", "from the archive")
	archive := backupOf(t, source)

	target := libraryFixture(t)
	writeFile(t, target, "auth/file.yaml", "keep")
	symlinkOrSkip(t, filepath.Join("..", "auth"), filepath.Join(target, "networks", "sub"))
	before := treeContents(t, target)
	if _, err := support.Restore(bytes.NewReader(archive), target); !errors.Is(err, supportbundle.ErrUnsafeTarget) {
		t.Fatalf("Restore = %v, want ErrUnsafeTarget", err)
	}
	assertTree(t, target, before)
	entries, err := os.ReadDir(filepath.Join(target, "auth"))
	if err != nil || len(entries) != 1 {
		t.Errorf("auth holds %v, %v", entries, err)
	}
}

func writeFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
