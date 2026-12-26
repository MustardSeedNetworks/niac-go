package main

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
)

// isolateDataDir points NIAC's data directory at a temporary one for the test,
// so nothing here touches the operator's real ~/.niac lock file.
func isolateDataDir(t *testing.T) {
	t.Helper()

	root := t.TempDir()
	t.Setenv("NIAC_LIBRARY_ROOT", filepath.Join(root, "library"))

	if got := daemon.DefaultDataDir(); got != root {
		t.Fatalf("DefaultDataDir() = %q, want %q", got, root)
	}
}

// The whole point of the lock: a one-shot run beside a live daemon must be
// refused, and refused by name, rather than opening the same database and
// library underneath it.
func TestOnceIsRefusedWhileAnotherInstanceHoldsTheDataDirectory(t *testing.T) {
	isolateDataDir(t)

	held, err := instance.Acquire(daemon.DefaultDataDir())
	if err != nil {
		t.Fatalf("acquiring the lock for the test holder: %v", err)
	}
	t.Cleanup(func() { _ = held.Release() })
	if portErr := held.Publish(netip.MustParseAddrPort("127.0.0.1:8445"), ""); portErr != nil {
		t.Fatalf("recording the holder's port: %v", portErr)
	}

	lock, onceErr := onceInstanceLock()
	if onceErr == nil {
		_ = lock.Release()
		t.Fatal("a one-shot run took the lock while another instance held it")
	}

	var coded codedError
	if !errors.As(onceErr, &coded) || coded.code != onceExitConfig {
		t.Fatalf("refusal did not carry exit code %d: %#v", onceExitConfig, onceErr)
	}

	message := onceErr.Error()
	for _, want := range []string{
		"another instance is already running",
		strconv.Itoa(os.Getpid()),
		"8445",
		"niac simulation start",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("refusal %q does not name %q", message, want)
		}
	}
}

// Alone, a one-shot run behaves as it always did: it takes the lock, and hands
// it back so the next run -- or the daemon -- can start.
func TestOnceTakesAndReleasesTheLockWhenNothingHoldsIt(t *testing.T) {
	isolateDataDir(t)

	lock, err := onceInstanceLock()
	if err != nil {
		t.Fatalf("onceInstanceLock() on a free data directory: %v", err)
	}
	if releaseErr := lock.Release(); releaseErr != nil {
		t.Fatalf("releasing: %v", releaseErr)
	}

	next, err := onceInstanceLock()
	if err != nil {
		t.Fatalf("the data directory was not free after Release: %v", err)
	}
	if releaseErr := next.Release(); releaseErr != nil {
		t.Fatalf("releasing the second lock: %v", releaseErr)
	}
}

// The daemon takes the same lock on the same key, which is what makes the
// one-shot refusal above true rather than theoretical.
func TestTheDaemonIsRefusedByALiveInstanceToo(t *testing.T) {
	isolateDataDir(t)

	held, err := instance.Acquire(daemon.DefaultDataDir())
	if err != nil {
		t.Fatalf("acquiring the lock for the test holder: %v", err)
	}
	t.Cleanup(func() { _ = held.Release() })

	lock, daemonErr := acquireInstanceLock()
	if daemonErr == nil {
		_ = lock.Release()
		t.Fatal("a second daemon took the lock while another instance held it")
	}

	var heldErr *instance.HeldError
	if !errors.As(daemonErr, &heldErr) {
		t.Fatalf("the daemon's refusal is not a *instance.HeldError: %#v", daemonErr)
	}
	if heldErr.PID != os.Getpid() {
		t.Errorf("refusal names pid %d, want %d", heldErr.PID, os.Getpid())
	}
}

// changingCommands are the commands that change the data directory themselves.
func changingCommands(t *testing.T, dataDir string) map[string]func() error {
	t.Helper()
	return map[string]func() error{
		"once": func() error {
			_, err := onceInstanceLock()
			return err
		},
		"content install": func() error { return installLocally(contentInstallArgs{}, dataDir) },
		"setup": func() error {
			cmd := &cobra.Command{}
			cmd.SetIn(strings.NewReader("a long enough passphrase\n"))
			return runSetup(cmd, setupOptions{dataDir: dataDir, updates: "off"})
		},
		"restore": func() error {
			return runRestore(filepath.Join(t.TempDir(), "b.tar.gz"), &supportOptions{force: true})
		},
		"token create": func() error {
			_, err := addToFile(filepath.Join(dataDir, "tokens.json"), tokenfile.Entry{Name: "a"})
			return err
		},
	}
}

