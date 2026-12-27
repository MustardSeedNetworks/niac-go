// SPDX-License-Identifier: BUSL-1.1

package tokenfile

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/niac-go/internal/filelock"
)

const tokenFileMode = 0o600

// EditFile reads the token file at path, lets change alter it and replaces it.
// A missing file starts empty. One edit at a time does this, so none is lost,
// and the file is replaced whole: the daemon never reads half of one.
//
// The new file keeps the owner and mode of the old: the command line runs as
// root, and the service reads the file as its own account.
func EditFile(path string, change func(*File) error) error {
	path = filepath.Clean(path)
	// Through a root on its directory, a link planted at path is not followed
	// out of it.
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("open the token file's directory: %w", err)
	}
	defer func() { _ = dir.Close() }()
	name := filepath.Base(path)
	lock := "." + name + ".lock"
	release, err := filelock.Acquire(dir, lock, true)
	if err != nil {
		return fmt.Errorf("wait for other changes to the token file: %w", err)
	}
	defer release()
	// The service account may be the next to edit it.
	if err = ownLikeDirectory(dir, lock); err != nil {
		return fmt.Errorf("set the owner of the token file's lock: %w", err)
	}

	if info, statErr := dir.Lstat(name); statErr == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("token file %q is a link or not a regular file", path)
	}
	file, err := ReadFile(path)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return err
	}
	if err = change(&file); err != nil {
		return err
	}
	raw, err := encode(Format(), file.Tokens, file.Unusable)
	if err != nil {
		return err
	}
	if err = replaceFile(dir, name, raw, missing); err != nil {
		return fmt.Errorf("write the token file: %w", err)
	}

	return nil
}

// replaceFile puts raw in name, by way of a new file beside it.
func replaceFile(dir *os.Root, name string, raw []byte, isNew bool) error {
	scratch := "." + name + ".new-" + rand.Text()
	file, err := dir.OpenFile(scratch, os.O_WRONLY|os.O_CREATE|os.O_EXCL, tokenFileMode)
	if err != nil {
		return err
	}
	// It is gone once the rename worked.
	defer func() { _ = dir.Remove(scratch) }()
	if _, err = file.Write(raw); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		if isNew {
			err = ownLikeDirectory(dir, scratch)
		} else {
			err = keepAccess(dir, name, scratch)
		}
	}
	if err == nil {
		err = renameOver(dir, scratch, name)
	}
	if err != nil {
		return err
	}

	return syncDirectory(dir)
}
