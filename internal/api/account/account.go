// SPDX-License-Identifier: BUSL-1.1

// Package account is niac's human login: the one administrator account, the
// first-run setup code that claims it, password recovery, the login guard and
// browser sessions. The mechanisms are foundation's (ADR 0005); this package
// holds niac's policy — where the files live, the limits and the session
// lifetime — and composes them. Bearer tokens for automation stay in the
// tokenstore leaf; a browser session maps to admin scope.
package account

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/MustardSeedNetworks/foundation/pkg/credstore"
	"github.com/MustardSeedNetworks/foundation/pkg/csrf"
	"github.com/MustardSeedNetworks/foundation/pkg/lockout"
	"github.com/MustardSeedNetworks/foundation/pkg/password"
	"github.com/MustardSeedNetworks/foundation/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/foundation/pkg/recovery"
	"github.com/MustardSeedNetworks/foundation/pkg/securedir"
	"github.com/MustardSeedNetworks/foundation/pkg/session"
	"github.com/MustardSeedNetworks/foundation/pkg/setupcode"
	"github.com/MustardSeedNetworks/foundation/pkg/stepup"
)

// niac's login policy. The guard limits match stem's: five failures lock the
// account for fifteen minutes, and Argon2id's 64 MiB per hash caps concurrent
// verifies at two per client and eight in all.
const (
	// DefaultUsername is offered by the setup form and `niac setup`.
	DefaultUsername = "admin"
	// SessionLifetime is the absolute life of a browser session: a working
	// day, so an operator is not signed out in the middle of a simulation.
	SessionLifetime = 12 * time.Hour

	// MaxFailedLogins failed sign-ins in a row lock the account for
	// LockDuration. The login answer states the rule without saying whether
	// it applies (ADR 0006: a lockout answers exactly like a wrong password).
	MaxFailedLogins = 5
	// LockDuration is documented with MaxFailedLogins.
	LockDuration          = 15 * time.Minute
	maxVerifiesPerClient  = 2
	maxConcurrentVerifies = 8
	verifyWait            = 2 * time.Second
	maxUsernameRunes      = 64
	cookiePrefix          = "niac"
)

var (
	// ErrClaimed means setup was attempted on a daemon that already has its
	// administrator. Recovery, not setup, replaces a lost password.
	ErrClaimed = errors.New("account: the administrator account is already set up")
	// ErrUnclaimed means recovery was attempted before setup.
	ErrUnclaimed = errors.New("account: the administrator account is not set up yet")
	// ErrUsername means the username is empty, too long, or holds spaces or
	// control characters.
	ErrUsername = errors.New("account: username must be 1 to 64 characters without spaces")
)

// Dirs are the private directories under niac's data directory. Each is
// dedicated, because securedir judges everything under a directory it
// verifies, and the three must not judge one another's files.
type Dirs struct {
	Store    string
	Setup    string
	Recovery string
}

// DirsUnder returns the account directories for a data directory.
func DirsUnder(dataDir string) Dirs {
	return Dirs{
		Store:    filepath.Join(dataDir, "auth"),
		Setup:    filepath.Join(dataDir, "auth-setup"),
		Recovery: filepath.Join(dataDir, "auth-recovery"),
	}
}

// Config is what Open needs.
type Config struct {
	// DataDir is niac's canonical data directory (securedir.Canonical).
	DataDir string
	// Trust is passed to every securedir call (credstore.ProcessTrust).
	Trust securedir.Options
	// CSRF is the server's CSRF manager; sessions retire their tokens in it.
	CSRF   *csrf.Manager
	Logger *slog.Logger
}

// SetupStatus says whether the daemon still needs its administrator and, if
// so, where the operator reads the setup code.
type SetupStatus struct {
	NeedsSetup bool
	CodeFile   string
	ExpiresAt  time.Time
}

// RecoveryStatus says whether a recovery token is outstanding and where the
// operator creates the trigger to ask for one.
type RecoveryStatus struct {
	Active      bool
	TokenFile   string
	TriggerFile string
	ExpiresAt   time.Time
}

