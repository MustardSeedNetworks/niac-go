// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

const (
	testServiceUID = 12345
	rootOnly       = "root's own"
	commandLimit   = 30 * time.Second

	// needRootEnv fails these tests instead of skipping them, for the CI job that
	// runs them as root.
	needRootEnv = "NIAC_TEST_NEED_ROOT"
)

// packagedInstall is an install as a package leaves it: a directory of the
// service's account, below one only root can write.
type packagedInstall struct {
	t                                *testing.T
	state, dataDir, library, outside string
	admin, bundle                    string
}

func needRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		return
	}
	if os.Getenv(needRootEnv) != "" {
		t.Fatal("not root")
	}
	t.Skip("needs root to act as another account")
}

func newPackagedInstall(t *testing.T) packagedInstall {
	t.Helper()
	needRoot(t)
	base := t.TempDir()
	// As /var/lib, which the account can enter.
	for _, dir := range []string{filepath.Dir(base), base} {
		must(t, os.Chmod(dir, 0o755))
	}
	state := filepath.Join(base, "state")
	p := packagedInstall{
		t: t, state: state, dataDir: filepath.Join(state, ".niac"),
		library: filepath.Join(state, ".niac", "library"),
		outside: filepath.Join(base, "outside"), admin: filepath.Join(base, "admin"),
	}
	for _, dir := range []string{p.state, p.outside, p.admin} {
		must(t, os.Mkdir(dir, 0o700))
	}
	p.giveToService(p.state)
	p.bundle = writeBundleFile(t, p.admin)

	return p
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (p packagedInstall) giveToService(paths ...string) {
	p.t.Helper()
	for _, path := range paths {
		must(p.t, os.Lchown(path, testServiceUID, testServiceUID))
	}
}

// asRoot runs a command the way sudo does.
func (p packagedInstall) asRoot(args ...string) (string, error) {
	p.t.Helper()
	// None waits for anything: one that does has opened a pipe.
	ctx, cancel := context.WithTimeout(p.t.Context(), commandLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	cmd.Env = append(os.Environ(), commandEnv+"=1", "HOME="+p.admin, "NIAC_LIBRARY_ROOT="+p.library)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		p.t.Errorf("%v did not end: %s", args, out)
	}

	return string(out), err
}

// A daemon that root starts where the service's account can change things is
// refused, and leaves nothing behind.
func TestRootCommandsStartNoDaemonOnTheServicesData(t *testing.T) {
	needRoot(t)
	for name, args := range map[string][]string{
		"the data directory":        nil,
		"the certificate directory": {"--cert-dir", "certs"},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPackagedInstall(t)
			home := p.state
			if args != nil {
				args[1], home = filepath.Join(p.state, args[1]), filepath.Join(p.admin, "home")
				must(t, os.Mkdir(home, 0o700))
			}
			ctx, cancel := context.WithTimeout(t.Context(), commandLimit)
			defer cancel()
			args = append([]string{"daemon", "--listen", "127.0.0.1:0"}, args...)
			cmd := exec.CommandContext(ctx, os.Args[0], args...)
			cmd.Dir = home
			cmd.Env = append(os.Environ(), commandEnv+"=1", "HOME="+home, "NIAC_LIBRARY_ROOT=")
			out, err := cmd.CombinedOutput()
			if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != exitNeedsOperator {
				t.Errorf("the daemon ended with %v, want exit status %d: %s", err, exitNeedsOperator, out)
			}
			for _, dir := range []string{p.state, home} {
				if entries, readErr := os.ReadDir(dir); readErr != nil || len(entries) != 0 {
					t.Errorf("it left %v in %s (%v): %s", entries, dir, readErr, out)
				}
			}
		})
	}
}

