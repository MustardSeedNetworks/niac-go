// Package packwalks carries the SNMP walks the shipped scenario packs replay as
// the base of their walk-backed devices, and installs them into a content
// library.
//
// Each walk is a real recording prepared by cmd/niac-packwalk: everything a
// pack authors for itself (identity, interfaces, addresses, neighbours,
// inventory) and everything secret or foreign (SNMP security tables, process
// arguments, captured addresses) is removed, so what remains is the platform's
// own MIB content with the pack's identity laid over it at run time.
package packwalks

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

//go:embed walks/*.walk
var shipped embed.FS

const (
	walksDir = "walks"
	fileMode = 0o644
)

// Names lists the shipped walks.
func Names() []string {
	entries, err := shipped.ReadDir(walksDir)
	if err != nil {
		// The pattern above is compiled in; an unreadable embedded directory
		// is a broken build, not a runtime condition.
		panic(fmt.Sprintf("read embedded pack walks: %v", err))
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// Has reports whether name is a walk this binary ships.
func Has(name string) bool {
	if name != path.Base(name) {
		return false
	}
	_, err := fs.Stat(shipped, path.Join(walksDir, name))
	return err == nil
}

// Content returns a shipped walk.
func Content(name string) ([]byte, error) {
	if !Has(name) {
		return nil, fmt.Errorf("%w: %s", fs.ErrNotExist, name)
	}
	return fs.ReadFile(shipped, path.Join(walksDir, name))
}

// Install writes every shipped walk into dir, replacing any copy whose content
// differs. The pack-* names belong to the binary: a release that re-prepares a
// walk must reach every library, since the library copy is the one a pack's
// device serves. A copy that already matches is left untouched.
func Install(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open walks dir: %w", err)
	}
	defer func() { _ = root.Close() }()

	for _, name := range Names() {
		data, readErr := Content(name)
		if readErr != nil {
			return readErr
		}
		if installErr := installOne(root, name, data); installErr != nil {
			return fmt.Errorf("install %s: %w", filepath.Join(dir, name), installErr)
		}
	}
	return nil
}

func installOne(root *os.Root, name string, data []byte) error {
	info, err := root.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return root.WriteFile(name, data, fileMode)
	case err != nil:
		return err
	}
	if info.Mode().IsRegular() {
		current, readErr := root.ReadFile(name)
		if readErr != nil {
			return readErr
		}
		if bytes.Equal(current, data) {
			return nil
		}
	}
	// Removing first means a link in the walk's place is replaced, never
	// written through.
	if removeErr := root.Remove(name); removeErr != nil {
		return removeErr
	}
	return root.WriteFile(name, data, fileMode)
}
