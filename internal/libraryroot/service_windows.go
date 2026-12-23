// SPDX-License-Identifier: BUSL-1.1

package libraryroot

import (
	"cmp"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

// WindowsServiceDir is where the installed Windows service keeps everything. The
// MSI creates it with a protected DACL that admits only SYSTEM and
// Administrators. ProgramData comes from the Known Folder API, as the MSI's
// CommonAppDataFolder does: an environment variable is whatever the launching
// session says. The variable is only the fallback when the API fails, matching
// roots' httpserver.ServiceCertDirs.
func WindowsServiceDir() string {
	programData, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		programData = cmp.Or(os.Getenv("ProgramData"), `C:\ProgramData`)
	}
	return filepath.Join(programData, "NiAC")
}

// runningServiceDir is WindowsServiceDir in the service, and empty in every
// other process.
func runningServiceDir() string {
	if service, err := svc.IsWindowsService(); err != nil || !service {
		return ""
	}
	return WindowsServiceDir()
}
