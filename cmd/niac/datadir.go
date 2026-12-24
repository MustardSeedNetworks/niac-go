package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/hostservice"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/winservice"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// serviceDirs are the service's data and certificate directories, resolved
// once with every link in them followed by securedir.Canonical. securedir
// refuses a link anywhere in the paths it is given, so everything downstream
// uses these and not the raw environment values.
type serviceDirs struct {
	data string
	cert string
}

// serviceDirsOf names the directories of a service on dataDir: that one, and the
// certificate directory api.CertLocator chooses. The update verb has the same
// list checked before it stops the service (update.CLI.ServiceDirs), and runs in
// a task of its own, so what a Windows service's own settings name comes first.
// The error says that they could not be read; the rest is as if there were none.
func serviceDirsOf(dataDir string) (serviceDirs, error) {
	env, err := winservice.InstalledEnvironment(updatepolicy.Product().WindowsService)
	cert := api.CertLocator(winservice.Setting(env, api.CertDirEnv)).Resolve().Dir
	return serviceDirs{data: dataDir, cert: cert}, err
}

// resolveServiceDirs canonicalises serviceDirsOf without touching them.
func resolveServiceDirs(dataDir string, opts securedir.Options) (serviceDirs, error) {
	// The Locator would resolve a relative value against the service's working
	// directory, System32, which is never what the operator meant.
	if dir := os.Getenv(api.CertDirEnv); dir != "" && !filepath.IsAbs(dir) {
		return serviceDirs{}, fmt.Errorf("%s=%q is relative; set it to an absolute path", api.CertDirEnv, dir)
	}
	named, err := serviceDirsOf(dataDir)
	if err != nil {
		return serviceDirs{}, err
	}
	data, err := securedir.Canonical(named.data, opts)
	if err != nil {
		return serviceDirs{}, fmt.Errorf("resolve data directory: %w", err)
	}
	cert, err := securedir.Canonical(named.cert, opts)
	if err != nil {
		return serviceDirs{}, fmt.Errorf("resolve certificate directory: %w", err)
	}
	return serviceDirs{data: data, cert: cert}, nil
}

func (d serviceDirs) all() []string { return []string{d.data, d.cert} }

// ensure creates the directories as private, or takes over an existing one
// that securedir can show was never untrusted. It is for service install and
// start, which run as SYSTEM or an Administrator.
func (d serviceDirs) ensure(opts securedir.Options) error {
	for _, dir := range d.all() {
		if err := securedir.Ensure(dir, opts); err != nil {
			return fmt.Errorf("secure %s: %w", dir, err)
		}
	}
	return nil
}

// verify refuses to start on a directory that is no longer private: a swapped
// owner, a planted link, or anything under it an unprivileged user can write.
func (d serviceDirs) verify(opts securedir.Options) error {
	for _, dir := range d.all() {
		if err := securedir.Verify(dir, opts); err != nil {
			return fmt.Errorf("verify %s: %w", dir, err)
		}
	}
	return nil
}

// prepareServiceDirs is the service's start-up check: resolve, ensure, verify.
func prepareServiceDirs(dataDir string, opts securedir.Options) (serviceDirs, error) {
	dirs, err := resolveServiceDirs(dataDir, opts)
	if err != nil {
		return serviceDirs{}, err
	}
	if err = dirs.ensure(opts); err != nil {
		return serviceDirs{}, err
	}
	if err = dirs.verify(opts); err != nil {
		return serviceDirs{}, err
	}
	return dirs, nil
}

// adminDataDir is the data directory of the daemon an administrator's command
// (setup, status, the CLI credential) is about: the installed service's, found
// the way that service finds it, so `sudo niac setup` reaches it whatever HOME
// sudo kept. On macOS sudo keeps the caller's HOME, and resolving through it
// named the caller's ~/.niac, which securedir then refused as not root's.
// NIAC_LIBRARY_ROOT moves it as it moves that daemon's: not on Windows, where
// the service has one directory. With no installed service it is the directory `niac daemon` uses for this user.
func adminDataDir() string {
	return resolveAdminDataDir(os.Getenv("NIAC_LIBRARY_ROOT"), runtime.GOOS, libraryroot.WindowsServiceDir(), isDir)
}