// Account is the daemon's administrator and everything that admits it.
type Account struct {
	store    *credstore.Store
	setup    *setupcode.Manager
	recovery *recovery.Manager
	sessions *session.Manager
	guard    *lockout.Guard
	logger   *slog.Logger

	// issueMu keeps two status requests from issuing two codes when the
	// outstanding one expires.
	issueMu sync.Mutex

	now     func() time.Time
	stepUps *stepup.Store
}

// Open opens the credential store and prepares setup, recovery, sessions and
// the guard. An unreadable store is an error, never an unclaimed daemon: the
// caller must refuse to serve. An unclaimed daemon gets a setup code at once,
// so the start-up log names the file.
func Open(cfg Config) (*Account, error) {
	dirs := DirsUnder(cfg.DataDir)
	store, err := credstore.Open(dirs.Store, credstore.Options{Trust: cfg.Trust})
	if err != nil {
		return nil, fmt.Errorf("open the credential store: %w", err)
	}
	setup, err := setupcode.New(dirs.Setup, setupcode.DefaultTTL, setupcode.Options{Trust: cfg.Trust, FileName: ""})
	if err != nil {
		return nil, fmt.Errorf("prepare the setup code directory: %w", err)
	}
	rec, err := recovery.New(dirs.Recovery, recovery.DefaultTTL, recovery.Options{Trust: cfg.Trust})
	if err != nil {
		return nil, fmt.Errorf("prepare the recovery directory: %w", err)
	}
	guard, err := lockout.New(lockout.Config{
		MaxFailures:           MaxFailedLogins,
		LockDuration:          LockDuration,
		MaxVerifiesPerClient:  maxVerifiesPerClient,
		MaxConcurrentVerifies: maxConcurrentVerifies,
		VerifyWait:            verifyWait,
		Now:                   nil,
		Verify:                nil,
	})
	if err != nil {
		return nil, fmt.Errorf("build the login guard: %w", err)
	}
	key, err := session.NewKey()
	if err != nil {
		return nil, fmt.Errorf("generate the session key: %w", err)
	}
	a := &Account{
		store: store, setup: setup, recovery: rec, guard: guard, logger: cfg.Logger,
		now: time.Now,
	}
	a.stepUps = stepup.New(guard, func() time.Time { return a.now() })
	a.sessions, err = session.New(session.Config{
		Key:          key,
		Issuer:       "niac",
		CookiePrefix: cookiePrefix,
		Lifetime:     SessionLifetime,
		Epoch:        a.epoch,
		CSRF:         cfg.CSRF,
		Now:          nil,
	})
	if err != nil {
		return nil, fmt.Errorf("build the session manager: %w", err)
	}
	if _, err = a.SetupStatus(); err != nil {
		return nil, err
	}
	return a, nil
}

// Sessions is the browser session manager.
func (a *Account) Sessions() *session.Manager { return a.sessions }

// epoch is the session manager's view of the named account: 0, which no
// session matches, when there is no account, it cannot be read, or the name is
// not the administrator's. Sessions are issued under acct.Username exactly.
func (a *Account) epoch(account string) uint64 {
	acct, err := a.store.Account()
	if err != nil || account != acct.Username {
		return 0
	}
	return acct.Epoch
}

// SetupStatus reports whether setup is pending, issuing a fresh code when the
// last one expired or none was issued.
func (a *Account) SetupStatus() (SetupStatus, error) {
	if _, err := a.store.Account(); err == nil {
		return SetupStatus{NeedsSetup: false, CodeFile: "", ExpiresAt: time.Time{}}, nil
	} else if !errors.Is(err, credstore.ErrUnclaimed) {
		return SetupStatus{}, fmt.Errorf("read the administrator account: %w", err)
	}
	a.issueMu.Lock()
	defer a.issueMu.Unlock()
	issued, ok := a.setup.Outstanding()
	if !ok {
		var err error
		if issued, err = a.setup.Issue(); err != nil {
			return SetupStatus{}, fmt.Errorf("write the setup code: %w", err)
		}
		a.logger.Info("Setup pending: enter the setup code from this file on the setup page, or run `niac setup`",
			"event", "auth.setup.code_issued", "path", issued.Path, "expires", issued.ExpiresAt)
	}
	return SetupStatus{NeedsSetup: true, CodeFile: issued.Path, ExpiresAt: issued.ExpiresAt}, nil
}

