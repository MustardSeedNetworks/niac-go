package main

import (
	"path/filepath"
	"slices"
	"testing"
)

// Owner report 2026-12-09: `sudo niac setup` on macOS resolved the caller's
// ~/.niac (sudo keeps HOME there) and securedir refused it as not root's. An
// administrator's command finds the installed service's directory instead,
// whatever HOME says.
func TestResolveAdminDataDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("NIAC_LIBRARY_ROOT", "")
	userDir := filepath.Join(home, ".niac")
	tests := []struct {
		name        string
		libraryRoot string
		goos        string
		windowsDir  string
		dirs        []string
		want        string
	}{
		{name: "macOS package", goos: "darwin", dirs: []string{"/usr/local/niac"}, want: "/usr/local/niac/.niac"},
		{name: "macOS without the package", goos: "darwin", want: userDir},
		{
			name: "Linux package with a library", goos: "linux",
			dirs: []string{"/var/lib/niac", "/var/lib/niac/library"}, want: "/var/lib/niac",
		},
		{name: "Linux package", goos: "linux", dirs: []string{"/var/lib/niac"}, want: "/var/lib/niac/.niac"},
		{name: "Linux without the package", goos: "linux", want: userDir},
		{
			name: "Windows service", goos: "windows", windowsDir: `C:\ProgramData\NiAC`,
			dirs: []string{`C:\ProgramData\NiAC`}, want: `C:\ProgramData\NiAC`,
		},
		{
			name: "NIAC_LIBRARY_ROOT moves it, as it moves the daemon's", goos: "darwin",
			libraryRoot: "/srv/niac/library", dirs: []string{"/usr/local/niac"}, want: "/srv/niac",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exists := func(path string) bool { return slices.Contains(tt.dirs, path) }
			got := resolveAdminDataDir(tt.libraryRoot, tt.goos, tt.windowsDir, exists)
			if got != tt.want {
				t.Fatalf("resolveAdminDataDir() = %q, want %q", got, tt.want)
			}
		})
	}
}
