package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/password"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

func runSetupCmd(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "niac"}
	addSetupCommand(root)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetIn(strings.NewReader(stdin))
	root.SetArgs(append([]string{"setup"}, args...))
	err := root.Execute()
	return out.String(), err
}

func storedAccount(t *testing.T, dataDir string) credstore.Account {
	t.Helper()
	return accountTrusting(t, dataDir, securedir.Options{})
}

func accountTrusting(t *testing.T, dataDir string, trust securedir.Options) credstore.Account {
	t.Helper()
	canonical, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	store, err := credstore.Open(account.DirsUnder(canonical).Store, credstore.Options{Trust: trust})
	if err != nil {
		t.Fatal(err)
	}
	acct, err := store.Account()
	if err != nil {
		t.Fatal(err)
	}
	return acct
}

const setupTestPassword = "correct horse battery staple 42"

func TestSetupCommandGeneratesAndPrintsThePasswordOnce(t *testing.T) {
	password.UseTestCost()
	dir := t.TempDir()
	out, err := runSetupCmd(t, "", "--generate-password", "--data-dir", dir)
	if err != nil {
		t.Fatalf("setup: %v (%s)", err, out)
	}
	_, printed, ok := strings.Cut(out, "store it now): ")
	if !ok {
		t.Fatalf("no password in output: %q", out)
	}
	acct := storedAccount(t, dir)
	if acct.Username != setupcode.DefaultUsername {
		t.Errorf("username = %q", acct.Username)
	}
	matched, err := password.Verify(acct.PasswordHash, strings.TrimSpace(printed))
	if err != nil || !matched {
		t.Errorf("printed password does not match the stored hash: %v", err)
	}
}

// tokenFileOf is a token file with count tokens.
func tokenFileOf(t *testing.T, count int) string {
	t.Helper()
	file := tokenfile.File{Tokens: make([]tokenfile.Entry, 0, count)}
	for i := range count {
		entry, err := tokenfile.NewEntry(fmt.Sprintf("client-%d", i), tokenfile.NewToken(), "read-only")
		if err != nil {
			t.Fatal(err)
		}
		file.Tokens = append(file.Tokens, entry)
	}
	raw, err := file.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// checkSaidTokens checks what setup said after the password, out of its output.
func checkSaidTokens(t *testing.T, out, want string, namesFile bool) {
	t.Helper()
	_, said, _ := strings.Cut(out, "store it now): ")
	_, said, _ = strings.Cut(said, "\n")
	if !strings.HasPrefix(said, want) || (want == "" && said != "") {
		t.Errorf("setup said %q after the password, want %q", said, want)
	}
	if strings.Contains(said, "niac token list") && strings.Contains(said, "--token-file") != namesFile {
		t.Errorf("setup said %q, want the commands to name the file: %v", said, namesFile)
	}
}

// The tokens of a token file that was there before the account work after setup,
// so setup counts them and leaves the file as it is.
func TestSetupCommandCountsTheTokensThatWork(t *testing.T) {
	password.UseTestCost()
	for _, tt := range []struct {
		name, file string
		fromEnv    bool
		want       string
	}{
		{"one", tokenFileOf(t, 1), false, "1 API token still works."},
		{"two", tokenFileOf(t, 2), false, "2 API tokens still work."},
		{"named in the environment", tokenFileOf(t, 2), true, "2 API tokens still work."},
		{"an empty list", tokenFileOf(t, 0), false, ""},
		{"no file", "", false, ""},
		{"a file that does not read", "{", false, "The API token file does not read"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "tokens.json")
			if tt.file != "" {
				if err := os.WriteFile(path, []byte(tt.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tt.fromEnv {
				t.Setenv("NIAC_API_TOKEN_FILE", path)
			} else if err := updatepolicy.RecordTokenFile(dir, path); err != nil {
				t.Fatal(err)
			}
			out, err := runSetupCmd(t, "", "--generate-password", "--data-dir", dir)
			if err != nil {
				t.Fatalf("setup: %v (%s)", err, out)
			}
			// `niac token` finds the file by itself only from the environment here.
			checkSaidTokens(t, out, tt.want, !tt.fromEnv)
			if left, _ := os.ReadFile(path); string(left) != tt.file {
				t.Error("setup changed the token file")
			}
		})
	}
}

func TestSetupNamesATokenFileAsOneTypesIt(t *testing.T) {
	const want = ` --token-file "C:\Program Files\NIAC\tokens.json"`
	if got := tokenFileFlag(`C:\Program Files\NIAC\tokens.json`); got != want {
		t.Errorf("flag = %s, want %s", got, want)
	}
}

func TestSetupCommandReadsThePasswordFromStdin(t *testing.T) {
	password.UseTestCost()
	dir := t.TempDir()
	out, err := runSetupCmd(t, setupTestPassword+"\n", "--password-stdin", "--username", "ops", "--data-dir", dir)
	if err != nil {
		t.Fatalf("setup: %v (%s)", err, out)
	}
	if strings.Contains(out, setupTestPassword) {
		t.Error("a supplied password was echoed")
	}
	acct := storedAccount(t, dir)
	matched, err := password.Verify(acct.PasswordHash, setupTestPassword)
	if acct.Username != "ops" || err != nil || !matched {
		t.Errorf("stored %q, match %v, %v", acct.Username, matched, err)
	}
}

func TestSetupCommandRefusals(t *testing.T) {
	password.UseTestCost()
	tests := []struct {
		name    string
		stdin   string
		args    []string
		wantErr string
	}{
		{name: "weak password", stdin: "short\n", args: []string{"--password-stdin"}, wantErr: "too short"},
		{name: "empty stdin", stdin: "", args: []string{"--password-stdin"}, wantErr: "no password"},
		{name: "bad username", args: []string{"--generate-password", "--username", "a b"}, wantErr: "username"},
		{name: "no source", args: nil, wantErr: "at least one of the flags"},
		{
			name:    "both sources",
			args:    []string{"--generate-password", "--password-stdin"},
			wantErr: "none of the others",
		},
		{
			name:    "updates not on or off",
			args:    []string{"--generate-password", "--updates", "check"},
			wantErr: `updates must be "on" or "off"`,
		},
		{name: "updates empty", args: []string{"--generate-password", "--updates", ""}, wantErr: "--updates"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			_, err := runSetupCmd(t, tt.stdin, append(tt.args, "--data-dir", dir)...)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "auth", "credentials.sealed")); statErr == nil {
				t.Error("a refused setup wrote an account")
			}
			if _, statErr := os.Lstat(filepath.Join(dir, update.SettingsName)); statErr == nil {
				t.Error("a refused setup saved an update choice")
			}
		})
	}
}