// A one-shot run stays root, so in the service's data directory it is refused
// before it reads or leaves anything there. In root's own it goes on: this one
// ends at an interface that does not exist.
func TestRootCommandsRunNoSessionOnTheServicesData(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only the Linux service has an account of its own")
	}
	p := newPackagedInstall(t)
	config := filepath.Join(p.admin, "lab.yaml")
	must(t, os.WriteFile(config, []byte("devices: []\n"), 0o600))
	args := []string{"daemon", "--once", "niac-none0", config, "--storage", "disabled"}

	out, err := p.asRoot(args...)
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != onceExitConfig ||
		!strings.Contains(out, "belongs to user id 12345, not to root") {
		t.Errorf("a run on the service's data ended with %v: %s", err, out)
	}
	if entries, readErr := os.ReadDir(p.state); readErr != nil || len(entries) != 0 {
		t.Errorf("it left %v (%v)", entries, readErr)
	}

	p.library = filepath.Join(p.admin, "own", "library")
	if out, err = p.asRoot(args...); err == nil || strings.Contains(out, "not to root") {
		t.Errorf("a run on root's own data ended with %v: %s", err, out)
	}
}

// The commands find the installed service's data by themselves, also once they
// run as its account.
func TestRootSupportBundleHoldsTheInstalledLibrary(t *testing.T) {
	makeInstalledLibrary(t)
	const setupCode = "ABCDE-FGHJK-23456-MNPQR"
	codeFile := account.DirsUnder(filepath.Join(packagedDataDir, ".niac")).CodeFiles()[0]
	must(t, os.MkdirAll(filepath.Dir(codeFile), 0o700))
	must(t, os.WriteFile(codeFile, []byte(setupCode+"\n"), 0o600))
	must(t, os.WriteFile(filepath.Join(packagedDataDir, ".niac", "niac.log"),
		[]byte("a line of the log with "+setupCode+"\n"), 0o600))
	own := func(path string, _ fs.DirEntry, err error) error {
		return errors.Join(err, os.Lchown(path, testServiceUID, testServiceUID))
	}
	must(t, filepath.WalkDir(filepath.Join(packagedDataDir, ".niac"), own))
	for log, want := range map[string]string{"niac.log": "logs/niac.log", "missing.log": ""} {
		bundle := filepath.Join(t.TempDir(), "support.tar.gz")
		cmd := exec.CommandContext(t.Context(), os.Args[0], "support-bundle", bundle,
			"--log", filepath.Join(packagedDataDir, ".niac", log))
		cmd.Env = append(os.Environ(), commandEnv+"=1")
		if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "(1 scenarios)") {
			t.Fatalf("%s: %v %s", log, err, out)
		}
		names, content := readArchive(t, bundle)
		if !strings.Contains(names, "mine.yaml") || !strings.Contains(names, want) {
			t.Errorf("%s: the bundle holds %s", log, names)
		}
		if strings.Contains(content, setupCode) || want != "" && !strings.Contains(content, "a line of the log") {
			t.Errorf("%s: the bundle carries the setup code, or not the log:\n%s", log, content)
		}
	}
}

// readArchive returns the names of what the archive holds, and all its content.
func readArchive(t *testing.T, path string) (string, string) {
	t.Helper()
	file, err := os.Open(path)
	must(t, err)
	defer func() { _ = file.Close() }()
	packed, err := gzip.NewReader(file)
	must(t, err)
	var names, all strings.Builder
	for archive := tar.NewReader(packed); ; {
		header, nextErr := archive.Next()
		if errors.Is(nextErr, io.EOF) {
			return names.String(), all.String()
		}
		must(t, nextErr)
		names.WriteString(header.Name + " ")
		_, err = io.Copy(&all, archive)
		must(t, err)
	}
}

func (p packagedInstall) tokenFile() string { return filepath.Join(p.dataDir, "tokens.json") }

// setUp is every command that fills an install.
func (p packagedInstall) setUp() {
	p.t.Helper()
	for _, args := range [][]string{
		{"setup", "--generate-password", "--updates", "off"},
		{"content", "install", "--bundle", p.bundle},
		{"token", "create", "--name", "first", "--scope", "admin", "--token-file", p.tokenFile()},
	} {
		if out, err := p.asRoot(args...); err != nil {
			p.t.Fatalf("%v: %v %s", args, err, out)
		}
	}
}

