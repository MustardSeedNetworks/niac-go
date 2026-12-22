// SPDX-License-Identifier: BUSL-1.1

package account_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/lockout"
	"github.com/MustardSeedNetworks/roots/pkg/passkey/passkeytest"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

// recoveryGrant proves auth's passkey for a recovery and returns the grant and
// the cookie that ties it to the browser.
func recoveryGrant(t *testing.T, a *account.Account, auth *passkeytest.Authenticator) (string, *http.Cookie) {
	t.Helper()
	options, cookie, err := a.BeginPasskeyRecovery()
	if err != nil {
		t.Fatal(err)
	}
	body := auth.Assert(t, options.Response.Challenge.String(), auth.Handle)
	grant, kept, err := a.FinishPasskeyRecovery(finishRequest(t, account.PasskeyRecoveryPath+"finish", cookie, body))
	if err != nil {
		t.Fatalf("FinishPasskeyRecovery: %v", err)
	}
	return grant.Grant, kept
}

func spend(t *testing.T, a *account.Account, grant string, cookie *http.Cookie, password string) error {
	t.Helper()
	_, _, err := a.RecoverWithPasskey(finishRequest(t, account.PasskeyRecoveryPath+"complete", cookie, nil),
		"192.0.2.1", recovery.PasskeyCompleteRequest{Grant: grant, Password: password})
	return err
}

func TestAGrantDiesWithThePasswordItWasEarnedUnder(t *testing.T) {
	t.Parallel()
	const third = "copper lantern drifting north 9"
	tests := []struct {
		name   string
		change func(*testing.T, *account.Account, *passkeytest.Authenticator)
	}{
		{"file recovery", func(t *testing.T, a *account.Account, _ *passkeytest.Authenticator) {
			t.Helper()
			recoverWithToken(t, a)
		}},
		{"password change", func(t *testing.T, a *account.Account, _ *passkeytest.Authenticator) {
			t.Helper()
			in, err := a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, goodPassword)
			if err != nil {
				t.Fatal(err)
			}
			claims, err := a.Sessions().Authenticate(in.Tokens.Access)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = a.ChangePassword(t.Context(), "192.0.2.1", claims, goodPassword, otherPassword); err != nil {
				t.Fatal(err)
			}
		}},
		{"another passkey recovery", func(t *testing.T, a *account.Account, auth *passkeytest.Authenticator) {
			t.Helper()
			grant, cookie := recoveryGrant(t, a, auth)
			if err := spend(t, a, grant, cookie, otherPassword); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := passkeyAccount(t)
			auth := enrol(t, a, browser("s1"))
			grant, cookie := recoveryGrant(t, a, auth)
			tt.change(t, a, auth)
			if err := spend(t, a, grant, cookie, third); !errors.Is(err, recovery.ErrNoGrant) {
				t.Fatalf("a grant from before the change = %v, want ErrNoGrant", err)
			}
			if _, err := a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, otherPassword); err != nil {
				t.Fatalf("the new password no longer signs in: %v", err)
			}
		})
	}
}

// Clearing the grants misses one that is out of the store being spent; the
// epoch it names refuses it.
func TestAGrantFromAnEarlierEpochIsRefused(t *testing.T) {
	t.Parallel()
	a := passkeyAccount(t)
	enrol(t, a, browser("s1"))
	grant, cookie := a.IssueStaleGrant(t)
	if err := spend(t, a, grant, cookie, otherPassword); !errors.Is(err, recovery.ErrNoGrant) {
		t.Fatalf("a grant from an earlier epoch = %v, want ErrNoGrant", err)
	}
}

func TestFailedRecoveryProofsNeitherLockNorClearTheLock(t *testing.T) {
	t.Parallel()
	a := passkeyAccount(t)
	auth := enrol(t, a, browser("s1"))
	stranger := passkeytest.New(t, testRPID, testOrigin)
	refuse := func() {
		t.Helper()
		options, cookie, err := a.BeginPasskeyRecovery()
		if err != nil {
			t.Fatal(err)
		}
		body := stranger.Assert(t, options.Response.Challenge.String(), []byte("someone-else"))
		if _, _, err = a.FinishPasskeyRecovery(
			finishRequest(t, account.PasskeyRecoveryPath+"finish", cookie, body),
		); !errors.Is(err, account.ErrPasskeyRejected) {
			t.Fatalf("a stranger's passkey = %v, want ErrPasskeyRejected", err)
		}
		if err = spend(t, a, "made-up", cookie, otherPassword); !errors.Is(err, recovery.ErrNoGrant) {
			t.Fatalf("a made-up grant = %v, want ErrNoGrant", err)
		}
	}
	for range account.MaxFailedLogins + 1 {
		refuse()
	}
	if _, err := a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, goodPassword); err != nil {
		t.Fatalf("failed recovery proofs locked the password sign-in: %v", err)
	}

	lock(t, a, account.MaxFailedLogins)
	refuse()
	if _, err := a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, goodPassword); err == nil {
		t.Fatal("a failed recovery proof cleared the lock")
	}
	// The administrator who holds the passkey still gets back in.
	grant, cookie := recoveryGrant(t, a, auth)
	if err := spend(t, a, grant, cookie, otherPassword); err != nil {
		t.Fatalf("recovery while locked: %v", err)
	}
	if _, err := a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, otherPassword); err != nil {
		t.Fatalf("a completed recovery left the lock on: %v", err)
	}
}

// The new password is hashed under the login guard's caps, so a caller with no
// session cannot start any number of derivations; the grant survives the wait.
func TestRecoveryHashesUnderTheLoginGuard(t *testing.T) {
	t.Parallel()
	a := passkeyAccount(t)
	auth := enrol(t, a, browser("s1"))
	grant, cookie := recoveryGrant(t, a, auth)
	release := a.HoldHashSlots(t, "192.0.2.1")
	err := spend(t, a, grant, cookie, otherPassword)
	release()
	if !errors.Is(err, lockout.ErrBusy) {
		t.Fatalf("recovery with every hash slot taken = %v, want ErrBusy", err)
	}
	if err = spend(t, a, grant, cookie, otherPassword); err != nil {
		t.Fatalf("the grant after a busy refusal: %v", err)
	}
}
