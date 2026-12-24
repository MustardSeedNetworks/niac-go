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
	// partName is the one file being written. It takes its name only when it is
	// whole, so a file under its own name always is.
	partName = ".profile-copy.part"

	// maxDocument is the largest document whose paths are changed: that takes all
	// of it in memory, and no scenario is near this size.
	maxDocument = 32 << 20

	// spareShare is the part of the files' size, a tenth, that has to be free
	// beside it.
	spareShare = 10
)

var (
	errNotPlain = errors.New("this is a link or another special file, which the copy does not follow: put the real " +
		"folder or file in its place, then start the service again")
	errNoRoom = errors.New("the disk is too full")
	errInUse  = errors.New("the run history is open in another program")
	// errBoth is not resolved here: the service may have saved something in the data
	// directory as well, and one of the two would be lost.
	errBoth = errors.New("an earlier release has saved files since they were copied, so there are two sets of data, " +
		"and only one can be used. To keep the set in the data directory, move the old folder somewhere else. To " +
		"keep the old folder's, move library, configs, ssh-host-keys, niac.db and " + markerName + " out of the data " +
		"directory. Then start the service again")
	errTwo = errors.New("there are two run histories, and only one can be used: move the one you do not need " +
		"to another folder, then start the service again")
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

// state is what a copy has to remember.
type state struct {
	// Before are the files of the data directory, by their names in it, that were
	// there before the copy. They are never replaced.
	Before []string
	// Old are the files of the old place as they were when the copy began.
	Old map[string]stamp
}

type stamp struct {
	Size     int64
	Modified time.Time
}

// Run makes the copy, and brings it up to date at each start until Served. It
// replaces nothing in the data directory that it did not put there, and changes
// nothing in the old place, which the older release needs if the update is
// undone. The caller holds the instance lock. After an error, or a cancelled ctx,
// the next call goes on where this one stopped.
func (c Copy) Run(ctx context.Context) (Result, error) {
	var result Result
	switch served, err := c.served(ctx); {
	case err != nil:
		return result, err
	case served:
		return result, nil
	}
	var folders []Folder
	for _, folder := range c.Folders {
		switch there, err := exists(folder.From); {
		case err != nil:
			return result, err
		case !there:
		case slices.Contains(c.Elsewhere, folder.To):
			result.Elsewhere = append(result.Elsewhere, folder.From)
		default:
			folders = append(folders, folder)
		}
	}
	if len(folders) == 0 {
		return result, nil
	}
	copier := copier{dataDir: c.DataDir, oldPaths: oldPaths(folders), result: &result}
	// What a cut left of a large file would count against the room for it.
	if err := copier.removePart(); err != nil {
		return result, err
	}
	var err error
	if copier.state, err = copier.remember(ctx, c.Folders); err != nil {
		return result, err
	}
	if err = copier.checkRoom(ctx, folders, c.Free); err != nil {
		return result, err
	}
	if err = copier.writeJSON(ctx, noteName, copier.state); err != nil {
		return result, err
	}
	for _, folder := range folders {
		if err = copier.removeGone(ctx, folder); err != nil {
			return result, fmt.Errorf("remove what is no longer in %s: %w", folder.From, err)
		}
	}
	for _, folder := range folders {
		if err = copier.folder(ctx, folder); err != nil {
			return result, fmt.Errorf("copy %s to %s: %w", folder.From, c.DataDir, err)
		}
	}
	return result, nil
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
	if err := (copier{dataDir: c.DataDir}).writeJSON(ctx, markerName, copied.Old); err != nil {
		return err
	}
	return os.Remove(note)
}

// served reports whether the service has served from the copy, and fails if an
// earlier release was put back after that and has saved something.
func (c Copy) served(ctx context.Context) (bool, error) {
	var copied map[string]stamp
	if err := readJSON(filepath.Join(c.DataDir, markerName), &copied); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	for _, folder := range c.Folders {
		if slices.Contains(c.Elsewhere, folder.To) {
			continue
		}
		err := oldFiles(ctx, folder, func(path string, now stamp) error {
			if was, there := copied[path]; !there || was.Size != now.Size || !was.Modified.Equal(now.Modified) {
				return fmt.Errorf("%w. The old folder is %s, the data directory is %s, and the first file that "+
					"differs is %s", errBoth, filepath.Dir(folder.From), c.DataDir, path)
			}
			return nil
		})
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

// oldFiles calls visit for each file that is in folder's old place.
func oldFiles(ctx context.Context, folder Folder, visit func(path string, now stamp) error) error {
	return filepath.WalkDir(folder.From, func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err = errors.Join(err, ctx.Err()); err != nil || !entry.Type().IsRegular() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return visit(path, stamp{Size: info.Size(), Modified: info.ModTime().UTC()})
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
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

type copier struct {
	dataDir  string
	oldPaths []oldPath
	result   *Result
	state    state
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
			if err = c.files(ctx, folder, func(name string) error {
				found.Before = append(found.Before, name)
				return nil
			}); err != nil {
				return found, err
			}
		}
	}
	found.Old = map[string]stamp{}
	for _, folder := range folders {
		if err = oldFiles(ctx, folder, func(path string, now stamp) error {
			found.Old[path] = now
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
func (c copier) files(ctx context.Context, folder Folder, visit func(name string) error) error {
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
		return visit(name)
	})
}

// removeGone removes what an earlier start copied and the older release has
// deleted or renamed since.
func (c copier) removeGone(ctx context.Context, folder Folder) error {
	return c.files(ctx, folder, func(name string) error {
		path := filepath.Join(c.dataDir, name)
		relative, err := filepath.Rel(filepath.Join(c.dataDir, folder.To), path)
		if err != nil || c.wasThere(path) {
			return err
		}
		if _, err = os.Lstat(filepath.Join(folder.From, relative)); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return os.Remove(path)
	})
}

// wasThere reports whether path was there before the copy. It compares without
// case, as Windows does.
func (c copier) wasThere(path string) bool {
	return slices.ContainsFunc(c.state.Before, func(name string) bool {
		return strings.EqualFold(filepath.Join(c.dataDir, name), path)
	})
}

// checkRoom refuses a copy the disk has no room for, or that a link is in the way
// of, before the first file.
func (c copier) checkRoom(ctx context.Context, folders []Folder, free func(string) (int64, error)) error {
	var need int64
	for _, folder := range folders {
		err := c.walk(ctx, folder, func(_, to string, entry fs.DirEntry) error {
			if entry.IsDir() {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			there, err := os.Lstat(to)
			// One that changed is written anew beside the copy that it replaces.
			if err != nil || !there.ModTime().Equal(info.ModTime()) && !c.wasThere(to) {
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
	ctx context.Context, folder Folder, visit func(from, to string, entry fs.DirEntry) error,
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
		return visit(path, filepath.Join(c.dataDir, folder.To, relative), entry)
	})
}

func (c copier) folder(ctx context.Context, folder Folder) error {
	return c.walk(ctx, folder, func(from, to string, entry fs.DirEntry) error {
		switch {
		case entry.IsDir():
			return os.MkdirAll(to, 0o700)
		case folder.database:
			return whileUnused(from, func() error { return c.history(ctx, from, to) })
		default:
			same, err := c.file(ctx, from, to)
			if err == nil && !same {
				c.result.Kept = append(c.result.Kept, from)
			}
			return err
		}
	})
}

// history copies the run history. The service would open another one at its new
// place and show that alone, so then it does not start.
func (c copier) history(ctx context.Context, from, to string) error {
	same, err := c.file(ctx, from, to)
	if err == nil && !same {
		err = fmt.Errorf("%w: %s and %s", errTwo, from, to)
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
	const wait = 2 * time.Second
	db, err := bbolt.Open(path, 0, &bbolt.Options{ReadOnly: true, Timeout: wait})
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
func (c copier) file(ctx context.Context, from, to string) (bool, error) {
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
	same, err := holds(to, content)
	if !errors.Is(err, fs.ErrNotExist) && (same || err != nil || c.wasThere(to)) {
		return same, err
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
	file, err := securedir.CreateFile(part)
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
