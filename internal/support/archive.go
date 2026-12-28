// Package support implements the operator-facing recovery and diagnostics
// surfaces: a backup of the content library, its restore, and a support
// bundle carrying diagnostics with every credential removed.
//
// Backup and Restore move authored content -- networks, walks, captures, drafts
// and device profiles -- and nothing else. Certificates, the run-history database and the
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
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"

	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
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
)

// The modes a restore writes with. Drafts and device profiles are private to
// the account that owns the library; everything else stays readable by a daemon running as
// another user over /var/lib/niac/library.
const (
	libraryDirMode  = 0o755
	libraryFileMode = 0o644
	ancestorDirMode = 0o750
	privateDirMode  = 0o700
	privateFileMode = 0o600
)

// runtimeName reports a name the archive neither carries nor replaces. The
// library never gives content a leading dot (see library.validateName), so a
// hidden name is runtime state: a draft lock, or a restore's side file.
func runtimeName(name string) bool { return strings.HasPrefix(name, ".") }

var (
	// ErrNotLibrary means that a directory holds none of the library's own.
	ErrNotLibrary = errors.New("not a NIAC library")
	// ErrEmpty means that a library holds no files. A restore refuses an archive
	// without any, so a backup is not made.
	ErrEmpty = errors.New("the library holds no files")
)

// Backup writes every regular file in the library's own directories
// ([libraryroot.Contents]) at root into w as a gzipped tar. It returns the other
// names it found in root, which the archive does not hold.
//
// The archive begins with a manifest that numbers it. A device profile that this
// version cannot use is in it as it is, like every other file.
//
// Entries are walked in lexical order and carry no modification time or
// owner, so two backups of an unchanged tree are byte-identical. A link or
// any other non-regular file is refused: skipping it would hand the operator
// a backup that silently lacks part of the library.
func Backup(root string, w io.Writer) ([]string, error) { return backup(root, w, archiveLimits()) }

func backup(root string, w io.Writer, lim supportbundle.Limits) ([]string, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open library %s: %w", root, err)
	}
	defer func() { _ = dir.Close() }()

	contents, others, err := inspect(dir)
	if err != nil {
		return nil, fmt.Errorf("back up %s: %w", root, err)
	}
	if len(contents) == 0 {
		return nil, fmt.Errorf("%w: %s has none of the directories %s",
			ErrNotLibrary, root, strings.Join(libraryroot.Contents(), ", "))
	}

	manifest, err := backupFormat().Encode(struct{}{})
	if err != nil {
		return nil, err
	}
	archive := supportbundle.NewBackup(w)
	if err = archive.Add(backupManifestName, manifest); err != nil {
		return nil, fmt.Errorf("back up %s: %w", root, err)
	}
	count := 1 // a restore counts the manifest too
	total := int64(len(manifest))
	walkErr := walkContents(dir, contents, func(name string, entry fs.DirEntry) error {
		if !entry.Type().IsRegular() {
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
		return nil, fmt.Errorf("back up %s: %w", root, walkErr)
	}
	if count == 1 {
		return nil, fmt.Errorf("back up %s: %w", root, ErrEmpty)
	}
	return others, archive.Close()
}

// inspect returns which of the library's own directories dir holds, and the
// other names in it. One of the library's own that is a link or a file is
// refused, because what is behind it is not the library's.
func inspect(dir *os.Root) ([]string, []string, error) {
	var contents []string
	for _, name := range libraryroot.Contents() {
		info, err := dir.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if !info.IsDir() {
			return nil, nil, fmt.Errorf("%s is not a directory", name)
		}
		contents = append(contents, name)
	}

	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, nil, err
	}
	present := map[string]bool{}
	for _, entry := range entries {
		present[entry.Name()] = true
	}
	var others []string
	for _, entry := range entries {
		name := entry.Name()
		// Where case is ignored, "Networks" is the directory found as "networks".
		own := slices.ContainsFunc(contents, func(content string) bool {
			return name == content || strings.EqualFold(name, content) && !present[content]
		})
		if !own && !runtimeName(name) {
			others = append(others, name)
		}
	}
	return contents, others, nil
}

