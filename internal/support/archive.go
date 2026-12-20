// Package support implements the operator-facing recovery and diagnostics
// surfaces: a backup of the content library, its restore, and a support
// bundle carrying diagnostics with every credential removed. The archive
// mechanism (safe restore, atomic swap, redaction) is roots' supportbundle;
// this package decides what goes in and where it lands.
//
// Backup and Restore move authored content -- networks, walks, captures and
// drafts -- and nothing else. Certificates, the run-history database and the
// daemon's token are deliberately outside the archive: they are host identity,
// not authored truth, and a backup that carried them would move a private key
// between machines.
package support

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"

	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

// The caps a restore expands within. The library holds scenarios, walks and
// captures: a capture can run to gigabytes, but nothing an operator authored
// comes near these.
const (
	restoreMaxEntries    = 20_000
	restoreMaxEntryBytes = 2 << 30
	restoreMaxTotalBytes = 16 << 30
)

// Backup writes every regular file under root into w as a gzipped tar.
//
// The archive is deterministic: entries are walked in lexical order and carry
// no modification time, owner or source mode, so two backups of an unchanged
// tree are byte-identical and an operator can tell a content change from
// archive noise. Links and devices are skipped rather than refused: the
// library holds data files, and a stray link is not worth failing an
// operator's backup over.
func Backup(root string, w io.Writer) error {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return fmt.Errorf("open library %s: %w", root, err)
	}
	defer func() { _ = dir.Close() }()

	archive := supportbundle.NewBackup(w)
	if walkErr := fs.WalkDir(dir.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() || supportbundle.SideFile(name) {
			return err
		}
		return archive.AddFile(name, dir, name)
	}); walkErr != nil {
		return fmt.Errorf("archive %s: %w", root, walkErr)
	}
	return archive.Close()
}

// Restore replaces the library at root with the archive read from r.
//
// Every member is staged beside the file it replaces and nothing live changes
// until the whole archive has been read and accepted, so a refused or
// truncated archive leaves the operator's library exactly as it was, and a
// library that did not exist is not left behind empty. A file the archive does
// not carry is removed: the library afterwards is the backup's.
func Restore(r io.Reader, root string) error {
	_, statErr := os.Stat(root)
	err := restore(r, root)
	if err != nil && errors.Is(statErr, fs.ErrNotExist) {
		_ = os.Remove(root) // removes it only while it is still empty
	}
	return err
}

func restore(r io.Reader, root string) error {
	if err := os.MkdirAll(root, library.DirMode(".")); err != nil {
		return fmt.Errorf("create library %s: %w", root, err)
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return fmt.Errorf("open library %s: %w", root, err)
	}
	defer func() { _ = dir.Close() }()

	var swap supportbundle.Swap
	defer swap.Abort()
	restored := map[string]bool{}
	byFold := map[string][]string{}
	if readErr := supportbundle.Read(r, supportbundle.Limits{
		Entries: restoreMaxEntries, EntryBytes: restoreMaxEntryBytes, TotalBytes: restoreMaxTotalBytes,
	}, func(entry supportbundle.Entry) error {
		restored[entry.Name] = true
		byFold[strings.ToLower(entry.Name)] = append(byFold[strings.ToLower(entry.Name)], entry.Name)
		return swap.Write(dir, entry.Name, entry.Body, library.FileMode(entry.Name))
	}); readErr != nil {
		return fmt.Errorf("restore %s: %w", root, readErr)
	}
	if walkErr := fs.WalkDir(dir.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || restored[name] || supportbundle.SideFile(name) ||
			restoredUnderOtherCase(dir, name, byFold) {
			return err
		}
		return swap.Remove(dir, name)
	}); walkErr != nil {
		return fmt.Errorf("list %s: %w", root, walkErr)
	}
	if commitErr := swap.Commit(); commitErr != nil {
		return fmt.Errorf("restore %s: %w", root, commitErr)
	}
	return fixDirModes(dir, restored)
}

// restoredUnderOtherCase reports whether name is a file the archive restores
// under a name differing only in case, which a case-insensitive filesystem
// (macOS, Windows) holds as the same file: it is being replaced, not left over.
func restoredUnderOtherCase(dir *os.Root, name string, byFold map[string][]string) bool {
	live, err := dir.Lstat(name)
	if err != nil {
		return false
	}
	for _, other := range byFold[strings.ToLower(name)] {
		if info, statErr := dir.Lstat(other); statErr == nil && os.SameFile(live, info) {
			return true
		}
	}
	return false
}

// fixDirModes gives every directory a restored file sits in the library's own
// mode. Swap creates a missing directory private to its owner, which would
// hide a library directory from a daemon reading it as another user.
func fixDirModes(dir *os.Root, restored map[string]bool) error {
	var errs []error
	done := map[string]bool{}
	for name := range restored {
		for parent := path.Dir(name); parent != "." && !done[parent]; parent = path.Dir(parent) {
			done[parent] = true
			if err := dir.Chmod(parent, library.DirMode(parent)); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}
