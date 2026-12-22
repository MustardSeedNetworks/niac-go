// Package support implements the operator-facing recovery and diagnostics
// surfaces: a backup of the content library, its restore, and a support
// bundle carrying diagnostics with every credential removed.
//
// Backup and Restore move authored content -- networks, walks, captures and
// drafts -- and nothing else. Certificates, the run-history database and the
// daemon's token are deliberately outside the archive: they are host identity,
// not authored truth, and a backup that carried them would move a private key
// between machines.
//
// The archive format and its hostile-input rules are roots pkg/supportbundle:
// regular files only, checked names, and size and count caps on restore.
package support

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"
)

// archiveLimits bound both a backup and a restore, so a library the operator
// can back up is always one they can restore. A capture upload is capped at
// 140 MiB, so 1 GiB per file leaves room for a long recorded capture; the
// totals are far past any real library and exist to stop a crafted archive.
func archiveLimits() supportbundle.Limits {
	return supportbundle.Limits{
		Entries:    maxArchiveEntries,
		EntryBytes: maxArchiveEntryBytes,
		TotalBytes: maxArchiveBytes,
	}
}

const (
	maxArchiveEntries    = 100_000
	maxArchiveEntryBytes = 1 << 30
	maxArchiveBytes      = 16 << 30

	// MaxArchiveBytes bounds an uploaded archive: a gzipped tar of a library a
	// restore accepts is not larger than the library plus its tar headers.
	MaxArchiveBytes = maxArchiveBytes + maxArchiveEntries*1024
)

// The modes a restore writes with. Drafts are private to the account that
// owns the library; everything else stays readable by a daemon running as
// another user over /var/lib/niac/library.
const (
	libraryDirMode  = 0o755
	libraryFileMode = 0o644
	ancestorDirMode = 0o750
	draftsDir       = "drafts"
	draftDirMode    = 0o700
	draftFileMode   = 0o600
)

// runtimeName reports a name the archive neither carries nor replaces. The
// library never gives content a leading dot (see library.validateName), so a
// hidden name is runtime state: a draft lock, or a restore's side file.
func runtimeName(name string) bool { return strings.HasPrefix(name, ".") }

// Backup writes every regular file under root into w as a gzipped tar.
//
// Entries are walked in lexical order and carry no modification time or
// owner, so two backups of an unchanged tree are byte-identical. A link or
// any other non-regular file is refused: skipping it would hand the operator
// a backup that silently lacks part of the library.
func Backup(root string, w io.Writer) error { return backup(root, w, archiveLimits()) }

func backup(root string, w io.Writer, lim supportbundle.Limits) error {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return fmt.Errorf("open library %s: %w", root, err)
	}
	defer func() { _ = dir.Close() }()

	archive := supportbundle.NewBackup(w)
	var count int
	var total int64
	walkErr := fs.WalkDir(dir.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case name == ".":
			return nil
		case runtimeName(entry.Name()):
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		case entry.IsDir():
			return nil
		case !entry.Type().IsRegular():
			return fmt.Errorf("%s is not a regular file", name)
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		count++
		total += info.Size()
		if count > lim.Entries || info.Size() > lim.EntryBytes || total > lim.TotalBytes {
			return fmt.Errorf(
				"%s: the library exceeds what a restore accepts (%d files, %d bytes each, %d bytes in all)",
				name, lim.Entries, lim.EntryBytes, lim.TotalBytes)
		}
		return archive.AddFile(name, dir, name)
	})
	if walkErr != nil {
		return fmt.Errorf("back up %s: %w", root, walkErr)
	}
	return archive.Close()
}

// Restore replaces the library at root with the archive read from r: every
// file in the archive is written, and every content file the archive lacks is
// removed.
//
// Nothing live changes until the whole archive has been read and checked, and
// the change itself puts every original back if any step fails, so a refused,
// truncated or hostile archive leaves every library file as it was. Only the
// directories the archive needed may be left behind, empty.
func Restore(r io.Reader, root string) error { return restore(r, root, archiveLimits()) }

func restore(r io.Reader, root string, lim supportbundle.Limits) error {
	if err := createLibrary(root); err != nil {
		return err
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return fmt.Errorf("open library %s: %w", root, err)
	}
	defer func() { _ = dir.Close() }()

	var swap supportbundle.Swap
	defer swap.Abort()

	// Case folded, as the swap compares names: on macOS and Windows a live
	// "Office.yaml" is the file an archived "office.yaml" replaces.
	restored := map[string]bool{}
	readErr := supportbundle.Read(r, lim, func(entry supportbundle.Entry) error {
		fileMode, dirMode := modesFor(entry.Name)
		if parent := path.Dir(entry.Name); parent != "." {
			if mkErr := dir.MkdirAll(parent, dirMode); mkErr != nil {
				return fmt.Errorf("create %s: %w", parent, mkErr)
			}
		}
		restored[strings.ToLower(entry.Name)] = true
		return swap.Write(dir, entry.Name, entry.Body, fileMode)
	})
	if readErr != nil {
		return fmt.Errorf("restore into %s: %w", root, readErr)
	}
	if staleErr := removeStale(&swap, dir, restored); staleErr != nil {
		return fmt.Errorf("restore into %s: %w", root, staleErr)
	}
	if commitErr := swap.Commit(); commitErr != nil {
		return fmt.Errorf("restore into %s: %w", root, commitErr)
	}
	return nil
}

// createLibrary makes root, if it is missing, readable by a daemon that runs
// as another user. Ancestors are the installer's to set up; any missing ones
// are created private.
func createLibrary(root string) error {
	parent, base := filepath.Split(filepath.Clean(root))
	if err := os.MkdirAll(parent, ancestorDirMode); err != nil {
		return fmt.Errorf("create %s: %w", parent, err)
	}
	dir, err := os.OpenRoot(parent)
	if err != nil {
		return fmt.Errorf("open %s: %w", parent, err)
	}
	defer func() { _ = dir.Close() }()
	if err = dir.Mkdir(base, libraryDirMode); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("create library %s: %w", root, err)
	}
	return nil
}

// modesFor returns the file and directory modes a restored name gets.
func modesFor(name string) (fs.FileMode, fs.FileMode) {
	if top, _, _ := strings.Cut(name, "/"); top == draftsDir {
		return draftFileMode, draftDirMode
	}
	return libraryFileMode, libraryDirMode
}

// removeStale marks every live content file the archive does not carry for
// removal. A link or other non-regular file is handed to the swap too, which
// refuses it rather than leaving it in a library the operator asked to
// replace.
func removeStale(swap *supportbundle.Swap, dir *os.Root, restored map[string]bool) error {
	return fs.WalkDir(dir.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case name == ".":
			return nil
		case runtimeName(entry.Name()):
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		case entry.IsDir(), restored[strings.ToLower(name)]:
			return nil
		}
		return swap.Remove(dir, name)
	})
}
