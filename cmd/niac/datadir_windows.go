//go:build windows

package main

import (
	"cmp"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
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

// serviceEnvironment is what an operator set for the service alone. Windows gives
// it to the service's process and to no other.
func serviceEnvironment() []string {
	return environmentOf(`SYSTEM\CurrentControlSet\Services\` + windowsServiceName)
}

func environmentOf(service string) []string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, service, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		slog.Warn("the service's settings could not be read", "event", "service.settings_unreadable", "error", err)
		return nil
	}
	defer key.Close()
	env, _, err := key.GetStringsValue("Environment")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		slog.Warn("the service's environment could not be read", "event", "service.settings_unreadable", "error", err)
	}
	return env
}