// A bundle of named scenarios does not need the library, whose owner may be
// someone else. One of the library does, and says what to do instead.
func TestRootCommandsBundleNamedScenariosBesideAnotherLibrary(t *testing.T) {
	p := newPackagedInstall(t)
	p.setUp()
	const other = testServiceUID + 1
	beside := filepath.Dir(p.admin)
	library, scenario := filepath.Join(beside, "library"), filepath.Join(beside, "named.yaml")
	must(t, os.Mkdir(library, 0o755))
	must(t, os.Lchown(library, other, other))
	must(t, os.WriteFile(scenario, []byte(testScenario), 0o644))
	if out, err := p.asRoot("support-bundle", filepath.Join(p.admin, "named.tar.gz"),
		"--library", library, "--config", scenario); err != nil {
		t.Errorf("with --config: %v %s", err, out)
	}
	if out, err := p.asRoot("support-bundle", filepath.Join(p.admin, "library.tar.gz"),
		"--library", library); err == nil || !strings.Contains(out, "--config") {
		t.Errorf("without: %v %s", err, out)
	}

	pipe := filepath.Join(p.dataDir, "niac.log")
	must(t, syscall.Mkfifo(pipe, 0o600))
	p.giveToService(pipe)
	if out, err := p.asRoot("support-bundle", filepath.Join(p.admin, "pipe.tar.gz"), "--log", pipe); err == nil {
		t.Errorf("a pipe was taken for the log: %s", out)
	}
}

func ownerUID(t *testing.T, path string) int {
	t.Helper()
	info, err := os.Lstat(path)
	must(t, err)
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatal("no owner")
	}

	return int(st.Uid)
}

// What the commands leave is the service's, or it could not use it, and the
// archives are the administrator's.
func TestRootCommandsWorkAsTheServiceAccount(t *testing.T) {
	p := newPackagedInstall(t)
	p.setUp()
	backup, bundle := filepath.Join(p.admin, "backup.tar.gz"), filepath.Join(p.admin, "support.tar.gz")
	log := filepath.Join(p.admin, "niac.log")
	must(t, os.WriteFile(log, []byte("a line of the log\n"), 0o600))
	for _, args := range [][]string{
		{"token", "list", "--token-file", p.tokenFile()},
		{"token", "revoke", "--name", "first", "--token-file", p.tokenFile()},
		{"backup", backup},
		{"support-bundle", bundle, "--log", log},
		{"restore", backup, "--force"},
		{"list", "walks"},
	} {
		if out, err := p.asRoot(args...); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}

	files := 0
	must(t, filepath.WalkDir(p.state, func(path string, _ fs.DirEntry, err error) error {
		files++
		if err == nil && ownerUID(t, path) != testServiceUID {
			t.Errorf("%s belongs to %d", path, ownerUID(t, path))
		}
		return err
	}))
	if files < 10 {
		t.Errorf("only %d files were left to check", files)
	}
	for _, archive := range []string{backup, bundle} {
		if info, err := os.Stat(archive); err != nil || info.Size() == 0 || ownerUID(t, archive) != 0 {
			t.Errorf("%s is not the administrator's archive: %v", archive, err)
		}
	}
}

// The service's account can put a link where NIAC's files belong. A command then
// reads and changes nothing that account could not, and leaves no archive of it.
func TestRootCommandsFollowNothingTheServicePlanted(t *testing.T) {
	needRoot(t)
	for name, at := range map[string]func(packagedInstall) string{
		"the data directory": func(p packagedInstall) string { return p.dataDir },
		"the library":        func(p packagedInstall) string { return p.library },
		"a library folder":   func(p packagedInstall) string { return filepath.Join(p.library, "networks") },
		"the sign-in store":  func(p packagedInstall) string { return filepath.Join(p.dataDir, "auth") },
	} {
		t.Run(name, func(t *testing.T) { p := newPackagedInstall(t); p.setUp(); p.plantAndRun(at(p), p.outside) })
	}
	for name, file := range map[string]string{
		"the token file":    "tokens.json",
		"the token lock":    ".tokens.json.lock",
		"the instance lock": ".instance.lock",
		"the update lock":   "run.lock",
	} {
		t.Run(name, func(t *testing.T) {
			p := newPackagedInstall(t)
			p.setUp()
			p.plantAndRun(filepath.Join(p.dataDir, file), filepath.Join(p.outside, "secret.yaml"))
		})
	}
}

