package schemamigrate

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/atomicfile"
)

// maxScenarioBytes bounds what one migration reads into memory. The largest
// shipped pack is a few megabytes; a file past this is not a scenario.
const maxScenarioBytes = 256 << 20

// backupDirMode keeps the operator's backed-up scenarios private to the daemon.
const backupDirMode = 0o700

// Result is what one Tree walk did: the files it rewrote, and each file it
// could not migrate with the reason. A failed file keeps its original bytes.
type Result struct {
	Migrated []string
	Failed   map[string]error
}

// Tree migrates every .yaml and .yml file below root. One file's failure does
// not stop the walk; only a root that cannot be read at all is an error. A
// missing root is not: most installs have no copy of most of the places a
// scenario can live.
func Tree(root, backupDir string) (Result, error) {
	result := Result{Failed: map[string]error{}}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == root {
				return walkErr
			}
			result.Failed[path] = walkErr
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if ext := strings.ToLower(filepath.Ext(path)); ext != ".yaml" && ext != ".yml" {
			return nil
		}
		changed, fileErr := File(path, backupDir)
		switch {
		case fileErr != nil:
			result.Failed[path] = fileErr
		case changed:
			result.Migrated = append(result.Migrated, path)
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return result, err
}

// File migrates one scenario file in place. When it changes, the original is
// copied below backupDir first, at its own absolute path, so a restore is one
// copy back.
func File(path, backupDir string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxScenarioBytes {
		return false, nil
	}
	source, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	migrated, applied, err := YAML(source)
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	if len(applied) == 0 {
		return false, nil
	}
	if backupErr := Backup(path, source, info.Mode().Perm(), backupDir); backupErr != nil {
		return false, backupErr
	}
	return true, atomicfile.WriteFile(path, migrated, info.Mode().Perm())
}

// Backup writes the pre-migration bytes of path below backupDir, and never over
// an earlier copy: one with other content keeps its name, and this one gets the
// next free name. Only the daemon that holds the data directory writes there.
func Backup(path string, source []byte, mode fs.FileMode, backupDir string) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(backupDir, backupDirMode); err != nil {
		return fmt.Errorf("back up %s: %w", path, err)
	}
	root, err := os.OpenRoot(backupDir)
	if err != nil {
		return fmt.Errorf("back up %s: %w", path, err)
	}
	defer func() { _ = root.Close() }()
	volume := filepath.VolumeName(absolute)
	name := filepath.Join(volumeFolder(volume), strings.TrimLeft(absolute[len(volume):], `/\`))
	if err = root.MkdirAll(filepath.Dir(name), backupDirMode); err != nil {
		return fmt.Errorf("back up %s: %w", path, err)
	}
	if err = writeNew(root, name, source, mode); err != nil {
		return fmt.Errorf("back up %s: %w", path, err)
	}
	return nil
}

// volumeFolder names the folder for a Windows drive or share, so that files with
// the same path on two of them stay apart: C for C:, UNC/server/share for
// \\server\share. It is empty where a path has no volume.
func volumeFolder(volume string) string {
	folder := strings.ReplaceAll(volume, `\`, "/")
	device, isDevice := strings.CutPrefix(strings.Replace(folder, "//./", "//?/", 1), "//?/")
	if isDevice {
		folder = device
	} else if share, isShare := strings.CutPrefix(folder, "//"); isShare {
		folder = "UNC/" + share
	}
	return filepath.FromSlash(strings.ReplaceAll(folder, ":", ""))
}

// writeNew writes data to name, or to the first of name-2, name-3 and so on that
// is free. A file that holds data already is enough.
func writeNew(root *os.Root, name string, data []byte, mode fs.FileMode) error {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for number := 2; ; number++ {
		existing, err := root.ReadFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			return atomicfile.WriteFileIn(root, name, data, mode)
		}
		if err != nil || bytes.Equal(existing, data) {
			return err
		}
		name = fmt.Sprintf("%s-%d%s", stem, number, ext)
	}
}