// walkContents calls fn for everything in contents that is not a directory.
func walkContents(dir *os.Root, contents []string, fn func(name string, entry fs.DirEntry) error) error {
	for _, content := range contents {
		err := fs.WalkDir(dir.FS(), content, func(name string, entry fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case runtimeName(entry.Name()):
				if entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			case entry.IsDir():
				return nil
			}
			return fn(name, entry)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// CountFiles returns how many files a restore into the library at root would
// replace or remove. A library that does not exist has none.
func CountFiles(root string) (int, error) {
	dir, err := os.OpenRoot(root)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("open library %s: %w", root, err)
	}
	defer func() { _ = dir.Close() }()

	contents, _, err := inspect(dir)
	if err != nil {
		return 0, fmt.Errorf("inspect library %s: %w", root, err)
	}
	count := 0
	err = walkContents(dir, contents, func(string, fs.DirEntry) error {
		count++
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("inspect library %s: %w", root, err)
	}
	return count, nil
}

// Restore replaces the library's own directories at root with the archive read
// from r: every file in the archive is written, and every content file the
// archive lacks is removed. Nothing else in root is touched. What the archive
// holds beside those directories is not written; Restore returns its top-level
// names, and refuses an archive with nothing of a library in it. One that does not
// begin with a manifest of this version, or an earlier one, is refused before
// anything else in it is read.
//
// Nothing live changes until the whole archive has been read and checked, and
// the change itself puts every original back if any step fails, so a refused,
// truncated or hostile archive leaves every library file as it was. Only the
// directories the archive needed may be left behind, empty.
func Restore(r io.Reader, root string) ([]string, error) { return restore(r, root, archiveLimits()) }

func restore(r io.Reader, root string, lim supportbundle.Limits) ([]string, error) {
	if err := createLibrary(root); err != nil {
		return nil, err
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open library %s: %w", root, err)
	}
	defer func() { _ = dir.Close() }()
	if err = checkNoLinks(dir); err != nil {
		return nil, fmt.Errorf("restore into %s: %w", root, err)
	}

	var swap supportbundle.Swap
	defer swap.Abort()

	// Case folded, as the swap compares names: on macOS and Windows a live
	// "Office.yaml" is the file an archived "office.yaml" replaces.
	restored := map[string]bool{}
	skipped := map[string]bool{}
	numbered := false
	readErr := supportbundle.Read(r, lim, func(entry supportbundle.Entry) error {
		if !numbered {
			numbered = true
			return checkBackupManifest(entry)
		}
		top, _, below := strings.Cut(entry.Name, "/")
		if !below || !slices.Contains(libraryroot.Contents(), top) {
			skipped[top] = true
			return nil
		}
		if slices.ContainsFunc(strings.Split(entry.Name, "/"), runtimeName) {
			return fmt.Errorf("%w: %s is a hidden name, which no backup holds", supportbundle.ErrArchive, entry.Name)
		}
		fileMode, dirMode := modesFor(entry.Name)
		if mkErr := dir.MkdirAll(path.Dir(entry.Name), dirMode); mkErr != nil {
			return fmt.Errorf("create %s: %w", path.Dir(entry.Name), mkErr)
		}
		restored[strings.ToLower(entry.Name)] = true
		return swap.Write(dir, entry.Name, entry.Body, fileMode)
	})
	if readErr == nil && len(restored) == 0 {
		readErr = fmt.Errorf("%w: it holds nothing of a NIAC library", supportbundle.ErrArchive)
	}
	if readErr != nil {
		return nil, fmt.Errorf("restore into %s: %w", root, readErr)
	}
	// Reading a large archive takes minutes, in which a link can appear.
	if err = checkNoLinks(dir); err != nil {
		return nil, fmt.Errorf("restore into %s: %w", root, err)
	}
	if staleErr := removeStale(&swap, dir, restored); staleErr != nil {
		return nil, fmt.Errorf("restore into %s: %w", root, staleErr)
	}
	if commitErr := swap.Commit(); commitErr != nil {
		return nil, fmt.Errorf("restore into %s: %w", root, commitErr)
	}
	return slices.Sorted(maps.Keys(skipped)), nil
}

// checkNoLinks refuses a library with a link or other special file in it. The
// library may lie beside NIAC's own data, and a link leads out of it.
func checkNoLinks(dir *os.Root) error {
	contents, _, err := inspect(dir)
	if err != nil {
		return err
	}
	return walkContents(dir, contents, func(name string, entry fs.DirEntry) error {
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%w %s: it is a link or not a regular file", supportbundle.ErrUnsafeTarget, name)
		}
		return nil
	})
}

// createLibrary makes root, if it is missing, readable by a daemon that runs
// as another user. Ancestors are the installer's to set up; any missing ones
// are created private.
func createLibrary(root string) error {
	root = filepath.Clean(root)
	parent, base := filepath.Dir(root), filepath.Base(root)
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
	switch top, _, _ := strings.Cut(name, "/"); top {
	case libraryroot.DraftsDir, libraryroot.ProfilesDir:
		return privateFileMode, privateDirMode
	default:
		return libraryFileMode, libraryDirMode
	}
}

// removeStale marks every live content file the archive does not carry for
// removal. A link or other non-regular file is handed to the swap too, which
// refuses it rather than leaving it in a library the operator asked to
// replace.
func removeStale(swap *supportbundle.Swap, dir *os.Root, restored map[string]bool) error {
	contents, _, err := inspect(dir)
	if err != nil {
		return err
	}
	return walkContents(dir, contents, func(name string, _ fs.DirEntry) error {
		if restored[strings.ToLower(name)] {
			return nil
		}
		return swap.Remove(dir, name)
	})
}
