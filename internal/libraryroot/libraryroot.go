// Package libraryroot locates the content library on this host. It is a leaf so
// that the config loader, which cannot import the library, resolves a shipped
// walk in the same directory the library installs it to.
package libraryroot

import (
	"os"
	"path/filepath"
)

// The library's own top-level directories.
const (
	NetworksDir = "networks"
	WalksDir    = "walks"
	PcapsDir    = "pcaps"
	DraftsDir   = "drafts"
	ProfilesDir = "profiles"
)

// Contents lists the library's own top-level directories, sorted. A backup
// holds these and a restore replaces these; nothing else in the library's
// directory is the library's.
func Contents() []string {
	return []string{DraftsDir, NetworksDir, PcapsDir, ProfilesDir, WalksDir}
}

// Process is what decides where a NIAC process keeps its files.
type Process struct {
	// LibraryRoot is NIAC_LIBRARY_ROOT.
	LibraryRoot string
	// ServiceDir is the installed service's directory, in the Windows service
	// itself, and otherwise empty.
	ServiceDir string
	// XDGDataHome is XDG_DATA_HOME, and Home the account's home directory.
	XDGDataHome, Home string
}

func current() Process {
	home, _ := os.UserHomeDir()
	return Process{
		LibraryRoot: os.Getenv("NIAC_LIBRARY_ROOT"), ServiceDir: runningServiceDir(),
		XDGDataHome: os.Getenv("XDG_DATA_HOME"), Home: home,
	}
}

// Library resolves the content library:
//
//  1. NIAC_LIBRARY_ROOT (highest)
//  2. %ProgramData%\NiAC\library in the Windows service, whose home is the
//     system's profile, where no command, update or uninstall looks
//  3. /var/lib/niac/library if that directory exists (packaged install)
//  4. $XDG_DATA_HOME/niac/library if XDG_DATA_HOME is set
//  5. ~/.niac/library (user default)
func (p Process) Library() string {
	const packaged = "/var/lib/niac/library"
	switch info, err := os.Stat(packaged); {
	case p.LibraryRoot != "":
		return p.LibraryRoot
	case p.ServiceDir != "":
		return filepath.Join(p.ServiceDir, "library")
	case err == nil && info.IsDir():
		return packaged
	case p.XDGDataHome != "":
		return filepath.Join(p.XDGDataHome, "niac", "library")
	case p.Home != "":
		return filepath.Join(p.Home, ".niac", "library")
	default:
		// Without a home the daemon still starts, in its working directory.
		return ".niac-library"
	}
}

// Data is the data directory: the instance lock's, the account's and an
// update's. It is the library's parent, except in the Windows service, which has
// one directory: moving its library does not move its account.
func (p Process) Data() string {
	if p.ServiceDir != "" {
		return p.ServiceDir
	}
	return DataOf(p.Library())
}

// DataOf is the data directory that belongs to the library at root: its parent,
// however root is written. [filepath.Dir] alone takes "/srv/niac/library/" and
// "." for their own parents.
func DataOf(root string) string {
	root = filepath.Clean(root)
	if base := filepath.Base(root); base == "." || base == ".." {
		if absolute, err := filepath.Abs(root); err == nil {
			root = absolute
		}
	}
	return filepath.Dir(root)
}

// Own is the directory for the run history and inline scenarios: ~/.niac, or the
// Windows service's one directory. It is empty for an account without a home.
func (p Process) Own() string {
	switch {
	case p.ServiceDir != "":
		return p.ServiceDir
	case p.Home != "":
		return filepath.Join(p.Home, ".niac")
	default:
		return ""
	}
}

// Default is this process's content library. Callers can override it with an
// explicit path passed to library.Open().
func Default() string { return current().Library() }

// Data is [Process.Data] of this process.
func Data() string { return current().Data() }

// Own is [Process.Own] of this process.
func Own() string { return current().Own() }

// InWindowsService reports whether the Service Control Manager started this
// process.
func InWindowsService() bool { return runningServiceDir() != "" }

// Networks is the library's scenarios directory under root.
func Networks(root string) string {
	return filepath.Join(root, NetworksDir)
}

// Walks is the library's walks directory under root.
func Walks(root string) string {
	return filepath.Join(root, WalksDir)
}
