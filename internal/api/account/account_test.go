// SPDX-License-Identifier: BUSL-1.1

package account_test

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/csrf"
	"github.com/MustardSeedNetworks/roots/pkg/lockout"
	"github.com/MustardSeedNetworks/roots/pkg/password"
	"github.com/MustardSeedNetworks/roots/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

const (
	goodPassword  = "correct horse battery staple 42"
	otherPassword = "violet umbrella marching sideways 7"
)

func TestMain(m *testing.M) {
	password.UseTestCost()
	os.Exit(m.Run())
}

func trust(t *testing.T) securedir.Options {
	t.Helper()
	opts, err := credstore.ProcessTrust()
	if err != nil {
		t.Fatal(err)
	}
	return opts
}

// dataDir is a private, canonical directory, as the daemon resolves it.
func dataDir(t *testing.T) string {
	t.Helper()
	dir, err := securedir.Canonical(t.TempDir(), trust(t))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func open(t *testing.T, dir string) *account.Account {
	t.Helper()
	mgr := csrf.NewManager()
	t.Cleanup(mgr.Stop)
	a, err := account.Open(account.Config{
		DataDir: dir,
		Trust:   trust(t),
		CSRF:    mgr,
		Logger:  slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return a
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

// claimed opens an account and completes setup as admin.
func claimed(t *testing.T) (*account.Account, string) {
	t.Helper()
	dir := dataDir(t)
	a := open(t, dir)
	status, err := a.SetupStatus()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Setup(
		t.Context(),
		"192.0.2.1",
		readFile(t, status.SetupCodeStep.File),
		setupcode.DefaultUsername,
		goodPassword,
		setupcode.UpdatesOn,
	); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	return a, dir
}

func TestOpenUnclaimedIssuesPrivateSetupCode(t *testing.T) {
	t.Parallel()
	dir := dataDir(t)
	status, err := open(t, dir).SetupStatus()
	if err != nil {
		t.Fatal(err)
	}
	if !status.NeedsSetup {
		t.Fatal("NeedsSetup = false on an empty data directory")
	}
	want := filepath.Join(account.DirsUnder(dir).Setup, setupcode.DefaultFileName)
	if status.SetupCodeStep.File != want {
		t.Errorf("SetupCodeStep.File = %q, want %q", status.SetupCodeStep.File, want)
	}
	if runtime.GOOS != "windows" {
		fi, statErr := os.Stat(status.SetupCodeStep.File)
		if statErr != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("setup code file mode = %v, %v; want 0600", fi, statErr)
		}
	}
}

func TestSetup(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		code     func(issued string) string
		username string
		password string
		updates  setupcode.Updates
		want     error
	}{
		{
			"wrong code",
			func(string) string { return "not-the-code" },
			setupcode.DefaultUsername,
			goodPassword,
			setupcode.UpdatesOn,
			setupcode.ErrMismatch,
		},
		{
			// The code is checked before the policy and the hash, so a caller
			// without it learns nothing about the password and costs no hash.
			"wrong code with a weak password",
			func(string) string { return "not-the-code" },
			setupcode.DefaultUsername,
			"short",
			setupcode.UpdatesOn,
			setupcode.ErrMismatch,
		},
		{
			// The username rule runs only for a caller holding the code too.
			"wrong code with a refused username",
			func(string) string { return "not-the-code" },
			"ad min",
			goodPassword,
			setupcode.UpdatesOn,
			setupcode.ErrMismatch,
		},
		{
			"weak password",
			func(c string) string { return c },
			setupcode.DefaultUsername,
			"short",
			setupcode.UpdatesOn,
			passwordpolicy.ErrTooShort,
		},
		{
			"guessable password",
			func(c string) string { return c },
			setupcode.DefaultUsername,
			"passwordpassword",
			setupcode.UpdatesOn,
			passwordpolicy.ErrTooWeak,
		},
		{
			"empty username",
			func(c string) string { return c },
			"",
			goodPassword,
			setupcode.UpdatesOn,
			credstore.ErrUsername,
		},
		{
			"username with a space", func(c string) string { return c }, "ad min", goodPassword, setupcode.UpdatesOn,
			credstore.ErrUsername,
		},
		{
			"username too long",
			func(c string) string { return c },
			strings.Repeat("a", 65),
			goodPassword,
			setupcode.UpdatesOn,
			credstore.ErrUsername,
		},
		// The update choice is required, and refused before the code is spent.
		{
			"no update choice", func(c string) string { return c }, setupcode.DefaultUsername, goodPassword, "",
			setupcode.ErrUpdates,
		},
		{
			"update choice not on or off", func(c string) string { return c }, setupcode.DefaultUsername,
			goodPassword, "check", setupcode.ErrUpdates,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := dataDir(t)
			a := open(t, dir)
			status, err := a.SetupStatus()
			if err != nil {
				t.Fatal(err)
			}
			code := readFile(t, status.SetupCodeStep.File)
			_, err = a.Setup(t.Context(), "192.0.2.1", tt.code(code), tt.username, tt.password, tt.updates)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Setup = %v, want %v", err, tt.want)
			}
			// A refused setup saves no update choice and leaves the code valid
			// for another try.
			if _, statErr := os.Lstat(filepath.Join(dir, update.SettingsName)); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("a refused setup wrote %s: %v", update.SettingsName, statErr)
			}
			if _, err = a.Setup(
				t.Context(), "192.0.2.1", code, setupcode.DefaultUsername, goodPassword, setupcode.UpdatesOn,
			); err != nil {
				t.Fatalf("retry with the same code: %v", err)
			}
		})
	}
}

