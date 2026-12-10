package schemamigrate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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
	return true, Replace(path, migrated, info.Mode().Perm())
}

// Backup writes the pre-migration bytes of path below backupDir.
func Backup(path string, source []byte, mode fs.FileMode, backupDir string) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	relative := strings.TrimLeft(strings.TrimPrefix(absolute, filepath.VolumeName(absolute)), `/\`)
	if err = os.MkdirAll(backupDir, backupDirMode); err != nil {
		return fmt.Errorf("back up %s: %w", path, err)
	}
	root, err := os.OpenRoot(backupDir)
	if err != nil {
		return fmt.Errorf("back up %s: %w", path, err)
	}
	defer func() { _ = root.Close() }()
	if err = root.MkdirAll(filepath.Dir(relative), backupDirMode); err != nil {
		return fmt.Errorf("back up %s: %w", path, err)
	}
	if err = root.WriteFile(relative, source, mode); err != nil {
		return fmt.Errorf("back up %s: %w", path, err)
	}
	return nil
}

// Replace swaps path's content for data in one rename, so a crash leaves
// either the old file or the new one.
func Replace(path string, data []byte, mode fs.FileMode) error {
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".migrate-*")
	if err != nil {
		return err
	}
	name := temp.Name()
	_, writeErr := temp.Write(data)
	closeErr := temp.Close()
	if err = errors.Join(writeErr, closeErr, os.Chmod(name, mode)); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err = os.Rename(name, path); err != nil {
		_ = os.Remove(name)
	}
	return err
}
