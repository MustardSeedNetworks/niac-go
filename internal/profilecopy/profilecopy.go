// SPDX-License-Identifier: BUSL-1.1

// Package profilecopy brings the Windows service's files out of the system
// account's profile. Up to 0.161.0 the service kept its run history, library
// and SSH host keys there, where no command, update or uninstall looks
// (niac-go#3798).
//
// Remove it once every install has been through this release, at the latest at
// v1.0.0.
package profilecopy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.etcd.io/bbolt"
	bbolterrors "go.etcd.io/bbolt/errors"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"

	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

const (
	// noteName is there from before the first file until the service serves. Until
	// then an older release that is put back goes on in the old place, so each
	// start brings the copy up to date with it. The note is a state.
	noteName = "profile-copying.json"
	// markerName says that the service has served from the copy, so that what is
	// deleted there later does not come back. It holds what the old place was like
	// when it was copied. An update that is undone takes both files back with the
	// rest of the directory, and the next one copies again.
	markerName = "profile-copied.json"
	// replacedName holds what the copy would have removed or replaced and did not
	// make itself, or not like that, in a folder for each start.
	replacedName = "profile-copy-replaced"
	// partName is the one file being written. It takes its name only when it is
	// whole, so a file under its own name always is.
	partName = ".profile-copy.part"

	// maxDocument is the largest document whose paths are changed: that takes all
	// of it in memory, and no scenario is near this size.
	maxDocument = 32 << 20

	// spareShare is the part of the files' size, a tenth, that has to be free
	// beside it.
	spareShare = 10

	// historyWait is how long another program may hold the run history.
	historyWait = 2 * time.Second
)

var (
	errNotPlain = errors.New("this is a link or another special file, which the copy does not follow: put the real " +
		"folder or file in its place, then start the service again")
	errNoRoom = errors.New("the disk is too full")
	errInUse  = errors.New("the run history is open in another program")
	// errBoth is not resolved here: the service may have saved something in the data
	// directory as well, and one of the two would be lost.
	errBoth = errors.New("an earlier release has run or saved files since they were copied, so there are two sets of " +
		"data, and only one can be used")
	errTwo = errors.New("there are two run histories, and only one can be used")
)

// The two places in the data directory that the service can be told to keep
// elsewhere.
const (
	Library = "library"
	History = "niac.db"
)

// Folder is one old folder, or one file, and its place in the data directory.
type Folder struct {
	From, To string

	database bool
}

// Result is what a copy did.
type Result struct {
	// Copied is how many files arrived.
	Copied int
	// Kept are the files of the old place that were not brought over, because the
	// data directory has another file of that name.
	Kept []string
	// Aside is the folder with what was in the way of the copy, if anything was: at
	// this start, or at earlier ones, which may have been cut off before they could
	// say so. It is set after an error as well.
	Aside string
	// Gone are files that an earlier start found in the old place and that are no
	// longer there. The data directory may still have them.
	Gone []string
	// Unread is why the old place could not be compared, after the service has
	// served and no longer needs it.
	Unread error
	// Unchanged are documents too large to look for old paths in.
	Unchanged []string
	// Elsewhere are the old places left out because of Copy.Elsewhere.
	Elsewhere []string
}

// Folders are the old places below the account's home and configuration
// directories.
func Folders(home, configDir string) []Folder {
	old := filepath.Join(home, ".niac")
	return []Folder{
		// The whole run history is this one file: bbolt has no journal beside it.
		{From: filepath.Join(old, "niac.db"), To: History, database: true},
		{From: filepath.Join(old, "library"), To: Library},
		{From: filepath.Join(old, "configs"), To: "configs"},
		{From: filepath.Join(configDir, "niac", "ssh-host-keys"), To: "ssh-host-keys"},
	}
}

// Copy is one copy of folders into DataDir.
type Copy struct {
	DataDir string
	Folders []Folder
	// Elsewhere are the places (Library, History) that the service keeps outside
	// DataDir, and which are not copied.
	Elsewhere []string
	// Free is how many bytes the disk of a directory has left.
	Free func(dir string) (int64, error)
}

// state is what a copy has to remember. Files go by their names in the data
// directory.
type state struct {
	// Before are the files that were there before the copy. They are never replaced.
	Before []string
	// Old is what each file of the old place was like whenever a copy began, the
	// latest last. A file with one of these times is the copy's own, since it takes
	// over the old one's; anything else is somebody's work.
	Old map[string][]stamp
}