// beginUpdate leaves what an update that is under way has beside dataDir.
func beginUpdate(t *testing.T, dataDir string) {
	t.Helper()
	work := filepath.Join(filepath.Dir(dataDir), ".niac-update-1")
	if err := os.Mkdir(work, 0o700); err != nil {
		t.Fatal(err)
	}
	attempt := []byte(`{"from":"1.0.0","to":"1.1.0"}`)
	if err := os.WriteFile(filepath.Join(work, "attempt.json"), attempt, 0o600); err != nil {
		t.Fatal(err)
	}
}

// After a shutdown that ran out of time, this process may still write.
func TestTheLockStaysWhileTheDaemonIsStillStopping(t *testing.T) {
	isolateDataDir(t)
	dataDir := daemon.DefaultDataDir()
	held := func() bool {
		t.Helper()
		_, running, err := instance.Probe(dataDir)
		if err != nil {
			t.Fatal(err)
		}
		return running
	}
	lock, err := acquireInstanceLock()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Release() })

	releaseInstance(lock, fmt.Errorf("failed to shutdown daemon: %w", daemon.ErrStillStopping))
	if !held() {
		t.Error("the data directory is free while the daemon is still stopping")
	}
	releaseInstance(lock, errors.New("a request outlived the shutdown"))
	if held() {
		t.Error("the data directory is not free after the daemon has stopped")
	}
}

// An update that is under way, or was cut off before it replaced any data, may
// still be undone, and what a command changed meanwhile with it. The service
// has to start all the same: the update waits for that.
func TestNothingChangesDataWhileAnUpdateIsUnfinished(t *testing.T) {
	isolateDataDir(t)
	dataDir := daemon.DefaultDataDir()
	beginUpdate(t, dataDir)
	for name, run := range changingCommands(t, dataDir) {
		if err := run(); !errors.Is(err, update.ErrUnfinished) {
			t.Errorf("%s = %v, want the refusal", name, err)
		}
	}
	if entries, err := os.ReadDir(dataDir); err != nil || len(entries) != 0 {
		t.Errorf("the refused commands left %v in the data directory (%v)", entries, err)
	}
	lock, err := acquireInstanceLock()
	if err != nil {
		t.Fatalf("the service does not start: %v", err)
	}
	if err = lock.Release(); err != nil {
		t.Fatal(err)
	}
}

// The service's own account cannot see the updater's records beside the data
// directory, and goes by what an update leaves in it.
func TestTheServiceAccountSeesAnUnfinishedUpdate(t *testing.T) {
	if update.Privileged() {
		t.Skip("only an account without rights goes by the data directory")
	}
	isolateDataDir(t)
	mark := filepath.Join(daemon.DefaultDataDir(), unansweredMark)
	writeUnder(t, mark, `{"version":"0.0.0"}`)
	if _, err := onceInstanceLock(); !errors.Is(err, update.ErrUnfinished) {
		t.Errorf("a one-shot run = %v, want the refusal", err)
	}
	if isGone(mark) {
		t.Error("a one-shot run took the mark back")
	}
}