// Opening a pipe waits for its other end, which the service's account need never
// open.
func TestRootCommandsWaitForNoPipe(t *testing.T) {
	needRoot(t)
	for _, at := range []string{
		"", "auth", "cli", "cli/token", "alerts.json", "certs", "library", "library/networks",
		"library/networks/planted.yaml", "library/walks", "library/walks/planted.walk", "library/captures",
		"tokens.json", ".tokens.json.lock", ".instance.lock", "run.lock", "update.json", "update-status.json",
		"update-mixed.json", "update-live.json",
	} {
		t.Run(at, func(t *testing.T) {
			p := newPackagedInstall(t)
			p.setUp()
			p.plantAndRun(filepath.Join(p.dataDir, at), "")
		})
	}
}

// plantAndRun puts a link to target at path, or a pipe if there is no target, and
// runs every command that works on the install.
func (p packagedInstall) plantAndRun(path, target string) {
	p.t.Helper()
	good := filepath.Join(p.admin, "good.tar.gz")
	if out, err := p.asRoot("backup", good); err != nil {
		p.t.Fatalf("backup: %v %s", err, out)
	}
	secret := filepath.Join(p.outside, "secret.yaml")
	must(p.t, os.WriteFile(secret, []byte(rootOnly), 0o600))
	must(p.t, os.RemoveAll(path))
	if target == "" {
		if _, err := os.Stat(filepath.Dir(path)); err != nil {
			must(p.t, os.Mkdir(filepath.Dir(path), 0o700))
			p.giveToService(filepath.Dir(path))
		}
		must(p.t, syscall.Mkfifo(path, 0o600))
	} else {
		must(p.t, os.Symlink(target, path))
	}
	p.giveToService(path)

	stolen, bundle := filepath.Join(p.admin, "stolen.tar.gz"), filepath.Join(p.admin, "support.tar.gz")
	for _, args := range [][]string{
		{"backup", stolen},
		{"support-bundle", bundle, "--log", filepath.Join(p.dataDir, "secret.yaml")},
		{"restore", good, "--force"},
		{"content", "install", "--bundle", p.bundle, "--force"},
		{"token", "create", "--name", "x", "--scope", "admin", "--token-file", p.tokenFile()},
		{"token", "list", "--token-file", p.tokenFile()},
		{"list", "walks"},
		{"list", "scenarios"},
		{"content", "list"},
		{"status"},
		{"setup", "--generate-password", "--updates", "off"},
	} {
		out, _ := p.asRoot(args...)
		if strings.Contains(out, rootOnly) {
			p.t.Errorf("%v shows root's file: %s", args, out)
		}
		if content, err := os.ReadFile(secret); err != nil || string(content) != rootOnly {
			p.t.Fatalf("%v changed root's file: %q, %v; %s", args, content, err, out)
		}
		if entries, err := os.ReadDir(p.outside); err != nil || len(entries) != 1 {
			p.t.Fatalf("%v made %v in root's directory (%v): %s", args, entries, err, out)
		}
		if ownerUID(p.t, p.outside) != 0 || ownerUID(p.t, secret) != 0 {
			p.t.Fatalf("%v gave root's file away: %s", args, out)
		}
	}
	if target == p.outside { // else the library itself was whole
		p.wantNoSecretIn(stolen)
		p.wantNoSecretIn(bundle)
	}
}

func (p packagedInstall) wantNoSecretIn(archive string) {
	p.t.Helper()
	file, err := os.Open(archive)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	must(p.t, err)
	defer func() { _ = file.Close() }()
	packed, err := gzip.NewReader(file)
	if errors.Is(err, io.EOF) {
		return // left empty, where the account may not remove it
	}
	must(p.t, err)
	content, err := io.ReadAll(packed)
	if err != nil || strings.Contains(string(content), rootOnly) {
		p.t.Errorf("%s: %v, or it holds root's file", archive, err)
	}
}
