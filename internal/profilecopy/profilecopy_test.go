// SPDX-License-Identifier: BUSL-1.1

package profilecopy_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.etcd.io/bbolt"

	"github.com/MustardSeedNetworks/niac-go/internal/profilecopy"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

const scenario = "library/networks/office.yaml"

// history stands in for a run history that bbolt calls invalid, and is large
// enough for it to look.
func history() string { return strings.Repeat("history ", 8192) }

// oldService is what a release up to 0.161.0 left in the profile.
func oldService(t *testing.T) (string, string, []profilecopy.Folder) {
	t.Helper()
	root := t.TempDir()
	home, dataDir := filepath.Join(root, "Profile"), filepath.Join(root, "NiAC")
	walks := filepath.Join(home, ".niac", "library", "walks")
	for name, content := range map[string]string{
		".niac/" + scenario:               "include_path: " + walks + "\ndevices: []\n",
		".niac/library/walks/a.walk":      "walk",
		".niac/configs/inline.yaml":       "devices: []\n",
		".niac/niac.db":                   history(),
		".niac/.instance.lock":            "lock",
		"config/niac/ssh-host-keys/1.key": "key",
	} {
		write(t, filepath.Join(home, name), content)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dataDir, home, profilecopy.Folders(home, filepath.Join(home, "config"))
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func copyOf(dataDir string, folders []profilecopy.Folder) profilecopy.Copy {
	return profilecopy.Copy{
		DataDir: dataDir, Folders: folders,
		Free: func(string) (int64, error) { return 1 << 40, nil },
	}
}

func run(t *testing.T, dataDir string, folders []profilecopy.Folder) profilecopy.Result {
	t.Helper()
	result, err := copyOf(dataDir, folders).Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func want(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != content {
			t.Errorf("%s = %q, %v; want %q", name, data, err, content)
		}
	}
}

func TestEverythingArrivesAndTheOldPlaceStays(t *testing.T) {
	dataDir, home, folders := oldService(t)
	if result := run(t, dataDir, folders); result.Copied != 5 || len(result.Kept) != 0 {
		t.Errorf("result = %+v; want 5 copied", result)
	}
	walks := filepath.ToSlash(filepath.Join(dataDir, "library")) + string(filepath.Separator) + "walks"
	want(t, dataDir, map[string]string{
		scenario:               "include_path: " + walks + "\ndevices: []\n",
		"library/walks/a.walk": "walk",
		"configs/inline.yaml":  "devices: []\n",
		"niac.db":              history(),
		"ssh-host-keys/1.key":  "key",
	})
	want(t, home, map[string]string{".niac/niac.db": history(), ".niac/library/walks/a.walk": "walk"})
	if _, err := os.Lstat(filepath.Join(dataDir, ".instance.lock")); err == nil {
		t.Error("the old lock was copied")
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(filepath.Join(dataDir, "niac.db")); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("niac.db is %v, %v", info, err)
		}
	}
}

// What is deleted after the copy must not come back at the next start.
func TestTheCopyIsMadeOnce(t *testing.T) {
	dataDir, _, folders := oldService(t)
	run(t, dataDir, folders)
	if err := os.Remove(filepath.Join(dataDir, scenario)); err != nil {
		t.Fatal(err)
	}
	if result := run(t, dataDir, folders); result.Copied != 0 {
		t.Errorf("copied %d files again", result.Copied)
	}
	if _, err := os.Lstat(filepath.Join(dataDir, scenario)); err == nil {
		t.Error("a deleted scenario came back")
	}
}

// An undone update puts the data directory back as it was, except for what stays
// (updatepolicy), and the older release goes on in the old place. If something of
// the copy stayed, the next update would not bring over what changed there since.
func TestAnUpdateAfterAnUndoneOneCopiesAgain(t *testing.T) {
	dataDir, home, folders := oldService(t)
	run(t, dataDir, folders)
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if slices.Contains(updatepolicy.Product().KeepOnRollback, entry.Name()) {
			t.Errorf("%s stays when an update is undone", entry.Name())
			continue
		}
		if err = os.RemoveAll(filepath.Join(dataDir, entry.Name())); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(home, ".niac", "niac.db"), "longer "+history())
	write(t, filepath.Join(home, ".niac", scenario), "devices: [changed]\n")
	if result := run(t, dataDir, folders); len(result.Kept) != 0 {
		t.Errorf("kept %v", result.Kept)
	}
	want(t, dataDir, map[string]string{"niac.db": "longer " + history(), scenario: "devices: [changed]\n"})
}

