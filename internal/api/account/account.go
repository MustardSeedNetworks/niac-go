// SPDX-License-Identifier: BUSL-1.1

// Package account is niac's human login: the one administrator account, the
// first-run setup code that claims it, password recovery, the login guard and
// browser sessions. The mechanisms are roots' (ADR 0005); this package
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

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/csrf"
	"github.com/MustardSeedNetworks/roots/pkg/lockout"
	"github.com/MustardSeedNetworks/roots/pkg/passkey"
	"github.com/MustardSeedNetworks/roots/pkg/password"
	"github.com/MustardSeedNetworks/roots/pkg/passwordchange"
	"github.com/MustardSeedNetworks/roots/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/session"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/MustardSeedNetworks/roots/pkg/stepup"
	"github.com/MustardSeedNetworks/roots/pkg/totp"
	"github.com/MustardSeedNetworks/roots/pkg/update"
)

// niac's login policy. The guard limits match stem's: five failures lock the
// account for fifteen minutes, and Argon2id's 64 MiB per hash caps concurrent
// verifies at two per client and eight in all.
const (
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
	cookiePrefix          = "niac"
)

var (
	// ErrUnclaimed means recovery was attempted before setup.
	ErrUnclaimed = errors.New("account: the administrator account is not set up yet")
	// ErrSetupCode means setup is pending but the setup code file could not
	// be written, so the setup page has no code to offer.
	ErrSetupCode = errors.New("account: could not write the setup code")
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

// CodeFiles are the files that hold a setup code or a recovery token while it is
// valid.
func (d Dirs) CodeFiles() []string {
	return []string{filepath.Join(d.Setup, setupcode.DefaultFileName), filepath.Join(d.Recovery, recovery.TokenName)}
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

// Account is the daemon's administrator and everything that admits it.
type Account struct {
	// dataDir holds update.json, which setup writes before the claim.
	dataDir  string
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
	totp    *totp.Authenticator
	changer *passwordchange.Changer

	// passkeys is nil while passkeys are off (EnablePasskeys).
	passkeys      *passkey.Service
	passkeyOrigin string
	ceremonies    *passkey.Store
	// grants are what recovery ceremonies earned: one new password each.
	grants *recovery.Grants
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
	// A setup directory that cannot be prepared does not stop the daemon: setup
	// status answers ErrSetupCode, which the setup page explains, until its
	// Retry finds the directory repaired.
	setup, err := setupcode.New(
		dirs.Setup,
		setupcode.DefaultTTL,
		setupcode.Options{Trust: cfg.Trust, FileName: ""},
	)
	if err != nil {
		return nil, fmt.Errorf("build the setup code manager: %w", err)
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
		dataDir:  cfg.DataDir,
		store:    store,
		setup:    setup,
		recovery: rec,
		guard:    guard,
		logger:   cfg.Logger,
		now:      time.Now,

		ceremonies: passkey.NewStore(),
		grants:     recovery.NewGrants(),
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
	a.totp = totp.New(store, totpIssuer, func() time.Time { return a.now() })
	host, _ := os.Hostname()
	a.changer = &passwordchange.Changer{
		Guard:      guard,
		Store:      store,
		Sessions:   a.sessions,
		UserInputs: []string{"niac", host},
		Breach:     nil,
	}
	if _, err = a.SetupStatus(); errors.Is(err, ErrSetupCode) {
		a.logger.Error("Setup cannot complete: the setup code could not be written",
			"event", "auth.setup.code_failed", "error", err)
	} else if err != nil {
		return nil, err
	}
	return a, nil
}

// Sessions is the browser session manager.
func (a *Account) Sessions() *session.Manager { return a.sessions }

// epoch is the session manager's view of the named account: 0, which no
// session matches, when there is no account or the name is not the
// administrator's. An error means that the store could not be read, which says
// nothing about the account. Sessions are issued under acct.Username exactly.
// The store reads a small local file and takes no context.
func (a *Account) epoch(_ context.Context, account string) (uint64, error) {
	acct, err := a.store.Account()
	switch {
	case errors.Is(err, credstore.ErrUnclaimed):
		return 0, nil
	case err != nil:
		return 0, err
	case account != acct.Username:
		return 0, nil
	}
	return acct.Epoch, nil
}

// SetupStatus is the body of GET /api/v1/setup/status: how to read the setup
// code while setup is pending, issuing a fresh code when the last one expired
// or none was issued, and only NeedsSetup false once claimed.
func (a *Account) SetupStatus() (setupcode.Status, error) {
	if _, err := a.store.Account(); err == nil {
		return setupcode.Status{NeedsSetup: false, DefaultUsername: "", SetupCodeStep: nil, ExpiresAt: nil}, nil
	} else if !errors.Is(err, credstore.ErrUnclaimed) {
		return setupcode.Status{}, fmt.Errorf("read the administrator account: %w", err)
	}
	a.issueMu.Lock()
	defer a.issueMu.Unlock()
	issued, ok := a.setup.Outstanding()
	if !ok {
		var err error
		if issued, err = a.setup.Issue(); err != nil {
			return setupcode.Status{}, fmt.Errorf("%w: %w", ErrSetupCode, err)
		}
		a.logger.Info("Setup pending: enter the setup code from this file on the setup page, or run `niac setup`",
			"event", "auth.setup.code_issued", "path", issued.Path, "expires", issued.ExpiresAt)
	}
	return setupcode.PendingStatus(issued), nil
}

// Unclaimed reports a daemon with no administrator yet. A store that cannot
// be read is not reported as unclaimed: that would offer setup over a damaged
// account.
func (a *Account) Unclaimed() bool {
	_, err := a.store.Account()
	return errors.Is(err, credstore.ErrUnclaimed)
}

// Claimed reports whether first-run setup is complete, for roots' callout
// gate: an unreadable store is an error, so the gate stays closed.
func (a *Account) Claimed() (bool, error) {
	claimed, err := a.store.Claimed()
	if err != nil {
		return false, fmt.Errorf("read the credential store: %w", err)
	}
	return claimed, nil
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
// code, saves the operator's update choice, and opens the first session. The
// code is checked first, in constant time; only a caller holding it reaches
// the username rule, the password policy, the hash and the update choice,
// and the hash runs under the login guard's concurrency caps. A refused
// update choice, username or password leaves the code valid for another try.
func (a *Account) Setup(
	ctx context.Context, client, code, username, plaintext string, updates setupcode.Updates,
) (session.Tokens, error) {
	if err := updates.Validate(); err != nil {
		return session.Tokens{}, err
	}
	err := a.setup.Redeem(ctx, code, func(ctx context.Context) error {
		if err := credstore.ValidateUsername(username); err != nil {
			return err
		}
		hash, err := a.guardedHash(ctx, client, username, plaintext)
		if err != nil {
			return err
		}
		// The choice is saved before the claim: a missing update.json reads as
		// updates on, so an install claimed first could call out before an Off
		// choice landed. A claimed store is refused before the save, so a
		// replayed setup never rewrites the choice of an install already set up.
		if _, err = a.store.Account(); err == nil {
			return credstore.ErrClaimed
		} else if !errors.Is(err, credstore.ErrUnclaimed) {
			return fmt.Errorf("read the administrator account: %w", err)
		}
		if err = update.SaveSetupChoice(a.dataDir, updates); err != nil {
			return fmt.Errorf("save the update choice: %w", err)
		}
		return a.store.Claim(username, hash)
	})
	if err != nil && !errors.Is(err, setupcode.ErrLeftover) {
		return session.Tokens{}, err
	}
	a.guard.Reset()
	a.logger.InfoContext(ctx, "Administrator account set up", "event", "auth.setup.completed", "username", username)
	return a.sessions.Start(username)
}

// Login checks a password. With no second factor enrolled it opens a
// session; with one, it returns the challenge FinishTOTPSignIn redeems and
// leaves the failure count alone, because the sign-in is not complete. Every
// refusal other than lockout.ErrBusy is reported to the client as invalid
// credentials; the caller logs which one it was.
func (a *Account) Login(ctx context.Context, client, username, plaintext string) (SignIn, error) {
	acct, err := a.store.Account()
	if err != nil && !errors.Is(err, credstore.ErrUnclaimed) {
		return SignIn{}, fmt.Errorf("read the administrator account: %w", err)
	}
	isAccount := err == nil && subtle.ConstantTimeCompare([]byte(username), []byte(acct.Username)) == 1
	if err = a.guard.CheckPassword(ctx, client, isAccount, acct.PasswordHash, plaintext); err != nil {
		return SignIn{}, err
	}
	if acct.TOTPSecret != "" {
		pending, beginErr := a.sessions.BeginSecondFactor(acct.Username)
		if beginErr != nil {
			return SignIn{}, fmt.Errorf("begin the second factor: %w", beginErr)
		}
		return SignIn{Tokens: session.Tokens{}, Challenge: &pending}, nil
	}
	a.guard.Reset()
	tokens, err := a.sessions.Start(acct.Username)
	return SignIn{Tokens: tokens, Challenge: nil}, err
}

// IsUsername reports, in constant time, whether name is the administrator's
// username. A failed login logs the submitted name only when it is: people
// type their password into the username field, and that must not reach a log.
func (a *Account) IsUsername(name string) bool {
	acct, err := a.store.Account()
	return err == nil && subtle.ConstantTimeCompare([]byte(name), []byte(acct.Username)) == 1
}

// RecoveryStatus is the body of GET /api/v1/recovery/status. It polls for the
// operator's trigger file, logging a token it issues, and reports how to ask
// for a token and any outstanding one. An unclaimed daemon has nothing to
// recover and answers inactive with no steps.
func (a *Account) RecoveryStatus() (recovery.Status, error) {
	if _, err := a.store.Account(); err != nil {
		if errors.Is(err, credstore.ErrUnclaimed) {
			return recovery.Status{Active: false, TriggerStep: nil, TokenStep: nil, ExpiresAt: nil}, nil
		}
		return recovery.Status{}, fmt.Errorf("read the administrator account: %w", err)
	}
	// Poll here, before Status polls again, so the token this request issues
	// is logged; Status leaves an outstanding token alone.
	issued, fresh, err := a.recovery.Poll()
	if err != nil {
		return recovery.Status{}, fmt.Errorf("poll for password recovery: %w", err)
	}
	if fresh {
		a.logger.Warn("Password recovery requested: the token is in this file",
			"event", "auth.recovery.token_issued", "path", issued.Path, "expires", issued.ExpiresAt)
	}
	status, err := a.recovery.Status()
	if err != nil {
		return recovery.Status{}, fmt.Errorf("poll for password recovery: %w", err)
	}
	return status, nil
}

// Recover replaces the password with the recovery token, clears the second
// factors in the same write and ends every session, the local CLI credential
// included. It returns the administrator's username for the audit record. As with setup,
// the token is checked before the policy and the guarded hash run. API
// tokens are automation credentials, not the human account's, and survive.
// A TOTP enrolment staged in memory belongs to a session RevokeAll ends, so
// nothing can confirm it.
func (a *Account) Recover(ctx context.Context, client, token, plaintext string) (string, error) {
	acct, err := a.store.Account()
	if err != nil {
		if errors.Is(err, credstore.ErrUnclaimed) {
			return "", ErrUnclaimed
		}
		return "", fmt.Errorf("read the administrator account: %w", err)
	}
	err = a.recovery.Recover(ctx, token, func(ctx context.Context) error {
		hash, hashErr := a.guardedHash(ctx, client, acct.Username, plaintext)
		if hashErr != nil {
			return hashErr
		}
		return a.store.ResetPassword(hash)
	})
	if err != nil && !errors.Is(err, recovery.ErrLeftover) {
		return "", err
	}
	a.passwordReplaced()
	a.sessions.RevokeAll()
	a.guard.Reset()
	return acct.Username, nil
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
	if err := credstore.ValidateUsername(username); err != nil {
		return "", err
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
