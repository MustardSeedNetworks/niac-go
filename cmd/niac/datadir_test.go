package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
)

// serviceTree points the service's certificate directory at a temporary
// ProgramData and returns its root; tests pass <root>/NiAC as the data
// directory.
func serviceTree(t *testing.T) string {
	t.Helper()
	programData := t.TempDir()
	t.Setenv("NIAC_CERT_DIR", filepath.Join(programData, "NiAC", "certs"))
	return programData
}

func TestPrepareServiceDirsCreatesPrivateDirs(t *testing.T) {
	programData := serviceTree(t)
	opts := testDirOptions(t)

	dirs, err := prepareServiceDirs(filepath.Join(programData, "NiAC"), opts)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := securedir.Canonical(filepath.Join(programData, "NiAC"), opts)
	if err != nil {
		t.Fatal(err)
	}
	if dirs.data != canonical || dirs.cert != filepath.Join(canonical, "certs") {
		t.Fatalf("dirs = %+v, want data %s and certs beneath it", dirs, canonical)
	}
	for _, dir := range dirs.all() {
		if verifyErr := securedir.Verify(dir, opts); verifyErr != nil {
			t.Errorf("Verify(%s) = %v", dir, verifyErr)
		}
	}
	if _, err = prepareServiceDirs(filepath.Join(programData, "NiAC"), opts); err != nil {
		t.Fatalf("second start over the prepared directories: %v", err)
	}
}

// The update refuses what the service would not start on, so both look at the same
// directories, a certificate directory kept elsewhere included.
func TestTheUpdaterChecksWhatTheServiceVerifies(t *testing.T) {
	opts := testDirOptions(t)
	dataDir := filepath.Join(serviceTree(t), "NiAC")
	for _, certDir := range []string{filepath.Join(dataDir, "certs"), filepath.Join(t.TempDir(), "certs")} {
		t.Setenv("NIAC_CERT_DIR", certDir)
		verified, err := prepareServiceDirs(dataDir, opts)
		if err != nil {
			t.Fatal(err)
		}
		var checked []string
		for _, dir := range updateCLI(io.Discard, versionInfo{}, dataDir, opts).ServiceDirs {
			resolved, resolveErr := securedir.Canonical(dir, opts)
			if resolveErr != nil {
				t.Fatal(resolveErr)
			}
			checked = append(checked, resolved)
		}
		if !slices.Equal(checked, verified.all()) {
			t.Errorf("the updater checks %v, the service verifies %v", checked, verified.all())
		}
	}
}

// The updater runs in a task of its own, so it reads what is set for the service.
func TestTheServicesOwnCertificateDirectoryIsRead(t *testing.T) {
	for want, env := range map[string][]string{
		"":         {"NIAC_LISTEN_ADDR=0.0.0.0:8445", "NIAC_CERT_DIR_OLD=D:\\old"},
		`D:\certs`: {"", "NIAC_LISTEN_ADDR=0.0.0.0:8445", `Niac_Cert_Dir=D:\certs`},
		`D:\a=b`:   {`NIAC_CERT_DIR=D:\a=b`},
	} {
		if got := certDirIn(env); got != want {
			t.Errorf("certDirIn(%q) = %q, want %q", env, got, want)
		}
	}
}

func TestPrepareServiceDirsRefusesLinkedDataDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("securedir follows a link an Administrator owns; the install job's junction cases cover Windows")
	}
	programData := serviceTree(t)
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(programData, "NiAC")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}

	_, err := prepareServiceDirs(filepath.Join(programData, "NiAC"), testDirOptions(t))
	if !errors.Is(err, securedir.ErrReparsePoint) {
		t.Fatalf("prepareServiceDirs over a linked data directory = %v, want ErrReparsePoint", err)
	}
}

func TestPrepareServiceDirsRefusesWritableContent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows judges ACLs, which the install job's refusal cases exercise")
	}
	programData := serviceTree(t)
	dataDir := filepath.Join(programData, "NiAC")
	if err := os.Mkdir(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	planted := filepath.Join(dataDir, "planted.pem")
	if err := os.WriteFile(planted, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(planted, 0o666); err != nil {
		t.Fatal(err)
	}

	_, err := prepareServiceDirs(filepath.Join(programData, "NiAC"), testDirOptions(t))
	if !errors.Is(err, securedir.ErrUnsafeAccess) {
		t.Fatalf("prepareServiceDirs with a world-writable file = %v, want ErrUnsafeAccess", err)
	}
}

func TestResolveServiceDirsRefusesRelativeCertDir(t *testing.T) {
	programData := serviceTree(t)
	t.Setenv("NIAC_CERT_DIR", "certs")
	if _, err := resolveServiceDirs(filepath.Join(programData, "NiAC"), testDirOptions(t)); err == nil {
		t.Fatal("resolveServiceDirs accepted a relative certificate directory")
	}
}

// An account that an earlier release put into the library must not look like a
// new install, which offers whoever comes first to set NIAC up.
func TestAnAccountInTheLibraryIsNotANewInstall(t *testing.T) {
	data := t.TempDir()
	library := filepath.Join(data, "library")
	inLibrary, inData := account.DirsUnder(library).Store, account.DirsUnder(data).Store
	t.Setenv("NIAC_LIBRARY_ROOT", library+string(filepath.Separator))

	if err := checkAccountPlace(daemon.DefaultDataDir()); err != nil {
		t.Errorf("a new install is refused: %v", err)
	}
	if err := os.MkdirAll(inLibrary, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := checkAccountPlace(daemon.DefaultDataDir()); err != nil {
		t.Errorf("an empty auth directory counts as an account: %v", err)
	}
	for _, name := range credstore.Files() {
		if err := os.WriteFile(filepath.Join(inLibrary, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	err := checkAccountPlace(daemon.DefaultDataDir())
	if err == nil || !strings.Contains(err.Error(), library) || !strings.Contains(err.Error(), data+":") {
		t.Fatalf("checkAccountPlace = %v, want a refusal that names %s and %s", err, library, data)
	}
	if _, _, err = checkedDaemonDirs(&daemonOptions{certDir: t.TempDir()}); err == nil ||
		!strings.Contains(err.Error(), "NIAC's account") {
		t.Errorf("the daemon starts, or refuses for another reason: %v", err)
	}
	setup := setupOptions{updates: "off", generate: true}
	if err = runSetup(new(cobra.Command), setup); err == nil || !strings.Contains(err.Error(), "NIAC's account") {
		t.Errorf("niac setup makes a second account, or refuses for another reason: %v", err)
	}
	if err = os.Rename(inLibrary, inData); err != nil {
		t.Fatal(err)
	}
	if err = checkAccountPlace(daemon.DefaultDataDir()); err != nil {
		t.Errorf("still refused after the move: %v", err)
	}
}