func TestNothingIsReplaced(t *testing.T) {
	dataDir, home, folders := oldService(t)
	write(t, filepath.Join(dataDir, "configs/inline.yaml"), "newer")
	write(t, filepath.Join(dataDir, "library/walks/a.walk"), "walk") // the same: not worth a word
	result := run(t, dataDir, folders)
	want(t, dataDir, map[string]string{"configs/inline.yaml": "newer", "niac.db": history()})
	if want := []string{filepath.Join(home, ".niac", "configs", "inline.yaml")}; !slices.Equal(result.Kept, want) {
		t.Errorf("kept = %v; want %v", result.Kept, want)
	}
}

// Warning about it is not enough: everything recorded so far would seem gone.
func TestTwoRunHistoriesAreRefused(t *testing.T) {
	dataDir, home, folders := oldService(t)
	write(t, filepath.Join(dataDir, "niac.db"), "newer history")
	_, err := copyOf(dataDir, folders).Run(t.Context())
	for _, path := range []string{filepath.Join(home, ".niac", "niac.db"), filepath.Join(dataDir, "niac.db")} {
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("Run = %v; want %s named", err, path)
		}
	}
	want(t, dataDir, map[string]string{"niac.db": "newer history"})
	if err = os.Remove(filepath.Join(dataDir, "niac.db")); err != nil {
		t.Fatal(err)
	}
	run(t, dataDir, folders)
	want(t, dataDir, map[string]string{"niac.db": history()})
}

// Behind a link can be the whole library on another disk. A start without it
// would look as if it was gone.
func TestALinkIsRefused(t *testing.T) {
	for _, name := range []string{
		".niac", ".niac/library", ".niac/library/walks", ".niac/library/walks/a.walk", ".niac/niac.db",
		"config/niac/ssh-host-keys",
	} {
		for _, broken := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s broken %t", name, broken), func(t *testing.T) { refusesLink(t, name, broken) })
		}
	}
}

func refusesLink(t *testing.T, name string, broken bool) {
	t.Helper()
	dataDir, home, folders := oldService(t)
	path, moved := filepath.Join(home, name), filepath.Join(home, "moved")
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	link(t, moved, path)
	if broken {
		if err := os.RemoveAll(moved); err != nil {
			t.Fatal(err)
		}
	}
	_, err := copyOf(dataDir, folders).Run(t.Context())
	if err == nil || !strings.Contains(err.Error(), path+": this is a link") {
		t.Errorf("Run = %v; want %s named", err, path)
	}
	if entries, readErr := os.ReadDir(dataDir); readErr != nil || len(entries) != 0 {
		t.Errorf("left %v, %v", entries, readErr)
	}
}

// link makes a junction for a directory on Windows, which is what people use
// there and needs no privilege.
func link(t *testing.T, target, path string) {
	t.Helper()
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" && info.IsDir() {
		mklink := exec.CommandContext(t.Context(), "cmd", "/c", "mklink", "/J", path, target)
		if out, runErr := mklink.CombinedOutput(); runErr != nil {
			t.Fatalf("mklink: %v: %s", runErr, out)
		}
		return
	}
	if err = os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

// Only a file that bbolt itself calls damaged is copied without its lock. Any
// other failure can mean that somebody is writing it.
func TestARunHistoryThatCannotBeOpenedIsNotCopied(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a file this account may not read")
	}
	dataDir, home, folders := oldService(t)
	path := filepath.Join(home, ".niac", "niac.db")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := copyOf(dataDir, folders).Run(t.Context()); !errors.Is(err, fs.ErrPermission) ||
		!strings.Contains(err.Error(), "open the run history "+path) {
		t.Errorf("Run = %v; want the run history named", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, dataDir, folders)
	want(t, dataDir, map[string]string{"niac.db": history()})
}