type stamp struct {
	Size     int64
	Modified time.Time
	// Records sums up what is in the run history. The file itself changes each time
	// the older release starts.
	Records string `json:",omitempty"`
}

// Run makes the copy, and brings it up to date at each start until Served. It
// replaces nothing in the data directory that it did not put there, and changes
// nothing in the old place, which the older release needs if the update is
// undone. The caller holds the instance lock. After an error, or a cancelled ctx,
// the next call goes on where this one stopped.
func (c Copy) Run(ctx context.Context) (Result, error) {
	var result Result
	served, err := isThere(filepath.Join(c.DataDir, markerName))
	if err != nil {
		return result, err
	}
	if served {
		err = c.compare(ctx, &result)
		return result, err
	}
	folders, err := c.toCopy(&result)
	if err != nil {
		return result, err
	}
	// With a note, what the old place no longer has is worth a word.
	if noted, statErr := isThere(filepath.Join(c.DataDir, noteName)); statErr != nil || !noted && len(folders) == 0 {
		return result, statErr
	}
	copier := copier{
		dataDir: c.DataDir, oldPaths: oldPaths(folders), result: &result,
		aside: filepath.Join(c.DataDir, replacedName, time.Now().UTC().Format("20060102T150405.000000000Z")),
	}
	if copier.state, err = copier.begin(ctx, c, folders); err != nil {
		return result, err
	}
	for _, folder := range folders {
		if err = copier.folder(ctx, folder); err != nil {
			if errors.Is(err, errTwo) {
				return result, fmt.Errorf("%w. %s", err, c.wayOut(folder.From, History))
			}
			return result, fmt.Errorf("copy %s to %s: %w", folder.From, c.DataDir, err)
		}
	}
	return result, nil
}

// begin does everything before the first file is copied.
func (c copier) begin(ctx context.Context, whole Copy, folders []Folder) (state, error) {
	// Before anything is written: behind a link are files that are not the copy's.
	for _, folder := range folders {
		if err := c.refuseLinks(ctx, folder); err != nil {
			return c.state, err
		}
	}
	// What a cut left of a large file would count against the room for it.
	err := c.removePart()
	if err != nil {
		return c.state, err
	}
	if c.state, err = c.remember(ctx, whole.Folders); err != nil {
		return c.state, err
	}
	c.result.Gone = whole.gone(c.state.Old)
	replaced := filepath.Join(c.dataDir, replacedName)
	if there, statErr := isThere(replaced); statErr != nil {
		return c.state, statErr
	} else if there {
		c.result.Aside = replaced
	}
	if err = c.checkRoom(ctx, folders, whole.Free); err != nil {
		return c.state, err
	}
	if err = c.writeJSON(ctx, noteName, c.state); err != nil {
		return c.state, err
	}
	for _, folder := range folders {
		if err = c.setGoneAside(ctx, folder); err != nil {
			return c.state, fmt.Errorf("move away what is no longer in %s: %w", folder.From, err)
		}
	}
	return c.state, nil
}

// gone are the files of noted that are no longer in the old place.
func (c Copy) gone(noted map[string][]stamp) []string {
	var names []string
	for _, folder := range c.Folders {
		for name := range noted {
			relative, err := filepath.Rel(folder.To, name)
			if err != nil || !filepath.IsLocal(relative) || slices.Contains(c.Elsewhere, folder.To) {
				continue
			}
			if there, statErr := isThere(filepath.Join(folder.From, relative)); statErr == nil && !there {
				names = append(names, name)
			}
		}
	}
	slices.Sort(names)
	return names
}