// However a token file in the data directory is spelled, the refusal finds it.
func TestATokenFileIsFoundInTheDataDirectory(t *testing.T) {
	isolateDataDir(t)
	dataDir := daemon.DefaultDataDir()
	elsewhere := t.TempDir()
	link := filepath.Join(elsewhere, "link")
	if err := os.Symlink(dataDir, link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	if err := os.Symlink(filepath.Join(elsewhere, "gone"), filepath.Join(elsewhere, "dangling")); err != nil {
		t.Fatal(err)
	}
	beginUpdate(t, dataDir)
	t.Chdir(dataDir)
	paths := []string{"tokens.json", filepath.Join(link, "tokens.json")}
	if other := strings.ToUpper(dataDir); isDir(other) {
		paths = append(paths, filepath.Join(other, "tokens.json"))
	}
	entry := tokenfile.Entry{Name: "a"}
	for _, path := range paths {
		if _, err := addToFile(path, entry); !errors.Is(err, update.ErrUnfinished) {
			t.Errorf("%s: %v, want the refusal", path, err)
		}
	}
	if _, inside, err := dataDirOf(filepath.Join(elsewhere, "dangling", "tokens.json")); err == nil {
		t.Errorf("a link that leads nowhere: inside = %v, want an error", inside)
	}
	if _, inside, err := dataDirOf(filepath.Join(elsewhere, "new", "tokens.json")); err != nil || inside {
		t.Errorf("a file elsewhere: inside = %v, %v", inside, err)
	}
}

func TestATokenChangeSaysWhenAnUpdateBeganDuringIt(t *testing.T) {
	isolateDataDir(t)
	dataDir := daemon.DefaultDataDir()
	path := filepath.Join(dataDir, "tokens.json")
	entry, err := tokenfile.NewEntry("a", tokenfile.NewToken(), "read-only")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = addToFile(path, entry); err != nil {
		t.Fatal(err)
	}
	_, err = editTokenFile(path, func(_ string, file *tokenfile.File) error {
		unsettled := []byte(`{"outcome":"unsettled"}`)
		if writeErr := os.WriteFile(filepath.Join(dataDir, update.StatusName), unsettled, 0o600); writeErr != nil {
			return writeErr
		}
		file.Revoke("a")
		return nil
	})
	if !errors.Is(err, errChangeAtRisk) {
		t.Errorf("revoke = %v, want it to say that the update may undo it", err)
	}
	if held, readErr := tokenfile.ReadFile(path); readErr != nil || len(held.Tokens) != 0 {
		t.Errorf("the token is still there: %v, %v", held.Tokens, readErr)
	}
}

func TestAStartWithWrongSettingsNeedsTheOperator(t *testing.T) {
	isolateDataDir(t)
	t.Setenv("XPC_SERVICE_NAME", "")
	for name, options := range map[string]*daemonOptions{
		"attachment policy": {attachmentPolicies: []string{"="}},
		"public origin":     {publicOrigin: "not an origin"},
		"certificate alone": {tlsCert: "operator.crt"},
		"storage path":      {storagePath: "../niac.db"},
	} {
		err := runDaemon(options, versionInfo{})
		if got := exitCodeForError(err); got != exitNeedsOperator {
			t.Errorf("%s: exit status %d (%v), want %d", name, got, err, exitNeedsOperator)
		}
	}
}

func TestRestoreIsRefusedWhileTheDaemonRuns(t *testing.T) {
	isolateDataDir(t)
	held, err := instance.Acquire(daemon.DefaultDataDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Release() })
	err = runRestore(filepath.Join(t.TempDir(), "b.tar.gz"), &supportOptions{force: true})
	if _, ok := errors.AsType[*instance.HeldError](err); !ok || !strings.Contains(err.Error(), "stop the daemon") {
		t.Errorf("restore = %v, want it to ask for the daemon to be stopped", err)
	}
}

// The status in niac.service and the label in com.niac.plist are each one
// contract in two places.
func TestARefusedStartIsNotRepeated(t *testing.T) {
	for _, unit := range []struct{ path, want string }{
		{"deploy/systemd/niac.service", "\nRestartPreventExitStatus=78\n"},
		{"deploy/launchd/com.niac.plist", "<key>Label</key>\n    <string>com.niac</string>"},
		{"deploy/launchd/com.niac.plist", "<key>SuccessfulExit</key>\n        <false/>"},
	} {
		data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(unit.path)))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.ReplaceAll(string(data), "\r\n", "\n"), unit.want) {
			t.Errorf("%s does not contain %q", unit.path, unit.want)
		}
	}
	for job, want := range map[string]int{"com.niac": 0, "": 78, "application.com.apple.Terminal.1": 78} {
		if got := needsOperatorStatus(job); got != want {
			t.Errorf("needsOperatorStatus(%q) = %d, want %d", job, got, want)
		}
	}
}

// The packaged service takes `systemctl reload`, which serves a renewed certificate.
func TestThePackagedServiceCanBeReloaded(t *testing.T) {
	unit, err := os.ReadFile(filepath.Join("..", "..", "deploy", "systemd", "niac.service"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ReplaceAll(string(unit), "\r\n", "\n"), "\nExecReload=/bin/kill -HUP $MAINPID\n") {
		t.Error("niac.service has no ExecReload that sends SIGHUP")
	}
}

// An update cut off by a power failure can leave the data of two versions.
func TestNothingStartsOnHalfReplacedData(t *testing.T) {
	isolateDataDir(t)
	dataDir := daemon.DefaultDataDir()
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, update.MixedName), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	commands := changingCommands(t, dataDir)
	commands["daemon"] = func() error { return runDaemon(&daemonOptions{}, versionInfo{}) }
	commands["backup"] = func() error {
		return runBackup(filepath.Join(t.TempDir(), "b.tar.gz"), &supportOptions{})
	}
	for name, run := range commands {
		err := run()
		if !errors.Is(err, update.ErrStateMixed) || !strings.Contains(err.Error(), "sudo niac update") {
			t.Errorf("%s = %v, want the refusal and the command that finishes the update", name, err)
		}
	}
	if err := runSupportBundle(filepath.Join(t.TempDir(), "s.tar.gz"), &supportOptions{}); err != nil {
		t.Errorf("support-bundle = %v, want a bundle: support needs to see this", err)
	}
	if entries, err := os.ReadDir(dataDir); err != nil || len(entries) != 1 {
		t.Errorf("the refused commands left %v in the data directory (%v)", entries, err)
	}
}