func TestAnEmptyRunHistoryIsNoObstacle(t *testing.T) {
	dataDir, home, folders := oldService(t)
	write(t, filepath.Join(home, ".niac", "niac.db"), "")
	run(t, dataDir, folders)
	want(t, dataDir, map[string]string{"niac.db": "", scenario: "include_path: " +
		filepath.ToSlash(filepath.Join(dataDir, "library")) + string(filepath.Separator) + "walks\ndevices: []\n"})
}

// The service then never looks at these places in the data directory.
func TestWhatIsKeptElsewhereStays(t *testing.T) {
	dataDir, home, folders := oldService(t)
	write(t, filepath.Join(dataDir, "niac.db"), "not in use")
	inline := "include_path: " + filepath.Join(home, ".niac", "library", "walks") + "\n"
	write(t, filepath.Join(home, ".niac", "configs", "inline.yaml"), inline)
	elsewhere := copyOf(dataDir, folders)
	elsewhere.Elsewhere = []string{profilecopy.Library, profilecopy.History}
	result, err := elsewhere.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	old := []string{filepath.Join(home, ".niac", "niac.db"), filepath.Join(home, ".niac", "library")}
	if !slices.Equal(result.Elsewhere, old) || result.Copied != 2 {
		t.Errorf("result = %+v; want %v left out and 2 copied", result, old)
	}
	if _, err = os.Lstat(filepath.Join(dataDir, "library")); err == nil {
		t.Error("the library was copied")
	}
	want(t, dataDir, map[string]string{"niac.db": "not in use", "configs/inline.yaml": inline})
}

func TestAVeryLargeDocumentIsCopiedAsItIs(t *testing.T) {
	dataDir, home, folders := oldService(t)
	path := filepath.Join(home, ".niac", "library", "index.json")
	text := `{"walks":"` + filepath.ToSlash(filepath.Join(home, ".niac", "library")) + `"}`
	write(t, path, text+strings.Repeat(" ", 32<<20))
	if result := run(t, dataDir, folders); !slices.Equal(result.Unchanged, []string{path}) {
		t.Errorf("unchanged = %v; want %s", result.Unchanged, path)
	}
	data, err := os.ReadFile(filepath.Join(dataDir, "library/index.json"))
	if err != nil || !strings.HasPrefix(string(data), text) {
		t.Errorf("the copy is another one: %v", err)
	}
}

// A power cut leaves a part of one file under a name of its own, and no marker.
func TestACopyThatWasCutShortGoesOn(t *testing.T) {
	dataDir, _, folders := oldService(t)
	write(t, filepath.Join(dataDir, "library/walks/a.walk"), "walk")
	write(t, filepath.Join(dataDir, ".profile-copy.part"), "his")
	if result := run(t, dataDir, folders); result.Copied != 4 || len(result.Kept) != 0 {
		t.Errorf("result = %+v; want the 4 that were missing", result)
	}
	want(t, dataDir, map[string]string{"niac.db": history(), "library/walks/a.walk": "walk"})
	if _, err := os.Lstat(filepath.Join(dataDir, ".profile-copy.part")); err == nil {
		t.Error("the part is still there")
	}
}

// What a cut left of a large file must not make the disk too full for the next
// start, which would then refuse for ever.
func TestThePartOfACutCopyTakesNoRoom(t *testing.T) {
	dataDir, _, folders := oldService(t)
	part := filepath.Join(dataDir, ".profile-copy.part")
	write(t, part, "half of a large file")
	again := copyOf(dataDir, folders)
	again.Free = func(string) (int64, error) {
		if _, err := os.Lstat(part); err == nil {
			return 0, nil
		}
		return 1 << 40, nil
	}
	if _, err := again.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	want(t, dataDir, map[string]string{"niac.db": history()})
}