func TestSetupOpensSessionAndSpendsCode(t *testing.T) {
	t.Parallel()
	dir := dataDir(t)
	a := open(t, dir)
	status, err := a.SetupStatus()
	if err != nil {
		t.Fatal(err)
	}
	code := readFile(t, status.SetupCodeStep.File)
	tokens, err := a.Setup(t.Context(), "192.0.2.1", code, "operator", goodPassword, setupcode.UpdatesOn)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := a.Sessions().Authenticate(tokens.Access)
	if err != nil || claims.Username != "operator" {
		t.Fatalf("Authenticate = %+v, %v", claims, err)
	}
	if _, err = a.Setup(t.Context(), "192.0.2.1", code, "operator", goodPassword, setupcode.UpdatesOn); !errors.Is(
		err,
		setupcode.ErrNoCode,
	) {
		t.Fatalf("second Setup = %v, want ErrNoCode", err)
	}
	if status, err = a.SetupStatus(); err != nil || status.NeedsSetup {
		t.Fatalf("SetupStatus after setup = %+v, %v", status, err)
	}
	if _, err = os.Stat(filepath.Join(account.DirsUnder(dir).Setup, setupcode.DefaultFileName)); !errors.Is(
		err,
		os.ErrNotExist,
	) {
		t.Errorf("setup code file survived setup: %v", err)
	}
}

// TestSetupSavesTheUpdateChoice: setup records the operator's choice as the
// update mode, keeping a source already set on the host.
func TestSetupSavesTheUpdateChoice(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		before  *update.Settings
		updates setupcode.Updates
		want    update.Settings
	}{
		{"on", nil, setupcode.UpdatesOn, update.Settings{Mode: update.ModeCheck}},
		{"off", nil, setupcode.UpdatesOff, update.Settings{Mode: update.ModeOff}},
		{
			"off keeps a mirror", &update.Settings{Mode: update.ModeCheck, Source: "/srv/niac"},
			setupcode.UpdatesOff,
			update.Settings{Mode: update.ModeOff, Source: "/srv/niac"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := dataDir(t)
			if tt.before != nil {
				if err := update.SaveSettings(dir, *tt.before); err != nil {
					t.Fatal(err)
				}
			}
			setUpWith(t, open(t, dir), tt.updates)
			if got, err := update.LoadSettings(dir); err != nil || got != tt.want {
				t.Fatalf("saved = %+v (%v), want %+v", got, err, tt.want)
			}
		})
	}
}

