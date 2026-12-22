// SPDX-License-Identifier: BUSL-1.1

package tokenstore

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const tokenFileMode = 0o600

// EditFile reads the token file at path, lets change alter it and writes it
// back. A missing file starts empty. The write goes into the file that is
// there, so it keeps its owner and access list: the command line runs as root,
// and the service reads the file as its own account.
func EditFile(path string, change func(*File) error) error {
	path = filepath.Clean(path)
	file, err := ReadFile(path)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return err
	}
	if err = change(&file); err != nil {
		return err
	}
	raw, err := file.Encode()
	if err != nil {
		return err
	}

	// Through a root on its directory, a link planted at path is not followed
	// out of it.
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("open the token file's directory: %w", err)
	}
	defer func() { _ = dir.Close() }()
	name := filepath.Base(path)
	if info, statErr := dir.Lstat(name); statErr == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("token file %q is a link or not a regular file", path)
	}
	if err = dir.WriteFile(name, raw, tokenFileMode); err != nil {
		return fmt.Errorf("write the token file: %w", err)
	}
	if missing {
		return ownLikeDirectory(dir, name)
	}

	return nil
}