func TestSetupCommandSavesTheUpdateChoice(t *testing.T) {
	password.UseTestCost()
	tests := []struct {
		name string
		args []string
		want update.Mode
	}{
		{name: "default is on", args: nil, want: update.ModeCheck},
		{name: "on", args: []string{"--updates", "on"}, want: update.ModeCheck},
		{name: "off", args: []string{"--updates", "off"}, want: update.ModeOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			args := append([]string{"--generate-password", "--data-dir", dir}, tt.args...)
			if out, err := runSetupCmd(t, "", args...); err != nil {
				t.Fatalf("setup: %v (%s)", err, out)
			}
			if got, err := update.LoadSettings(dir); err != nil || got.Mode != tt.want {
				t.Fatalf("saved = %+v (%v), want mode %s", got, err, tt.want)
			}
		})
	}
}

// TestSetupCommandSavesTheUpdateChoiceBeforeTheClaim: a choice that cannot be
// saved leaves the install unclaimed. A missing update.json reads as updates
// on, so a claim first would let an Off install call out.
func TestSetupCommandSavesTheUpdateChoiceBeforeTheClaim(t *testing.T) {
	password.UseTestCost()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, update.SettingsName), []byte(`{"check":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runSetupCmd(t, "", "--generate-password", "--updates", "off", "--data-dir", dir); err == nil {
		t.Fatal("setup succeeded although the update choice was not saved")
	}
	if _, err := os.Stat(filepath.Join(dir, "auth", "credentials.sealed")); err == nil {
		t.Fatal("the install was claimed before the update choice was saved")
	}
}

// TestSetupCommandCreatesNoAccountWhenTheCodeStays: an account created before a
// setup code that cannot be removed would have a generated password nobody was
// shown. Without one, a second try works once the obstacle is gone.
func TestSetupCommandCreatesNoAccountWhenTheCodeStays(t *testing.T) {
	password.UseTestCost()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setupDir := account.DirsUnder(dir).Setup
	codes, err := setupcode.New(setupDir, setupcode.DefaultTTL, setupcode.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err = codes.Prepare(); err != nil {
		t.Fatal(err)
	}
	// A directory with something in it cannot be removed as a file.
	code := filepath.Join(setupDir, setupcode.DefaultFileName)
	if err = os.MkdirAll(filepath.Join(code, "kept"), 0o700); err != nil {
		t.Fatal(err)
	}

	out, err := runSetupCmd(t, "", "--generate-password", "--data-dir", dir)
	if err == nil || !strings.Contains(err.Error(), "clear the setup code") {
		t.Fatalf("setup = %v, want a failure naming the setup code", err)
	}
	if strings.Contains(out, "Password") {
		t.Errorf("a refused setup printed %q", out)
	}
	store, err := credstore.Open(account.DirsUnder(dir).Store, credstore.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Account(); !errors.Is(err, credstore.ErrUnclaimed) {
		t.Fatalf("Account = %v, want none", err)
	}

	if err = os.RemoveAll(code); err != nil {
		t.Fatal(err)
	}
	if _, err = runSetupCmd(t, "", "--generate-password", "--data-dir", dir); err != nil {
		t.Fatalf("the second try: %v", err)
	}
	storedAccount(t, dir)
}

// TestSetupCommandRefusesAClaimedDaemon: a second setup is refused before it
// saves anything, so its default "on" never overrides an install set up Off.
func TestSetupCommandRefusesAClaimedDaemon(t *testing.T) {
	password.UseTestCost()
	dir := t.TempDir()
	if _, err := runSetupCmd(t, "", "--generate-password", "--updates", "off", "--data-dir", dir); err != nil {
		t.Fatal(err)
	}
	_, err := runSetupCmd(t, "", "--generate-password", "--data-dir", dir)
	if !errors.Is(err, credstore.ErrClaimed) {
		t.Fatalf("second setup = %v, want ErrClaimed", err)
	}
	if got, loadErr := update.LoadSettings(dir); loadErr != nil || got.Mode != update.ModeOff {
		t.Fatalf("saved = %+v (%v), want the first setup's off", got, loadErr)
	}
}

func TestSetupCommandRefusesWhileTheDaemonRuns(t *testing.T) {
	password.UseTestCost()
	dir := t.TempDir()
	canonical, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := instance.Acquire(canonical)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Release() })
	_, err = runSetupCmd(t, "", "--generate-password", "--data-dir", dir)
	if err == nil || !strings.Contains(err.Error(), "stop the daemon") {
		t.Fatalf("setup under a held lock = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(canonical, "auth")); statErr == nil {
		t.Error("setup wrote a credential store while the daemon held the lock")
	}
}

func TestSetupTrustWritesTheServiceDirectoryForTheService(t *testing.T) {
	user := securedir.Options{ExtraTrustedSIDs: []string{"S-1-5-21-1-2-3-1000"}}
	unreadable := errors.New("read process identity: access denied")
	service := filepath.Join(t.TempDir(), "NiAC")
	linked := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Dir(service), linked); err != nil {
		t.Skipf("no links here: %v", err)
	}
	nowhere := filepath.Join(t.TempDir(), "nowhere")
	if err := os.Symlink(filepath.Join(t.TempDir(), "gone"), nowhere); err != nil {
		t.Fatal(err)
	}
	spelled := service + string(filepath.Separator)
	if runtime.GOOS == "windows" {
		spelled = `\\?\` + strings.ToUpper(service)
	}
	existing := filepath.Join(filepath.Dir(service), "there")
	if err := os.Mkdir(existing, 0o700); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		dataDir    string
		serviceDir string
		processErr error
		want       securedir.Options
		wantErr    error
	}{
		{name: "the service's data directory", dataDir: service, serviceDir: service, want: securedir.Options{}},
		{
			name:       "the service's data directory, spelled differently",
			dataDir:    spelled,
			serviceDir: service,
			want:       securedir.Options{},
		},
		{
			name:       "the service's data directory through a link",
			dataDir:    filepath.Join(linked, "there"),
			serviceDir: existing,
			want:       securedir.Options{},
		},
		{
			name:       "the same, not there yet",
			dataDir:    filepath.Join(linked, "NiAC"),
			serviceDir: service,
			want:       securedir.Options{},
		},
		{name: "a link that leads nowhere", dataDir: nowhere, serviceDir: service, want: securedir.Options{}},
		{name: "a per-user data directory", dataDir: t.TempDir(), serviceDir: service, want: user},
		{name: "no service on this platform", dataDir: service, serviceDir: "", want: user},
		{
			name:       "an unreadable process identity",
			dataDir:    t.TempDir(),
			serviceDir: service,
			processErr: unreadable,
			wantErr:    unreadable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := setupTrust(tt.dataDir, tt.serviceDir, func() (securedir.Options, error) {
				return user, tt.processErr
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("setupTrust error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if !slices.Equal(got.ExtraTrustedSIDs, tt.want.ExtraTrustedSIDs) {
				t.Fatalf("setupTrust(%q, %q) trusts %v, want %v", tt.dataDir, tt.serviceDir,
					got.ExtraTrustedSIDs, tt.want.ExtraTrustedSIDs)
			}
		})
	}
}
