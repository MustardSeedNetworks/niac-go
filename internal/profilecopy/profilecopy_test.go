// SPDX-License-Identifier: BUSL-1.1

package profilecopy_test

import (
	"bytes"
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
	"strconv"
	"strings"
	"testing"
	"time"

	"go.etcd.io/bbolt"

	"github.com/MustardSeedNetworks/niac-go/internal/profilecopy"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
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
	made := copyOf(dataDir, folders)
	result, err := made.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err = made.Served(t.Context()); err != nil {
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

// cutAfter is a context that ends after some looks at it, each of which is one
// step of the copy.
type cutAfter struct {
	context.Context

	steps *int
}

func (c cutAfter) Err() error {
	if *c.steps--; *c.steps < 0 {
		return context.Canceled
	}
	return nil
}

// older is what the older release does once it is put back: it saves, renames and
// deletes.
func older(t *testing.T, home string) {
	t.Helper()
	old := filepath.Join(home, ".niac")
	write(t, filepath.Join(old, "niac.db"), "longer "+history())
	write(t, filepath.Join(old, scenario), "devices: [changed]\n")
	if err := os.Rename(filepath.Join(old, "library/walks/a.walk"), filepath.Join(old, "library/b.walk")); err != nil {
		t.Fatal(err)
	}
	// The second one has a namesake in the data directory that was there before.
	for _, name := range []string{"config/niac/ssh-host-keys/1.key", ".niac/configs/inline.yaml"} {
		if err := os.Remove(filepath.Join(home, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// wantOlder checks that the data directory has what older left, and nothing that
// it deleted, beside the operator's own files.
func wantOlder(t *testing.T, dataDir string) {
	t.Helper()
	files := map[string]string{
		"niac.db": "longer " + history(), scenario: "devices: [changed]\n", "library/b.walk": "walk",
		"configs/inline.yaml": "his own", "library/his.yaml": "his own",
	}
	want(t, dataDir, files)
	for _, name := range []string{"library/walks/a.walk", "ssh-host-keys/1.key", "profile-copying.json", ".profile-copy.part"} {
		if _, err := os.Lstat(filepath.Join(dataDir, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: %v; want it gone", name, err)
		}
	}
}

func withHisOwn(t *testing.T) (string, string, []profilecopy.Folder) {
	t.Helper()
	dataDir, home, folders := oldService(t)
	write(t, filepath.Join(dataDir, "configs/inline.yaml"), "his own")
	write(t, filepath.Join(dataDir, "library/his.yaml"), "his own")
	return dataDir, home, folders
}

// When an installation by hand fails, the older release is put back and goes on in
// the old place, but what the failed start copied stays. So the old place counts
// until the service has served, wherever the copy ended.
func TestACopyThatWasNotServedFollowsTheOldPlace(t *testing.T) {
	for steps, whole := 0, false; !whole; steps++ {
		dataDir, home, folders := withHisOwn(t)
		left := steps
		_, err := copyOf(dataDir, folders).Run(cutAfter{t.Context(), &left})
		if whole = err == nil; !whole && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		older(t, home)
		left = steps // cut the next one at the same place as well
		_, err = copyOf(dataDir, folders).Run(cutAfter{t.Context(), &left})
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		run(t, dataDir, folders)
		wantOlder(t, dataDir)
		if t.Failed() {
			t.Fatalf("after a cut at step %d", steps)
		}
	}
}

// Beside the copy that it replaces, a changed file needs room of its own.
func TestAFullDiskOnTheNextStart(t *testing.T) {
	dataDir, home, folders := withHisOwn(t)
	full := copyOf(dataDir, folders)
	full.Free = func(string) (int64, error) { return 1 << 10, nil }
	if _, err := full.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "too full") {
		t.Fatalf("Run = %v; want the disk too full", err)
	}
	if _, err := copyOf(dataDir, folders).Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := full.Run(t.Context()); err != nil {
		t.Errorf("with nothing to copy, Run = %v", err)
	}
	older(t, home)
	if _, err := full.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "too full") {
		t.Errorf("Run = %v; want the disk too full", err)
	}
	run(t, dataDir, folders)
	wantOlder(t, dataDir)
}

// The installer can fail after the service has served. The older release goes on,
// and neither set of data may be passed over.
func TestAnOlderReleaseThatWentOnAfterwardsIsNoticed(t *testing.T) {
	for name, change := range map[string]string{
		"changed": ".niac/niac.db", "new": ".niac/library/networks/new.yaml", "a new key": "config/niac/ssh-host-keys/2.key",
	} {
		t.Run(name, func(t *testing.T) {
			dataDir, home, folders := oldService(t)
			run(t, dataDir, folders)
			if result := run(t, dataDir, folders); result.Copied != 0 {
				t.Errorf("copied %d files again", result.Copied)
			}
			write(t, filepath.Join(dataDir, scenario), "saved by the new release")
			path := filepath.Join(home, change)
			write(t, path, "saved by the older release")
			_, err := copyOf(dataDir, folders).Run(t.Context())
			for _, named := range []string{path, dataDir} {
				if err == nil || !strings.Contains(err.Error(), named) {
					t.Fatalf("Run = %v; want %s named", err, named)
				}
			}
			want(t, dataDir, map[string]string{scenario: "saved by the new release"})
			want(t, home, map[string]string{change: "saved by the older release"})
		})
	}
}

// opened is a start that opens the run history, and saves a run in it unless name
// is empty.
func opened(t *testing.T, path, name string) {
	t.Helper()
	store, err := storage.Open(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if name != "" {
		if err = store.AddRun(storage.RunRecord{ConfigName: name}); err != nil {
			t.Fatal(err)
		}
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
}

// Starting the older release changes the file of the run history, and saves nothing.
func TestAnOlderReleaseThatOnlyStartedIsNoReasonToStop(t *testing.T) {
	dataDir, home, folders := oldService(t)
	path := filepath.Join(home, ".niac", "niac.db")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	opened(t, path, "first")
	run(t, dataDir, folders)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	opened(t, path, "")
	if after, readErr := os.ReadFile(path); readErr != nil || bytes.Equal(before, after) {
		t.Fatalf("a start did not change the file (%v), so this shows nothing", readErr)
	}
	run(t, dataDir, folders)
	if err = os.Remove(filepath.Join(home, ".niac", scenario)); err != nil {
		t.Fatal(err)
	}
	if result := run(t, dataDir, folders); !slices.Equal(result.Gone, []string{filepath.FromSlash(scenario)}) {
		t.Errorf("gone = %v; want %s, which is still in the data directory", result.Gone, scenario)
	}
	opened(t, path, "second")
	if _, err = copyOf(dataDir, folders).Run(t.Context()); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("Run = %v; want the run history named", err)
	}
}

// In a damaged run history bbolt does not always return an error. The service goes
// on, or stops with a message that names the file.
func TestADamagedRunHistoryDoesNotEndTheService(t *testing.T) {
	page := os.Getpagesize() // bbolt's, which differs between machines
	for name, test := range map[string]struct {
		damage           func(data []byte) []byte
		noticed, refused bool
	}{
		"later pages are overwritten": {noticed: true, damage: func(data []byte) []byte {
			copy(data[2*page:], bytes.Repeat([]byte{0xff}, len(data)))
			return data
		}},
		"later pages are zeros": {noticed: true, damage: func(data []byte) []byte {
			clear(data[2*page:])
			return data
		}},
		// These two pages are whole, and name others that are no longer there.
		"only the first two pages are left": {noticed: true, damage: func(data []byte) []byte {
			return data[:2*page]
		}},
		"one and a half pages are left": {noticed: true, refused: true, damage: func(data []byte) []byte {
			return data[:page+page/2]
		}},
	} {
		t.Run(name, func(t *testing.T) {
			dataDir, home, folders := oldService(t)
			path := filepath.Join(home, ".niac", "niac.db")
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			for range 40 {
				opened(t, path, strings.Repeat("a run ", 200))
			}
			run(t, dataDir, folders)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			damaged := string(test.damage(data))
			write(t, path, damaged)
			wantNamed(t, copyOf(dataDir, folders), path, test.noticed)
			moveAway(t, dataDir, "niac.db", "profile-copied.json") // as if it had never served
			wantNamed(t, copyOf(dataDir, folders), path, test.refused)
			if !test.refused {
				want(t, dataDir, map[string]string{"niac.db": damaged})
			}
		})
	}
}

// wantNamed runs made, which has to fail with path in the message if fails is set.
func wantNamed(t *testing.T, made profilecopy.Copy, path string, fails bool) {
	t.Helper()
	_, err := made.Run(t.Context())
	if (err != nil) != fails || fails && !strings.Contains(err.Error(), path) {
		t.Errorf("Run = %v; want an error that names %s: %t", err, path, fails)
	}
}

// What was gone when the service first served has been reported by then.
func TestWhatWasGoneBeforeTheServiceServedIsNotReportedAgain(t *testing.T) {
	dataDir, home, folders := oldService(t)
	path := filepath.Join(home, ".niac", "niac.db")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	opened(t, path, "first")
	if _, err := copyOf(dataDir, folders).Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(home, ".niac", scenario)); err != nil {
		t.Fatal(err)
	}
	if result := run(t, dataDir, folders); !slices.Equal(result.Gone, []string{filepath.FromSlash(scenario)}) {
		t.Fatalf("gone = %v; want %s", result.Gone, scenario)
	}
	opened(t, path, "")
	if result := run(t, dataDir, folders); len(result.Gone) != 0 {
		t.Errorf("gone = %v; want nothing", result.Gone)
	}
}

// Once the service has served, it needs nothing of the old place.
func TestAnOldPlaceThatCannotBeReadIsNoReasonToStop(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder this account may not read")
	}
	dataDir, home, folders := oldService(t)
	run(t, dataDir, folders)
	path := filepath.Join(home, ".niac", "library", "walks")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
	if result := run(t, dataDir, folders); !errors.Is(result.Unread, fs.ErrPermission) {
		t.Errorf("unread = %v; want the folder that cannot be read", result.Unread)
	}
	write(t, filepath.Join(home, ".niac", scenario), "saved by the older release")
	if _, err := copyOf(dataDir, folders).Run(t.Context()); err == nil {
		t.Error("a difference beside it was passed over")
	}
}

func TestADamagedMarkIsNoReasonToStop(t *testing.T) {
	dataDir, _, folders := oldService(t)
	run(t, dataDir, folders)
	write(t, filepath.Join(dataDir, "profile-copied.json"), "{")
	write(t, filepath.Join(dataDir, scenario), "saved since")
	if result := run(t, dataDir, folders); result.Unread == nil || result.Copied != 0 {
		t.Errorf("result = %+v; want the mark unread and nothing copied", result)
	}
	want(t, dataDir, map[string]string{scenario: "saved since"})
}

// Between two attempts somebody can work in the data directory as well. What is not
// as the copy made it goes to a folder of its own, and what was never the copy's
// stays.
func TestWhatSomebodyPutThereBetweenTwoStartsIsKept(t *testing.T) {
	dataDir, home, folders := oldService(t)
	const gone = "library/networks/gone.yaml"
	write(t, filepath.Join(home, ".niac", gone), "devices: []\n")
	write(t, filepath.Join(home, ".niac/library/networks/plain.yaml"), "devices: []\n")
	if _, err := copyOf(dataDir, folders).Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dataDir, "library/new.yaml"), "his own")
	write(t, filepath.Join(dataDir, scenario), "his change")
	write(t, filepath.Join(dataDir, gone), "his change of one that goes")
	write(t, filepath.Join(dataDir, "niac.db"), "his run history")
	// All of this takes less than a tick of Linux's clock for files.
	for _, name := range []string{scenario, gone, "niac.db"} {
		if err := os.Chtimes(filepath.Join(dataDir, name), time.Time{}, time.Now().Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(home, ".niac", scenario), "devices: [changed]\n")
	write(t, filepath.Join(home, ".niac/library/networks/plain.yaml"), "devices: [changed]\n")
	if err := os.Remove(filepath.Join(home, ".niac", gone)); err != nil {
		t.Fatal(err)
	}
	result, err := copyOf(dataDir, folders).Run(t.Context())
	if err != nil || !slices.Equal(result.Gone, []string{filepath.FromSlash(gone)}) {
		t.Fatalf("Run = %+v, %v; want %s gone", result, err, gone)
	}
	// Files that a cut kept from being reported are found by the next start.
	replaced := filepath.Join(dataDir, "profile-copy-replaced")
	if again := run(t, dataDir, folders); again.Aside != replaced {
		t.Errorf("the next start says %q; want %s and nothing more moved", again.Aside, replaced)
	}
	want(t, dataDir, map[string]string{
		"library/new.yaml": "his own", scenario: "devices: [changed]\n", "niac.db": history(),
		"library/networks/plain.yaml": "devices: [changed]\n",
	})
	if filepath.Dir(result.Aside) != replaced {
		t.Fatalf("aside = %q", result.Aside)
	}
	want(t, result.Aside, map[string]string{
		scenario: "his change", gone: "his change of one that goes", "niac.db": "his run history",
	})
	for _, name := range []string{filepath.Join(result.Aside, "library/networks/plain.yaml"), filepath.Join(dataDir, gone)} {
		if _, err = os.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: %v; want it not there", name, err)
		}
	}
}

// A start that fails after it has opened the run history leaves the file changed
// and what is in it as it was. Each of several starts would keep one more.
func TestAFailedStartKeepsNoRunHistoryOfItsOwn(t *testing.T) {
	dataDir, home, folders := oldService(t)
	path := filepath.Join(home, ".niac", "niac.db")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	opened(t, path, "first")
	for range 3 {
		result, err := copyOf(dataDir, folders).Run(t.Context())
		if err != nil || result.Aside != "" {
			t.Fatalf("Run = %+v, %v; want nothing set aside", result, err)
		}
		opened(t, filepath.Join(dataDir, "niac.db"), "")
	}
	opened(t, filepath.Join(dataDir, "niac.db"), "a run that only this one has")
	if result := run(t, dataDir, folders); result.Aside == "" {
		t.Error("a run history with another run was replaced")
	}
}

// twoSets is a service that has served, and an earlier release that has saved
// something since.
func twoSets(t *testing.T) (string, string, []profilecopy.Folder) {
	t.Helper()
	dataDir, home, folders := oldService(t)
	run(t, dataDir, folders)
	write(t, filepath.Join(dataDir, scenario), "saved by the new release")
	write(t, filepath.Join(home, ".niac", scenario), "devices: [changed]\n")
	return dataDir, home, folders
}

func moveAway(t *testing.T, from string, names ...string) {
	t.Helper()
	away := t.TempDir()
	for i, name := range names {
		if err := os.Rename(filepath.Join(from, name), filepath.Join(away, strconv.Itoa(i))); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTheMessageNamesBothSetsAndTheWayOut(t *testing.T) {
	dataDir, home, folders := twoSets(t)
	_, err := copyOf(dataDir, folders).Run(t.Context())
	for _, named := range []string{
		"has run or saved files", "First stop the service, and do not start the earlier release",
		"move " + filepath.Join(home, ".niac") + " and " + filepath.Join(home, "config", "niac") + " somewhere else",
		"move library, configs, ssh-host-keys, niac.db and profile-copied.json out of " + dataDir,
		"run this release's installer again",
	} {
		if err == nil || !strings.Contains(err.Error(), named) {
			t.Errorf("Run = %v; want %q in it", err, named)
		}
	}
}

// If the earlier release is started all the same before the last step, it makes a
// new run history in the old place. That is noticed, and nothing is lost.
func TestTheNewSetCanBeKept(t *testing.T) {
	dataDir, home, folders := twoSets(t)
	kept := map[string]string{scenario: "saved by the new release", "niac.db": history()}
	moveAway(t, home, ".niac", "config/niac")
	write(t, filepath.Join(home, ".niac", "niac.db"), "a new one")
	if _, err := copyOf(dataDir, folders).Run(t.Context()); err == nil {
		t.Error("the run history that the earlier release began was passed over")
	}
	want(t, dataDir, kept)
	moveAway(t, home, ".niac")
	run(t, dataDir, folders)
	want(t, dataDir, kept)
}

func TestTheOldSetCanBeKept(t *testing.T) {
	dataDir, home, folders := twoSets(t)
	moveAway(t, dataDir, "library", "configs", "ssh-host-keys", "niac.db", "profile-copied.json")
	write(t, filepath.Join(home, ".niac", "niac.db"), "longer "+history()) // started in between
	run(t, dataDir, folders)
	want(t, dataDir, map[string]string{scenario: "devices: [changed]\n", "niac.db": "longer " + history()})
}

// Deleting old files to make room is no reason to stop.
func TestOldFilesMayBeDeletedAfterwards(t *testing.T) {
	dataDir, home, folders := oldService(t)
	run(t, dataDir, folders)
	if err := os.Remove(filepath.Join(home, ".niac", "niac.db")); err != nil {
		t.Fatal(err)
	}
	if result := run(t, dataDir, folders); len(result.Gone) != 0 {
		t.Errorf("gone = %v; no earlier release has run", result.Gone)
	}
	want(t, dataDir, map[string]string{"niac.db": history()})
}

// Half a library may not look like all of it.
func TestAnOldPlaceThatGoesBeforeTheCopyIsWholeIsNamed(t *testing.T) {
	dataDir, home, folders := oldService(t)
	write(t, filepath.Join(dataDir, "ssh-host-keys"), "a file in the way")
	if _, err := copyOf(dataDir, folders).Run(t.Context()); err == nil {
		t.Fatal("a copy that could not be made passed")
	}
	if err := os.Remove(filepath.Join(dataDir, "ssh-host-keys")); err != nil {
		t.Fatal(err)
	}
	moveAway(t, home, ".niac", "config/niac")
	result := run(t, dataDir, folders)
	all := []string{
		filepath.Join(
			"configs",
			"inline.yaml",
		),
		filepath.FromSlash(scenario),
		filepath.Join("library", "walks", "a.walk"),
		"niac.db",
		filepath.Join("ssh-host-keys", "1.key"),
	}
	if !slices.Equal(result.Gone, all) {
		t.Errorf("gone = %v; want %v", result.Gone, all)
	}
	want(t, dataDir, map[string]string{"niac.db": history(), "configs/inline.yaml": "devices: []\n"})
	if again := run(t, dataDir, folders); len(again.Gone) != 0 {
		t.Errorf("gone = %v; want nothing more to say once it has served", again.Gone)
	}
}

// The service can be told to keep its run history elsewhere at the first start and
// not at the next. The one in the data directory was there before both.
func TestARunHistoryFromBeforeIsNeverReplaced(t *testing.T) {
	dataDir, home, folders := oldService(t)
	write(t, filepath.Join(dataDir, "niac.db"), "his own")
	first := copyOf(dataDir, folders)
	first.Elsewhere = []string{profilecopy.History}
	if _, err := first.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := copyOf(dataDir, folders).Run(t.Context()); err == nil ||
		!strings.Contains(err.Error(), "two run histories") {
		t.Errorf("Run = %v; want both run histories named", err)
	}
	want(t, dataDir, map[string]string{"niac.db": "his own"})
	// Once it is moved away, the copy makes one of its own, and replaces that.
	if err := os.Remove(filepath.Join(dataDir, "niac.db")); err != nil {
		t.Fatal(err)
	}
	if _, err := copyOf(dataDir, folders).Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, ".niac", "niac.db"), "longer "+history())
	run(t, dataDir, folders)
	want(t, dataDir, map[string]string{"niac.db": "longer " + history()})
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
	for _, path := range []string{"two run histories", filepath.Join(home, ".niac", "niac.db"), "niac.db out of " + dataDir} {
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

// Behind a link in the new place are files that are not the copy's to replace.
func TestALinkInTheNewPlaceIsRefused(t *testing.T) {
	for _, name := range []string{"library", "library/networks", scenario, "niac.db", "ssh-host-keys"} {
		for _, again := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s again %t", name, again), func(t *testing.T) { refusesNewLink(t, name, again) })
		}
	}
}

func refusesNewLink(t *testing.T, name string, again bool) {
	t.Helper()
	dataDir, _, folders := oldService(t)
	if again {
		if _, err := copyOf(dataDir, folders).Run(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	path, elsewhere := filepath.Join(dataDir, name), t.TempDir()
	his := map[string]string{
		"file": "his own", "dir/networks/office.yaml": "his own", "dir/office.yaml": "his own", "dir/1.key": "his own",
	}
	for one, content := range his {
		write(t, filepath.Join(elsewhere, one), content)
	}
	target := "dir"
	if filepath.Ext(name) != "" {
		target = "file"
	}
	if err := errors.Join(os.RemoveAll(path), os.MkdirAll(filepath.Dir(path), 0o700)); err != nil {
		t.Fatal(err)
	}
	link(t, filepath.Join(elsewhere, target), path)
	_, err := copyOf(dataDir, folders).Run(t.Context())
	if err == nil || !strings.Contains(err.Error(), path+": this is a link") {
		t.Errorf("Run = %v; want %s named", err, path)
	}
	want(t, elsewhere, his)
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