// Unclaimed reports a daemon with no administrator yet. A store that cannot
// be read is not reported as unclaimed: that would offer setup over a damaged
// account.
func (a *Account) Unclaimed() bool {
	_, err := a.store.Account()
	return errors.Is(err, credstore.ErrUnclaimed)
}

// IssueLocal mints the daemon's credential for its own command line: a
// pkg/session local credential for the administrator, bound to the account
// epoch, so recovery ends it. ErrUnclaimed before setup: there is no
// identity to mint it for.
func (a *Account) IssueLocal() (session.Local, error) {
	acct, err := a.store.Account()
	if err != nil {
		if errors.Is(err, credstore.ErrUnclaimed) {
			return session.Local{}, ErrUnclaimed
		}
		return session.Local{}, fmt.Errorf("read the administrator account: %w", err)
	}
	local, err := a.sessions.IssueLocal(acct.Username)
	if err != nil {
		return session.Local{}, fmt.Errorf("issue the local credential: %w", err)
	}
	return local, nil
}

// Setup claims the daemon for username with password, proved by the setup
// code, and opens the first session. The code is checked first, in constant
// time; only a caller holding it reaches the password policy and the hash, and
// the hash runs under the login guard's concurrency caps. A rejected password
// leaves the code valid for another try.
func (a *Account) Setup(ctx context.Context, client, code, username, plaintext string) (session.Tokens, error) {
	if !validUsername(username) {
		return session.Tokens{}, ErrUsername
	}
	err := a.setup.Redeem(ctx, code, func(ctx context.Context) error {
		hash, err := a.guardedHash(ctx, client, username, plaintext)
		if err != nil {
			return err
		}
		return Claim(a.store, username, hash)
	})
	if err != nil && !errors.Is(err, setupcode.ErrLeftover) {
		return session.Tokens{}, err
	}
	a.guard.Reset()
	a.logger.InfoContext(ctx, "Administrator account set up", "event", "auth.setup.completed", "username", username)
	return a.sessions.Start(username)
}

// Login checks a password and opens a session. Every refusal other than
// lockout.ErrBusy is reported to the client as invalid credentials; the
// caller logs which one it was.
func (a *Account) Login(ctx context.Context, client, username, plaintext string) (session.Tokens, error) {
	acct, err := a.store.Account()
	if err != nil && !errors.Is(err, credstore.ErrUnclaimed) {
		return session.Tokens{}, fmt.Errorf("read the administrator account: %w", err)
	}
	isAccount := err == nil && subtle.ConstantTimeCompare([]byte(username), []byte(acct.Username)) == 1
	if err = a.guard.CheckPassword(ctx, client, isAccount, acct.PasswordHash, plaintext); err != nil {
		return session.Tokens{}, err
	}
	// niac has no second factor, so a correct password completes the login.
	a.guard.Reset()
	return a.sessions.Start(acct.Username)
}

// IsUsername reports, in constant time, whether name is the administrator's
// username. A failed login logs the submitted name only when it is: people
// type their password into the username field, and that must not reach a log.
func (a *Account) IsUsername(name string) bool {
	acct, err := a.store.Account()
	return err == nil && subtle.ConstantTimeCompare([]byte(name), []byte(acct.Username)) == 1
}