// setUpWith completes setup with the update choice, after checking the
// status pre-selects on.
func setUpWith(t *testing.T, a *account.Account, updates setupcode.Updates) {
	t.Helper()
	status, err := a.SetupStatus()
	if err != nil {
		t.Fatal(err)
	}
	if status.DefaultUpdates != setupcode.UpdatesOn {
		t.Fatalf("DefaultUpdates = %q, want on", status.DefaultUpdates)
	}
	code := readFile(t, status.SetupCodeStep.File)
	if _, err = a.Setup(t.Context(), "192.0.2.1", code, setupcode.DefaultUsername, goodPassword, updates); err != nil {
		t.Fatal(err)
	}
}

// TestSetupSavesTheUpdateChoiceBeforeTheClaim: a choice that cannot be saved
// stops the claim. A missing update.json reads as updates on, so claiming
// first would let an Off install call out until the choice landed.
func TestSetupSavesTheUpdateChoiceBeforeTheClaim(t *testing.T) {
	t.Parallel()
	dir := dataDir(t)
	a := open(t, dir)
	status, err := a.SetupStatus()
	if err != nil {
		t.Fatal(err)
	}
	code := readFile(t, status.SetupCodeStep.File)
	// An update.json the update package refuses makes the save fail.
	damaged := filepath.Join(dir, update.SettingsName)
	if err = os.WriteFile(damaged, []byte(`{"check":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Setup(
		t.Context(), "192.0.2.1", code, setupcode.DefaultUsername, goodPassword, setupcode.UpdatesOff,
	); err == nil {
		t.Fatal("Setup claimed the install although the update choice was not saved")
	}
	if !a.Unclaimed() {
		t.Fatal("the install was claimed before the update choice was saved")
	}
	if err = os.Remove(damaged); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Setup(
		t.Context(), "192.0.2.1", code, setupcode.DefaultUsername, goodPassword, setupcode.UpdatesOff,
	); err != nil {
		t.Fatalf("retry with the same code: %v", err)
	}
	if got, loadErr := update.LoadSettings(dir); loadErr != nil || got.Mode != update.ModeOff {
		t.Fatalf("saved = %+v (%v), want off", got, loadErr)
	}
}

func TestAccountSurvivesRestart(t *testing.T) {
	t.Parallel()
	_, dir := claimed(t)
	restarted := open(t, dir)
	if status, err := restarted.SetupStatus(); err != nil || status.NeedsSetup {
		t.Fatalf("SetupStatus after restart = %+v, %v", status, err)
	}
	if _, err := restarted.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, goodPassword); err != nil {
		t.Fatalf("Login after restart: %v", err)
	}
}

// Sessions are bound per account: only the administrator's own name has an
// epoch, and any other name gets 0, which no session matches.
func TestEpochIsPerAccount(t *testing.T) {
	t.Parallel()
	a, _ := claimed(t)
	if a.Epoch(setupcode.DefaultUsername) == 0 {
		t.Fatal("the administrator's epoch is 0 on a claimed account")
	}
	for _, name := range []string{"", "intruder", strings.ToUpper(setupcode.DefaultUsername)} {
		if got := a.Epoch(name); got != 0 {
			t.Errorf("Epoch(%q) = %d, want 0", name, got)
		}
	}
}

func TestLogin(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		username string
		password string
		want     error
	}{
		{"correct", setupcode.DefaultUsername, goodPassword, nil},
		{"wrong password", setupcode.DefaultUsername, otherPassword, lockout.ErrInvalidCredentials},
		{"unknown user", "root", goodPassword, lockout.ErrInvalidCredentials},
		{"empty password", setupcode.DefaultUsername, "", lockout.ErrInvalidCredentials},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a, _ := claimed(t)
			tokens, err := a.Login(t.Context(), "192.0.2.1", tt.username, tt.password)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Login = %v, want %v", err, tt.want)
			}
			if tt.want == nil {
				if _, err = a.Sessions().Authenticate(tokens.Tokens.Access); err != nil {
					t.Fatalf("Authenticate: %v", err)
				}
			}
		})
	}
}

func TestLoginBeforeSetupIsRefused(t *testing.T) {
	t.Parallel()
	a := open(t, dataDir(t))
	if _, err := a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, goodPassword); !errors.Is(
		err,
		lockout.ErrInvalidCredentials,
	) {
		t.Fatalf("Login = %v, want ErrInvalidCredentials", err)
	}
}

func TestRepeatedFailuresLockTheAccount(t *testing.T) {
	t.Parallel()
	a, _ := claimed(t)
	for range 5 {
		if _, err := a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, otherPassword); err == nil {
			t.Fatal("wrong password accepted")
		}
	}
	if _, err := a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, goodPassword); !errors.Is(
		err,
		lockout.ErrLocked,
	) {
		t.Fatalf("Login while locked = %v, want ErrLocked", err)
	}
}

func TestRecovery(t *testing.T) {
	t.Parallel()
	a, dir := claimed(t)
	before, err := a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, goodPassword)
	if err != nil {
		t.Fatal(err)
	}

	status, err := a.RecoveryStatus()
	if err != nil || status.Active {
		t.Fatalf("RecoveryStatus without trigger = %+v, %v", status, err)
	}
	if want := filepath.Join(account.DirsUnder(dir).Recovery, recovery.TriggerName); status.TriggerStep.File != want {
		t.Errorf("TriggerStep.File = %q, want %q", status.TriggerStep.File, want)
	}
	if err = os.WriteFile(status.TriggerStep.File, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if status, err = a.RecoveryStatus(); err != nil || !status.Active {
		t.Fatalf("RecoveryStatus after trigger = %+v, %v", status, err)
	}
	// A later poll keeps offering the same token.
	again, err := a.RecoveryStatus()
	if err != nil || !reflect.DeepEqual(again, status) {
		t.Fatalf("second RecoveryStatus = %+v, %v; want %+v", again, err, status)
	}
	token := readFile(t, status.TokenStep.File)

	// The token is checked before the policy and the hash.
	if _, err = a.Recover(t.Context(), "192.0.2.1", "wrong", "short"); !errors.Is(err, recovery.ErrMismatch) {
		t.Fatalf("Recover with a wrong token and a weak password = %v, want ErrMismatch", err)
	}
	if _, err = a.Recover(t.Context(), "192.0.2.1", "wrong", otherPassword); !errors.Is(err, recovery.ErrMismatch) {
		t.Fatalf("Recover with a wrong token = %v", err)
	}
	if _, err = a.Recover(t.Context(), "192.0.2.1", token, "short"); !errors.Is(err, passwordpolicy.ErrTooShort) {
		t.Fatalf("Recover with a weak password = %v", err)
	}
	if _, err = a.Recover(t.Context(), "192.0.2.1", token, otherPassword); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if _, err = a.Sessions().Authenticate(before.Tokens.Access); err == nil {
		t.Error("a session from before recovery is still honoured")
	}
	if _, err = a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, goodPassword); err == nil {
		t.Error("the old password still works after recovery")
	}
	if _, err = a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, otherPassword); err != nil {
		t.Errorf("the new password is refused: %v", err)
	}
	if status, err = a.RecoveryStatus(); err != nil || status.Active {
		t.Fatalf("RecoveryStatus after recovery = %+v, %v", status, err)
	}
}

func TestRecoveryClearsSecondFactors(t *testing.T) {
	t.Parallel()
	a, dir := claimed(t)
	store, err := credstore.Open(account.DirsUnder(dir).Store, credstore.Options{Trust: trust(t)})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Update(func(acc *credstore.Account) error {
		acc.TOTPSecret = "JBSWY3DPEHPK3PXP"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	status, err := a.RecoveryStatus()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(status.TriggerStep.File, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if status, err = a.RecoveryStatus(); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Recover(t.Context(), "192.0.2.1", readFile(t, status.TokenStep.File), otherPassword); err != nil {
		t.Fatal(err)
	}
	reopened, err := credstore.Open(account.DirsUnder(dir).Store, credstore.Options{Trust: trust(t)})
	if err != nil {
		t.Fatal(err)
	}
	acc, err := reopened.Account()
	if err != nil || acc.TOTPSecret != "" || len(acc.Passkeys) != 0 {
		t.Fatalf("after recovery: TOTP %q, %d passkeys, %v", acc.TOTPSecret, len(acc.Passkeys), err)
	}
}

func TestRecoveryBeforeSetup(t *testing.T) {
	t.Parallel()
	a := open(t, dataDir(t))
	status, err := a.RecoveryStatus()
	if err != nil || !reflect.DeepEqual(status, recovery.Status{}) {
		t.Fatalf("RecoveryStatus = %+v, %v; want the zero status", status, err)
	}
	if _, err = a.Recover(t.Context(), "192.0.2.1", "anything", goodPassword); !errors.Is(err, account.ErrUnclaimed) {
		t.Fatalf("Recover = %v, want ErrUnclaimed", err)
	}
}

func TestClaimRefusesAClaimedStore(t *testing.T) {
	t.Parallel()
	_, dir := claimed(t)
	store, err := credstore.Open(account.DirsUnder(dir).Store, credstore.Options{Trust: trust(t)})
	if err != nil {
		t.Fatal(err)
	}
	hash, err := password.Hash(otherPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Claim("intruder", hash); !errors.Is(err, credstore.ErrClaimed) {
		t.Fatalf("Claim = %v, want ErrClaimed", err)
	}
}

func TestOpenRefusesCorruptStore(t *testing.T) {
	t.Parallel()
	_, dir := claimed(t)
	sealed, err := filepath.Glob(filepath.Join(account.DirsUnder(dir).Store, "*.sealed"))
	if err != nil || len(sealed) != 1 {
		t.Fatalf("sealed files = %v, %v", sealed, err)
	}
	if err = os.WriteFile(sealed[0], []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := csrf.NewManager()
	t.Cleanup(mgr.Stop)
	if _, err = account.Open(account.Config{
		DataDir: dir, Trust: trust(t), CSRF: mgr, Logger: slog.New(slog.DiscardHandler),
	}); err == nil {
		t.Fatal("Open accepted a corrupt store; it must refuse rather than offer setup")
	}
}

// A pending daemon that cannot write its setup code says so, rather than
// offering a step that names a file with no code in it.
func TestSetupStatusCodeUnwritable(t *testing.T) {
	t.Parallel()
	a := open(t, dataDir(t))
	a.BreakSetupCode(t)
	if _, err := a.SetupStatus(); !errors.Is(err, account.ErrSetupCode) {
		t.Fatalf("SetupStatus error = %v, want ErrSetupCode", err)
	}
}

// A setup code directory that cannot be prepared does not stop the daemon:
// setup status reports ErrSetupCode, and issues a code as soon as the directory
// is repaired, with no restart (FR-F6).
func TestSetupDirRepairedWithoutARestart(t *testing.T) {
	t.Parallel()
	dir := dataDir(t)
	// A file where the private directory belongs is refused by securedir.
	setupDir := account.DirsUnder(dir).Setup
	if err := os.WriteFile(setupDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a := open(t, dir)
	if _, err := a.SetupStatus(); !errors.Is(err, account.ErrSetupCode) {
		t.Fatalf("SetupStatus error = %v, want ErrSetupCode", err)
	}

	if err := os.Remove(setupDir); err != nil {
		t.Fatal(err)
	}
	status, err := a.SetupStatus()
	if err != nil || !status.NeedsSetup || status.SetupCodeStep == nil {
		t.Fatalf("SetupStatus after the repair = %+v, %v; want a code to read", status, err)
	}
}
