package main

import (
	"cmp"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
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
			name: "NIAC_LIBRARY_ROOT does not move the Windows service's", goos: "windows",
			windowsDir: `C:\ProgramData\NiAC`, libraryRoot: "/srv/niac/library",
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

// The Windows service kept its lock, run history and library in the system
// account's profile, while the updater and every command looked in ProgramData
// (niac-go#3798).
func TestTheWindowsServiceAndItsUpdaterUseOneDirectory(t *testing.T) {
	const service = "/ProgramData/NiAC"
	for _, libraryRoot := range []string{"", "/srv/niac/library"} {
		process := libraryroot.Process{
			LibraryRoot: libraryRoot, ServiceDir: service,
			XDGDataHome: "/profile/data", Home: "/Windows/system32/config/systemprofile",
		}
		updater := resolveAdminDataDir(libraryRoot, "windows", service, func(string) bool { return true })
		for what, got := range map[string]string{"data": process.Data(), "run history": process.Own()} {
			if filepath.Clean(got) != filepath.Clean(updater) {
				t.Errorf("NIAC_LIBRARY_ROOT=%q: the service's %s is in %s, the updater looks in %s",
					libraryRoot, what, got, updater)
			}
		}
		want := cmp.Or(libraryRoot, filepath.Join(service, "library"))
		if got := process.Library(); got != want {
			t.Errorf("NIAC_LIBRARY_ROOT=%q: the library is %s, want %s", libraryRoot, got, want)
		}
	}
}

// An administrator's own home holds another library than the installed
// service's. A backup of that one lacked every scenario.
func TestResolveCommandDataDir(t *testing.T) {
	const own, macOS, windows, linux = "/home/me/.niac", "/usr/local/niac/.niac", "/ProgramData/NiAC", "/var/lib/niac/.niac"
	for name, tt := range map[string]struct {
		euid    int
		service string
		dirs    []string
		want    string
	}{
		"sudo on macOS keeps HOME":       {0, macOS, []string{"/usr/local/niac"}, macOS},
		"a user on macOS":                {501, macOS, []string{"/usr/local/niac"}, own},
		"an elevated prompt on Windows":  {-1, windows, []string{"/ProgramData", windows, windows + "/certs"}, windows},
		"an ordinary prompt on Windows":  {-1, windows, []string{"/ProgramData", windows}, own},
		"sudo on Linux":                  {0, linux, []string{"/var/lib/niac"}, linux},
		"a user on Linux":                {1000, linux, []string{"/var/lib/niac"}, own},
		"sudo without an installed NIAC": {0, own, []string{"/home/me"}, own},
	} {
		t.Run(name, func(t *testing.T) {
			exists := func(path string) bool { return slices.Contains(tt.dirs, filepath.ToSlash(path)) }
			if got := resolveCommandDataDir(tt.euid, tt.service, own, exists); got != tt.want {
				t.Errorf("resolveCommandDataDir() = %q, want %q", got, tt.want)
			}
		})
	}
}

// installedEnv lets the test below make the installed service's directory, on a
// machine that is thrown away afterwards.
const installedEnv = "NIAC_TEST_INSTALLED"

func TestAdministratorsCommandsFindTheInstalledLibrary(t *testing.T) {
	makeInstalledLibrary(t)
	archive := filepath.Join(t.TempDir(), "library.tar.gz")
	if runtime.GOOS == "linux" {
		wantSentToTheServicesAccount(t, archive)
		return
	}
	if err := runBackup(archive, &supportOptions{}); err != nil {
		t.Fatal(err)
	}
	restored := filepath.Join(t.TempDir(), "restored")
	if err := runRestore(archive, &supportOptions{libraryRoot: restored}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(restored, "networks", "mine.yaml")); err != nil {
		t.Errorf("the backup lacks the service's scenario: %v", err)
	}
}

// makeInstalledLibrary makes the installed service's library with one scenario,
// and another library in the administrator's home.
func makeInstalledLibrary(t *testing.T) {
	t.Helper()
	if os.Getenv(installedEnv) == "" {
		t.Skipf("makes the installed service's directory: set %s on a machine for tests", installedEnv)
	}
	t.Setenv("NIAC_LIBRARY_ROOT", "")
	t.Setenv("XDG_DATA_HOME", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	service := filepath.Join(packagedDataDir, ".niac")
	if dir := libraryroot.WindowsServiceDir(); dir != "" {
		service = dir
	}
	if isDir(service) {
		t.Fatalf("NIAC is installed here: %s", service)
	}
	t.Cleanup(func() { _ = os.RemoveAll(service) })
	networks := filepath.Join(service, "library", "networks")
	for _, dir := range []string{filepath.Join(home, ".niac", "library", "walks"), networks, filepath.Join(service, "certs")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(networks, "mine.yaml"), []byte("devices: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func wantSentToTheServicesAccount(t *testing.T, archive string) {
	t.Helper()
	bundle := writeBundleFile(t, t.TempDir())
	writing := func(options *supportOptions) map[string]func() error {
		return map[string]func() error{
			"restore": func() error {
				return runRestore(bundle, &supportOptions{force: true, libraryRoot: options.libraryRoot})
			},
			"content install": func() error {
				return runContentInstall(contentInstallArgs{bundlePath: bundle, root: options.libraryRoot})
			},
			"list": func() error { _, err := openListLibrary(options.libraryRoot); return err },
		}
	}
	reading := map[string]func() error{
		"backup":         func() error { return runBackup(archive, &supportOptions{}) },
		"support-bundle": func() error { return runSupportBundle(archive, &supportOptions{}) },
	}
	refused := func(when string, commands map[string]func() error) {
		t.Helper()
		for name, run := range commands {
			if err := run(); err == nil || !strings.Contains(err.Error(), asAccount("#12345")) {
				t.Errorf("%s: %s = %v, want it to name the service's account", when, name, err)
			}
		}
		if _, err := os.Stat(archive); err == nil {
			t.Errorf("%s: a refused command left an archive", when)
		}
	}

	state := filepath.Join(packagedDataDir, ".niac")
	library := filepath.Join(state, "library")
	chown(t, packagedDataDir, state, library)
	refused("installed", writing(&supportOptions{}))
	refused("installed", reading)
	refused("named", writing(&supportOptions{libraryRoot: library}))

	// In the container image HOME is the service's, so root finds its library too.
	home := os.Getenv("HOME")
	t.Setenv("HOME", packagedDataDir)
	refused("the service's HOME", writing(&supportOptions{}))
	if err := reading["backup"](); err != nil {
		t.Errorf("the service's HOME: backup = %v; reading does no harm", err)
	}
	t.Setenv("HOME", home)
	must(t, os.Remove(archive))

	must(t, os.RemoveAll(state))
	refused("before the first start", writing(&supportOptions{}))
	refused("before the first start", reading)
	if isDir(state) {
		t.Error("a refused command made the service's data directory")
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func chown(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		must(t, os.Chown(path, 12345, 12345))
	}
}