// RecoveryStatus polls for the operator's trigger file and reports any
// outstanding token. An unclaimed daemon has nothing to recover and names no
// trigger file.
func (a *Account) RecoveryStatus() (RecoveryStatus, error) {
	if _, err := a.store.Account(); err != nil {
		if errors.Is(err, credstore.ErrUnclaimed) {
			return RecoveryStatus{Active: false, TokenFile: "", TriggerFile: "", ExpiresAt: time.Time{}}, nil
		}
		return RecoveryStatus{}, fmt.Errorf("read the administrator account: %w", err)
	}
	status := RecoveryStatus{
		Active:      false,
		TokenFile:   "",
		TriggerFile: a.recovery.TriggerPath(),
		ExpiresAt:   time.Time{},
	}
	issued, fresh, err := a.recovery.Poll()
	if err != nil {
		return RecoveryStatus{}, fmt.Errorf("poll for password recovery: %w", err)
	}
	if fresh {
		a.logger.Warn("Password recovery requested: the token is in this file",
			"event", "auth.recovery.token_issued", "path", issued.Path, "expires", issued.ExpiresAt)
	} else {
		var live bool
		if issued, live = a.recovery.Outstanding(); !live {
			return status, nil
		}
	}
	status.Active, status.TokenFile, status.ExpiresAt = true, issued.Path, issued.ExpiresAt
	return status, nil
}

// Recover replaces the password with the recovery token, clears the second
// factors in the same write and ends every session, the local CLI credential
// included. As with setup,
// the token is checked before the policy and the guarded hash run. API
// tokens are automation credentials, not the human account's, and survive.
// niac stages no TOTP or passkey enrolment in memory, so there is none to
// discard.
func (a *Account) Recover(ctx context.Context, client, token, plaintext string) error {
	acct, err := a.store.Account()
	if err != nil {
		if errors.Is(err, credstore.ErrUnclaimed) {
			return ErrUnclaimed
		}
		return fmt.Errorf("read the administrator account: %w", err)
	}
	err = a.recovery.Recover(ctx, token, func(ctx context.Context) error {
		hash, hashErr := a.guardedHash(ctx, client, acct.Username, plaintext)
		if hashErr != nil {
			return hashErr
		}
		return a.store.Update(func(acc *credstore.Account) error {
			acc.PasswordHash, acc.TOTPSecret, acc.Passkeys = hash, "", nil
			return nil
		})
	})
	if err != nil && !errors.Is(err, recovery.ErrLeftover) {
		return err
	}
	a.sessions.RevokeAll()
	a.guard.Reset()
	a.logger.WarnContext(ctx, "Administrator password reset by recovery token",
		"event", "auth.recovery.completed", "username", acct.Username)
	return nil
}

// Claim writes the administrator into an unclaimed store. It is the one claim
// path for the setup page and `niac setup`.
func Claim(store *credstore.Store, username, passwordHash string) error {
	return store.Update(func(acc *credstore.Account) error {
		if acc.PasswordHash != "" {
			return ErrClaimed
		}
		acc.Username, acc.PasswordHash = username, passwordHash
		return nil
	})
}

// guardedHash is HashPassword with the derivation under the login guard's
// per-client and global hashing caps, for the network-reachable setup and
// recovery paths.
func (a *Account) guardedHash(ctx context.Context, client, username, plaintext string) (string, error) {
	if err := checkPolicy(ctx, username, plaintext); err != nil {
		return "", err
	}
	var hash string
	err := a.guard.Hash(ctx, client, func() error {
		var err error
		hash, err = password.Hash(plaintext)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("hash the password: %w", err)
	}
	return hash, nil
}

// HashPassword validates the username, runs the password policy and hashes
// the password, for `niac setup` on the host.
func HashPassword(ctx context.Context, username, plaintext string) (string, error) {
	if !validUsername(username) {
		return "", ErrUsername
	}
	if err := checkPolicy(ctx, username, plaintext); err != nil {
		return "", err
	}
	hash, err := password.Hash(plaintext)
	if err != nil {
		return "", fmt.Errorf("hash the password: %w", err)
	}
	return hash, nil
}

// checkPolicy runs the fleet password policy. HIBP is off: the policy gets no
// breach checker, so no request leaves the host.
func checkPolicy(ctx context.Context, username, plaintext string) error {
	host, _ := os.Hostname()
	_, err := passwordpolicy.Check(ctx, plaintext, passwordpolicy.Context{
		UserInputs: []string{username, "niac", host},
		Breach:     nil,
	})
	return err
}

func validUsername(s string) bool {
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxUsernameRunes {
		return false
	}
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}
