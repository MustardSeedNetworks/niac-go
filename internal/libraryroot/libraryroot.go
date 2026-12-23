// Package libraryroot locates the content library on this host. It is a leaf so
// that the config loader, which cannot import the library, resolves a shipped
// walk in the same directory the library installs it to.
package libraryroot

import (
	"os"
	"path/filepath"
)

// Default resolves the standard library root following:
//
//  1. NIAC_LIBRARY_ROOT environment variable (highest)
//  2. /var/lib/niac/library if that directory exists (packaged install)
//  3. $XDG_DATA_HOME/niac/library if XDG_DATA_HOME is set
//  4. ~/.niac/library (user-default)
//
// Callers can override with an explicit path passed to library.Open().
func Default() string {
	if env := os.Getenv("NIAC_LIBRARY_ROOT"); env != "" {
		return env
	}
	const packaged = "/var/lib/niac/library"
	if info, err := os.Stat(packaged); err == nil && info.IsDir() {
		return packaged
	}
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "niac", "library")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".niac", "library")
	}
	// Last-resort fallback so the daemon doesn't crash; the cwd-relative
	// path won't be ideal but it's better than panicking.
	return ".niac-library"
}

// Networks is the library's scenarios directory under root.
func Networks(root string) string {
	return filepath.Join(root, "networks")
}

// Walks is the library's walks directory under root.
func Walks(root string) string {
	return filepath.Join(root, "walks")
}