func TestAFailedCopyIsAnErrorAndIsMadeUp(t *testing.T) {
	dataDir, _, folders := oldService(t)
	write(t, filepath.Join(dataDir, "configs"), "a file in the way")
	if _, err := copyOf(dataDir, folders).Run(t.Context()); err == nil {
		t.Fatal("a copy that could not be made passed")
	}
	if err := os.Remove(filepath.Join(dataDir, "configs")); err != nil {
		t.Fatal(err)
	}
	run(t, dataDir, folders)
	want(t, dataDir, map[string]string{"configs/inline.yaml": "devices: []\n", "niac.db": history()})
}

func TestAFullDiskIsRefusedBeforeTheFirstFile(t *testing.T) {
	dataDir, _, folders := oldService(t)
	full := copyOf(dataDir, folders)
	full.Free = func(string) (int64, error) { return 3, nil }
	if _, err := full.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "free at least 1 MB") {
		t.Errorf("Run = %v; want what is missing", err)
	}
	if entries, err := os.ReadDir(dataDir); err != nil || len(entries) != 0 {
		t.Errorf("left %v, %v", entries, err)
	}
}

func TestARunHistoryInUseIsNotCopied(t *testing.T) {
	dataDir, home, folders := oldService(t)
	path := filepath.Join(home, ".niac", "niac.db")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	db, err := bbolt.Open(path, 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = copyOf(dataDir, folders).Run(t.Context()); err == nil ||
		!strings.Contains(err.Error(), "another program") {
		t.Errorf("Run = %v; want the database in use named", err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	run(t, dataDir, folders)
	if db, err = bbolt.Open(filepath.Join(dataDir, "niac.db"), 0o600, nil); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAStoppedServiceStopsTheCopy(t *testing.T) {
	dataDir, _, folders := oldService(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := copyOf(dataDir, folders).Run(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Run = %v; want it cancelled", err)
	}
	run(t, dataDir, folders)
	want(t, dataDir, map[string]string{"niac.db": history()})
}

func TestANewInstallIsLeftAlone(t *testing.T) {
	dataDir := t.TempDir()
	run(t, dataDir, profilecopy.Folders(filepath.Join(dataDir, "none"), filepath.Join(dataDir, "none")))
	if entries, err := os.ReadDir(dataDir); err != nil || len(entries) != 0 {
		t.Errorf("left %v, %v", entries, err)
	}
}

// A document has the path in whatever quoting and case it was written with. Only
// that path changes, and only in the copy.
func TestOnlyTheOldPathInADocumentChanges(t *testing.T) {
	dataDir, home, folders := oldService(t)
	old := filepath.Join(home, ".niac", "library")
	slashed := filepath.ToSlash(old)
	upper := strings.ToUpper(strings.ReplaceAll(slashed, "/", `\\`))
	library := filepath.ToSlash(filepath.Join(dataDir, "library"))
	before, after := map[string]string{}, map[string]string{}
	for name, text := range map[string]struct{ before, after string }{
		"quoted.yaml": {`a: "` + upper + `\\walks\\a.walk"`, `a: "` + library + `\\walks\\a.walk"`},
		"flow.yml":    {"[" + slashed + "/x, '" + old + "']\r\n", "[" + library + "/x, '" + library + "']\r\n"},
		"pairs.yaml":  {"[" + slashed + "," + slashed + "," + slashed + "]", "[" + library + "," + library + "," + library + "]"},
		"draft.json":  {`{"path":"` + upper + `"}`, `{"path":"` + library + `"}`},
		"longer.yaml": {before: "a: " + old + "-other/x\nb: " + old + " old/x\n"},
		"inner.yaml":  {before: "a: /backup" + slashed + "/x\n"},
		"bytes.yaml":  {before: "\xff\r\n  a:   1 # \xc3\x28\n\n"},
		"notes.txt":   {before: old},
	} {
		path := filepath.Join("library", "networks", name)
		before[path], after[path] = text.before, cmp.Or(text.after, text.before)
		write(t, filepath.Join(home, ".niac", path), text.before)
	}
	run(t, dataDir, folders)
	want(t, filepath.Join(home, ".niac"), before)
	want(t, dataDir, after)
}