func isThere(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// toCopy are the folders that are there and that the service keeps in the data
// directory.
func (c Copy) toCopy(result *Result) ([]Folder, error) {
	var folders []Folder
	for _, folder := range c.Folders {
		switch there, err := exists(folder.From); {
		case err != nil:
			return nil, err
		case !there:
		case slices.Contains(c.Elsewhere, folder.To):
			result.Elsewhere = append(result.Elsewhere, folder.From)
		default:
			folders = append(folders, folder)
		}
	}
	return folders, nil
}

// Served ends the copy once the service serves from the data directory. Without a
// copy there is nothing to end.
func (c Copy) Served(ctx context.Context) error {
	note := filepath.Join(c.DataDir, noteName)
	var copied state
	if err := readJSON(note, &copied); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	for _, name := range c.gone(copied.Old) {
		delete(copied.Old, name)
	}
	if err := (copier{dataDir: c.DataDir}).writeJSON(ctx, markerName, copied.Old); err != nil {
		return err
	}
	return os.Remove(note)
}

// compare fails if an earlier release was put back after the service had served,
// and has saved something. The service needs nothing else of the old place then,
// so what cannot be read there goes to the result and stops nothing.
func (c Copy) compare(ctx context.Context, result *Result) error {
	var copied map[string][]stamp
	started := false
	result.Unread = readJSON(filepath.Join(c.DataDir, markerName), &copied)
	wayOut := c.wayOut(strings.Join(c.oldPlaces(), " and "), "library, configs, ssh-host-keys, niac.db and "+markerName)
	for _, folder := range c.Folders {
		if copied == nil || slices.Contains(c.Elsewhere, folder.To) {
			continue
		}
		if err := oldFiles(ctx, folder, &result.Unread, func(name, path string, now stamp) error {
			was := copied[name]
			if len(was) == 0 || !was[len(was)-1].same(folder, path, now) {
				return fmt.Errorf("%w. %s The first file that differs is %s", errBoth, wayOut, path)
			}
			started = started || folder.database && !was[len(was)-1].Modified.Equal(now.Modified)
			return nil
		}); err != nil {
			return err
		}
	}
	if started { // otherwise somebody has only made room
		result.Gone = c.gone(copied)
	}
	return nil
}

// wayOut says how to keep one of two sets of data. If the installer has put the
// earlier release back, starting the service would start that, which would only
// make another set.
func (c Copy) wayOut(old, copied string) string {
	return fmt.Sprintf(
		"First stop the service, and do not start the earlier release before the last step. To keep what "+
			"is in %s, move %s somewhere else. To keep the earlier release's, move %s out of %s. Then run this release's "+
			"installer again.",
		c.DataDir,
		old,
		copied,
		c.DataDir,
	)
}

// oldPlaces are the directories that hold the old folders.
func (c Copy) oldPlaces() []string {
	var places []string
	for _, folder := range c.Folders {
		if place := filepath.Dir(folder.From); !slices.Contains(places, place) {
			places = append(places, place)
		}
	}
	return places
}

// same reports whether the old file at path, which is like now, is still what it
// was.
func (s stamp) same(folder Folder, path string, now stamp) bool {
	if s.Size == now.Size && s.Modified.Equal(now.Modified) {
		return true
	}
	return folder.database && s.Records != "" && s.Records == records(path)
}

// records sums up what the run history at path holds, and is empty if it cannot
// be read. A damaged file may not end a service that only compares.
func records(path string) string {
	found := ""
	if err := storage.ReadDamaged(func() error {
		found = readRecords(path)
		return nil
	}); err != nil {
		return ""
	}
	return found
}

func readRecords(path string) string {
	db, err := bbolt.Open(path, 0, &bbolt.Options{ReadOnly: true, Timeout: historyWait})
	if err != nil {
		return ""
	}
	defer func() { _ = db.Close() }()
	sum := sha256.New()
	add := func(key, value []byte) error {
		_, addErr := fmt.Fprintf(sum, "%d %d %s%s", len(key), len(value), key, value)
		return addErr
	}
	if err = db.View(func(tx *bbolt.Tx) error {
		return tx.ForEach(func(name []byte, bucket *bbolt.Bucket) error {
			return errors.Join(add(name, nil), bucket.ForEach(add))
		})
	}); err != nil {
		return ""
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// oldFiles calls visit for each file that is in folder's old place, with the name
// it has in the data directory. With unread, what cannot be read goes there and is
// passed over.
func oldFiles(
	ctx context.Context, folder Folder, unread *error, visit func(name, path string, now stamp) error,
) error {
	return filepath.WalkDir(folder.From, func(path string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil || errors.Is(err, fs.ErrNotExist) {
			return ctx.Err()
		}
		var info fs.FileInfo
		if err == nil && entry.Type().IsRegular() {
			info, err = entry.Info()
		}
		if err != nil && unread != nil {
			*unread = err
			return nil
		}
		if err != nil || info == nil {
			return err
		}
		relative, err := filepath.Rel(folder.From, path)
		if err != nil {
			return err
		}
		now := stamp{Size: info.Size(), Modified: info.ModTime().UTC()}
		return visit(filepath.Join(folder.To, relative), path, now)
	})
}

func readJSON(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}

// exists reports whether path is there, and fails if the folder that holds it is
// a link: what is behind a broken one would count as missing.
func exists(path string) (bool, error) {
	parent := filepath.Dir(path)
	switch info, err := os.Lstat(parent); {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	case !info.IsDir():
		return false, fmt.Errorf("%s: %w", parent, errNotPlain)
	}
	return isThere(path)
}

type copier struct {
	dataDir  string
	oldPaths []oldPath
	result   *Result
	state    state
	// aside is this start's folder below replacedName.
	aside string
}

// remember is what an earlier start noted, or else what is there now.
func (c copier) remember(ctx context.Context, folders []Folder) (state, error) {
	var found state
	err := readJSON(filepath.Join(c.dataDir, noteName), &found)
	switch {
	case err == nil:
		// One that was moved away since is the copy's to make.
		found.Before = slices.DeleteFunc(found.Before, func(name string) bool {
			_, gone := os.Lstat(filepath.Join(c.dataDir, name))
			return errors.Is(gone, fs.ErrNotExist)
		})
	case !errors.Is(err, fs.ErrNotExist):
		return found, err
	default:
		for _, folder := range folders {
			if err = c.files(ctx, folder, func(name string, _ fs.DirEntry) error {
				found.Before = append(found.Before, name)
				return nil
			}); err != nil {
				return found, err
			}
		}
	}
	if found.Old == nil {
		found.Old = map[string][]stamp{}
	}
	for _, folder := range folders {
		if err = oldFiles(ctx, folder, nil, func(name, path string, now stamp) error {
			if folder.database {
				now.Records = records(path)
			}
			if was := found.Old[name]; len(was) == 0 || !was[len(was)-1].Modified.Equal(now.Modified) ||
				was[len(was)-1].Size != now.Size {
				found.Old[name] = append(was, now)
			}
			return nil
		}); err != nil {
			return found, err
		}
	}
	return found, nil
}

func (c copier) writeJSON(ctx context.Context, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.write(ctx, filepath.Join(c.dataDir, name), bytes.NewReader(data), time.Now())
}

// files calls visit for each file in folder's new place, by its name in the data
// directory.
func (c copier) files(ctx context.Context, folder Folder, visit func(name string, entry fs.DirEntry) error) error {
	return filepath.WalkDir(filepath.Join(c.dataDir, folder.To), func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err = errors.Join(err, ctx.Err()); err != nil || entry.IsDir() {
			return err
		}
		name, err := filepath.Rel(c.dataDir, path)
		if err != nil {
			return err
		}
		return visit(name, entry)
	})
}

// refuseLinks fails if folder's new place is a link or has one in it.
func (c copier) refuseLinks(ctx context.Context, folder Folder) error {
	return c.files(ctx, folder, func(name string, entry fs.DirEntry) error {
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s: %w", filepath.Join(c.dataDir, name), errNotPlain)
		}
		return nil
	})
}

// setGoneAside sets aside what an earlier start copied and the older release has
// deleted or renamed since. The run history stays: it may be the only one left.
func (c copier) setGoneAside(ctx context.Context, folder Folder) error {
	if folder.database {
		return nil
	}
	return c.files(ctx, folder, func(name string, _ fs.DirEntry) error {
		relative, err := filepath.Rel(folder.To, name)
		if err != nil || len(c.state.Old[name]) == 0 || c.wasThere(name) {
			return err
		}
		if _, err = os.Lstat(filepath.Join(folder.From, relative)); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return c.setAside(name)
	})
}

// asCopied reports whether name is still as the copy made it. The service may
// have opened the run history before it failed, which changes the file and not
// what is in it.
func (c copier) asCopied(name string) (bool, error) {
	path := filepath.Join(c.dataDir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	now := ""
	return slices.ContainsFunc(c.state.Old[name], func(old stamp) bool {
		if old.Modified.Equal(info.ModTime()) {
			return true
		}
		if old.Records != "" && now == "" {
			now = records(path)
		}
		return old.Records != "" && old.Records == now
	}), nil
}

// setAside moves name out of the way of the copy.
func (c copier) setAside(name string) error {
	aside := filepath.Join(c.aside, name)
	if err := os.MkdirAll(filepath.Dir(aside), 0o700); err != nil {
		return err
	}
	c.result.Aside = c.aside
	return os.Rename(filepath.Join(c.dataDir, name), aside)
}

// wasThere reports whether name was there before the copy. It compares without
// case, as Windows does.
func (c copier) wasThere(name string) bool {
	return slices.ContainsFunc(c.state.Before, func(one string) bool { return strings.EqualFold(one, name) })
}

// checkRoom refuses a copy the disk has no room for, or that a link is in the way
// of, before the first file.
func (c copier) checkRoom(ctx context.Context, folders []Folder, free func(string) (int64, error)) error {
	var need int64
	for _, folder := range folders {
		err := c.walk(ctx, folder, func(_, name string, entry fs.DirEntry) error {
			if entry.IsDir() {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			there, err := os.Lstat(filepath.Join(c.dataDir, name))
			// One that changed is written anew beside the copy that it replaces.
			if err != nil || !there.ModTime().Equal(info.ModTime()) && !c.wasThere(name) {
				need += info.Size()
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	left, err := free(c.dataDir)
	if err != nil {
		return fmt.Errorf("look how much room the disk of %s has: %w", c.dataDir, err)
	}
	need += need / spareShare
	if need > left {
		const mib = 1 << 20
		return fmt.Errorf("%w: copying them to %s takes %d MB and only %d MB are free, so free at least %d MB "+
			"and start the service again", errNoRoom, c.dataDir, need/mib+1, left/mib, (need-left)/mib+1)
	}
	return nil
}

// walk calls visit for every file and directory in folder, with its place in the
// data directory, and fails at anything else.
func (c copier) walk(
	ctx context.Context, folder Folder, visit func(from, name string, entry fs.DirEntry) error,
) error {
	return filepath.WalkDir(folder.From, func(path string, entry fs.DirEntry, err error) error {
		if err = errors.Join(err, ctx.Err()); err != nil {
			return err
		}
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return fmt.Errorf("%s: %w", path, errNotPlain)
		}
		relative, err := filepath.Rel(folder.From, path)
		if err != nil {
			return err
		}
		return visit(path, filepath.Join(folder.To, relative), entry)
	})
}

func (c copier) folder(ctx context.Context, folder Folder) error {
	return c.walk(ctx, folder, func(from, name string, entry fs.DirEntry) error {
		switch {
		case entry.IsDir():
			return os.MkdirAll(filepath.Join(c.dataDir, name), 0o700)
		case folder.database:
			return whileUnused(from, func() error { return c.history(ctx, from, name) })
		default:
			same, err := c.file(ctx, from, name)
			if err == nil && !same {
				c.result.Kept = append(c.result.Kept, from)
			}
			return err
		}
	})
}

// history copies the run history. The service would open another one at its new
// place and show that alone, so then it does not start.
func (c copier) history(ctx context.Context, from, name string) error {
	same, err := c.file(ctx, from, name)
	if err == nil && !same {
		err = errTwo
	}
	return err
}

// whileUnused runs copyIt with the database locked against writing, or fails if
// another process has it open. One that bbolt finds damaged, or that is empty, is
// copied as it is: whoever opens it next says so.
func whileUnused(path string, copyIt func() error) error {
	if info, err := os.Lstat(path); err != nil {
		return err
	} else if info.Size() == 0 {
		return copyIt()
	}
	var db *bbolt.DB
	err := storage.ReadDamaged(func() error {
		var openErr error
		db, openErr = bbolt.Open(path, 0, &bbolt.Options{ReadOnly: true, Timeout: historyWait})
		return openErr
	})
	switch {
	case err == nil:
		return errors.Join(copyIt(), db.Close())
	case errors.Is(err, bbolterrors.ErrInvalid), errors.Is(err, bbolterrors.ErrVersionMismatch),
		errors.Is(err, bbolterrors.ErrChecksum):
		return copyIt()
	case errors.Is(err, bbolterrors.ErrTimeout):
		return fmt.Errorf("%w: close %s there and start the service again", errInUse, path)
	default:
		return fmt.Errorf("open the run history %s: %w. If the file is damaged, move it to another folder and "+
			"start the service again", path, err)
	}
}

// file copies one file unless its place was taken before the copy. It reports whether the place
// now has the same content.
func (c copier) file(ctx context.Context, from, name string) (bool, error) {
	file, err := open(from)
	if err != nil {
		return false, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return false, err
	}
	content, err := c.content(file, from, info.Size())
	if err != nil {
		return false, fmt.Errorf("read %s: %w", from, err)
	}
	to := filepath.Join(c.dataDir, name)
	same, err := holds(to, content)
	if !errors.Is(err, fs.ErrNotExist) {
		if same || err != nil || c.wasThere(name) {
			return same, err
		}
		var unchanged bool
		if unchanged, err = c.asCopied(name); err == nil && !unchanged {
			err = c.setAside(name)
		}
		if err != nil {
			return false, err
		}
	}
	if _, err = content.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	if err = c.write(ctx, to, content, info.ModTime()); err != nil {
		return false, fmt.Errorf("copy %s: %w", from, err)
	}
	c.result.Copied++
	return true, nil
}

// open opens a file and follows no link that leads out of its directory.
func open(path string) (*os.File, error) {
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	file, err := dir.Open(filepath.Base(path))
	if err != nil {
		return nil, fmt.Errorf("in %s: %w", dir.Name(), err)
	}
	return file, nil
}

// content is what file becomes in the data directory. A saved scenario may name
// its walk files by their whole path, and one outside the library is refused.
func (c copier) content(file *os.File, path string, size int64) (io.ReadSeeker, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yaml", ".yml", ".json":
	default:
		return file, nil
	}
	if size > maxDocument {
		c.result.Unchanged = append(c.result.Unchanged, path)
		return file, nil
	}
	text, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	for _, old := range c.oldPaths {
		// Twice, since two paths can share the one character between them.
		text = old.pattern.ReplaceAll(text, old.replacement(c.dataDir))
		text = old.pattern.ReplaceAll(text, old.replacement(c.dataDir))
	}
	return bytes.NewReader(text), nil
}

func (c copier) removePart() error {
	err := os.Remove(filepath.Join(c.dataDir, partName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// write puts content at path, private to the system and administrators whatever
// the old file admitted, and on the disk before it takes its name.
func (c copier) write(ctx context.Context, path string, content io.Reader, modified time.Time) error {
	if err := c.removePart(); err != nil {
		return err
	}
	part := filepath.Join(c.dataDir, partName)
	file, err := securedir.CreateFile(part, []string{c.dataDir})
	if err != nil {
		return err
	}
	_, err = io.Copy(file, readerFunc(func(p []byte) (int, error) {
		if stopped := ctx.Err(); stopped != nil {
			return 0, stopped // a long file, and the service is asked to stop
		}
		return content.Read(p)
	}))
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	if err = os.Chtimes(part, time.Time{}, modified); err != nil {
		return err
	}
	return os.Rename(part, path)
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// holds reports whether path has exactly content.
func holds(path string, content io.Reader) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false, err
	}
	file, err := open(path)
	if err != nil {
		return false, err
	}
	defer func() { _ = file.Close() }()
	const block = 64 << 10
	ours, theirs := make([]byte, block), make([]byte, block)
	for {
		n, oursErr := io.ReadFull(file, ours)
		m, theirsErr := io.ReadFull(content, theirs)
		if !bytes.Equal(ours[:n], theirs[:m]) {
			return false, nil
		}
		if oursErr != nil || theirsErr != nil {
			return ended(oursErr) && ended(theirsErr), errors.Join(failure(oursErr), failure(theirsErr))
		}
	}
}

func ended(err error) bool { return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) }

func failure(err error) error {
	if ended(err) {
		return nil
	}
	return err
}

// oldPath finds one old folder's path in a document.
type oldPath struct {
	pattern *regexp.Regexp
	to      string
}

func oldPaths(folders []Folder) []oldPath {
	found := make([]oldPath, 0, len(folders))
	for _, folder := range folders {
		parts := strings.Split(filepath.ToSlash(folder.From), "/")
		for i, part := range parts {
			parts[i] = regexp.QuoteMeta(part)
		}
		// The whole path and nothing that only begins like it. Quoted text doubles
		// a backslash, and Windows ignores case.
		pattern := `(?im)(^|[^\pL\pN\\/])` + strings.Join(parts, `[\\/]+`) + `([^\pL\pN._ ~$-]|$)`
		found = append(found, oldPath{pattern: regexp.MustCompile(pattern), to: folder.To})
	}
	return found
}

// replacement writes the path with slashes, which need no escaping in any
// quoting and which Windows takes as well.
func (p oldPath) replacement(dataDir string) []byte {
	path := filepath.ToSlash(filepath.Join(dataDir, p.to))
	return []byte("${1}" + strings.ReplaceAll(path, "$", "$$") + "${2}")
}