// checkServiceDataDir refuses a data directory that the installed service was given
// for itself on Linux or macOS, before anything in it is opened or made: updates
// work on the package's. On Windows the service has one directory.
func checkServiceDataDir() error {
	return hostservice.Service{
		Unit: "niac.service", Label: launchdLabel,
		DataDir: resolveAdminDataDir("", runtime.GOOS, libraryroot.WindowsServiceDir(), isDir),
	}.CheckDataDir(daemon.DefaultDataDir())
}

func resolveAdminDataDir(libraryRoot, goos, windowsDir string, isDir func(string) bool) string {
	if goos == "windows" && windowsDir != "" && isDir(windowsDir) {
		return windowsDir
	}
	if libraryRoot != "" {
		return filepath.Dir(libraryRoot)
	}
	switch goos {
	case "darwin":
		// The launchd service runs from macOSInstallDir with HOME set to it.
		if isDir(macOSInstallDir) {
			return macOSPackagedDataDir
		}
	case "windows": // No service: this user's own.
	default:
		// The systemd service has HOME=/var/lib/niac, and libraryroot.Default
		// prefers /var/lib/niac/library when it exists.
		if isDir(filepath.Join(packagedDataDir, "library")) {
			return packagedDataDir
		}
		if isDir(packagedDataDir) {
			return filepath.Join(packagedDataDir, ".niac")
		}
	}
	return daemon.DefaultDataDir()
}

// commandDataDir is the data directory a command on the library works in when
// none is named: the installed service's for an administrator, whose own home
// holds another one, and otherwise the caller's.
func commandDataDir() string {
	return resolveCommandDataDir(os.Geteuid(), adminDataDir(), daemon.DefaultDataDir(), isDir)
}

func resolveCommandDataDir(euid int, service, own string, isDir func(string) bool) string {
	const windowsHasNone = -1
	switch {
	case euid == 0 && isDir(filepath.Dir(service)):
		return service
	case euid == windowsHasNone && isDir(filepath.Join(service, "certs")):
		// Only an elevated prompt sees into it. The library may be elsewhere.
		return service
	default:
		return own
	}
}

// libraryUse is what a command does with the library.
type libraryUse int

const (
	readsLibrary libraryUse = iota
	// writesLibrary is refused for root where the library is another account's:
	// that account could not replace what root writes.
	writesLibrary
)

// commandLibrary is the library a command works on: the named one, or the one in
// commandDataDir.
func commandLibrary(named string, use libraryUse) (string, error) {
	own := libraryroot.Default()
	library := filepath.Join(commandDataDir(), "library")
	switch {
	case named != "":
		library = named
	case os.Getenv("NIAC_LIBRARY_ROOT") != "":
		library = own
	case library != own:
		// Root would otherwise start to work in a directory it has never used.
		use = writesLibrary
	case runtime.GOOS == "windows" && isDir(libraryroot.WindowsServiceDir()):
		fmt.Fprintf(os.Stderr, "Using your own library, %s. For the installed service's, "+
			"run this command from an elevated prompt.\n", own)
	}
	if os.Geteuid() != 0 || use == readsLibrary {
		return library, nil
	}
	if owner := otherOwner(library); owner != "" {
		return "", fmt.Errorf("the library %s belongs to %s, not to root: run this command as `%s`, "+
			"with the files it reads or writes where %s can reach them, such as /tmp",
			library, owner, asAccount(owner), owner)
	}

	return library, nil
}

// asAccount is how root runs niac as account. The container image has no sudo.
func asAccount(account string) string {
	if _, err := exec.LookPath("sudo"); err != nil && (isFile("/.dockerenv") || isFile("/run/.containerenv")) {
		return "docker exec -u " + strings.TrimPrefix(account, "#") + " <container> niac ..."
	}

	return "sudo -H -u " + account + " niac ..."
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
