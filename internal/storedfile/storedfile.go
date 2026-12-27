// SPDX-License-Identifier: BUSL-1.1

// Package storedfile says which number the files NIAC stores have, and what to do about
// one that this version cannot use. A file that a later version wrote stays as it is. One
// that is damaged or has no number stays beside the one that replaces it, where that can be
// done, and otherwise the message says so. A record that every start makes anew is only
// replaced.
package storedfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"
)

// Format is NIAC's file in the format number, in fileformat's own fields.
func Format(number int) fileformat.Format {
	return fileformat.Format{Product: "NIAC", Number: number}
}

// Schema is [Format] for a file that names its number schemaVersion.
func Schema(number int) fileformat.Format {
	return fileformat.Format{Product: "NIAC", Field: "schemaVersion", Number: number}
}

// Later reports a file that a later version of NIAC wrote.
func Later(err error) bool { return errors.Is(err, fileformat.ErrNewer) }

// Unreadable reports a file that is damaged or has no number.
func Unreadable(err error) bool { return errors.Is(err, fileformat.ErrUnreadable) }

// Refused reports a file whose content this version cannot use, for either reason.
func Refused(err error) bool { return Later(err) || Unreadable(err) }

// Advise names the file at path in err and says what to do about it. without is what NIAC
// does when the file is not there: "it starts with no saved simulations".
//
// A damaged file can also be a later version's, so its text names that way out too.
func Advise(path, without string, err error) error {
	switch {
	case Later(err):
		return fmt.Errorf("%s: %w. Install that version again, or move the file to another folder: without it, %s",
			path, err, without)
	case Unreadable(err):
		return fmt.Errorf("%s: %w. If a later version of NIAC wrote it, install that version again. "+
			"Otherwise move the file to another folder: without it, %s", path, err, without)
	default:
		return fmt.Errorf("%s: %w", path, err)
	}
}

// Asides returns the files that were set aside beside the one at path, the oldest first.
func Asides(path string) ([]string, error) {
	directory, name := filepath.Split(filepath.Clean(path))
	entries, err := os.ReadDir(filepath.Clean(directory))
	if err != nil {
		return nil, err
	}
	var asides []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), name+fileformat.UnreadMark) {
			asides = append(asides, filepath.Join(directory, entry.Name()))
		}
	}
	return asides, nil
}

// SetAside renames the file at path to a free name beside it, and returns its new path.
func SetAside(path string) (string, error) {
	directory, name := filepath.Split(filepath.Clean(path))
	root, err := os.OpenRoot(filepath.Clean(directory))
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	aside, err := fileformat.SetAside(root, name)
	return filepath.Join(directory, aside), err
}
