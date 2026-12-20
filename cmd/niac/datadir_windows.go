//go:build windows

package main

import (
	"cmp"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// windowsDataDir is where the Windows service keeps its certificates and the
// operator's attachment policy. The MSI creates it with a protected DACL that
// admits only SYSTEM and Administrators. ProgramData comes from the Known
// Folder API, as the MSI's CommonAppDataFolder does: an environment variable
// is whatever the launching session says. The variable is only the fallback
// when the API fails, matching roots' httpserver.ServiceCertDirs.
func windowsDataDir() string {
	programData, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		programData = cmp.Or(os.Getenv("ProgramData"), `C:\ProgramData`)
	}
	return filepath.Join(programData, "NiAC")
}
