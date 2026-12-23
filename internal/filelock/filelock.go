// SPDX-License-Identifier: BUSL-1.1

// Package filelock keeps processes from changing the same file at once: each
// holds a lock on a file beside it.
package filelock

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

const lockFileMode = 0o600

// Acquire waits for the lock file name in root, creating it on first use, and
// returns what releases it. Shared holders admit each other, an exclusive one
// nobody.
func Acquire(root *os.Root, name string, exclusive bool) (func(), error) {
	file, err := open(root, name)
	if err != nil {
		return nil, fmt.Errorf("open the lock file: %w", err)
	}
	unlock, err := lock(file, exclusive)
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("lock: %w", err)
	}

	return func() {
		unlock()
		_ = file.Close()
	}, nil
}

// open creates the lock file if there is none.
//
// os.Root.OpenFile(O_CREATE) is not safe to call at once from two *os.Root
// handles on a path that does not exist yet: it can fail with ErrNotExist
// instead of creating the file or finding it created. Once the file exists it
// does not happen, so a few retries get through.
func open(root *os.Root, name string) (*os.File, error) {
	const attempts = 20
	var lastErr error
	for range attempts {
		file, err := root.OpenFile(name, os.O_RDWR|os.O_CREATE, lockFileMode)
		if err == nil {
			return file, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		lastErr = err
	}

	return nil, fmt.Errorf("after %d attempts: %w", attempts, lastErr)
}
