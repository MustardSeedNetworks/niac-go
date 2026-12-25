// SPDX-License-Identifier: BUSL-1.1

package account

// The authenticator-app second factor (roots pkg/totp). Enrolment is staged
// for the browser session that began it, behind the product's step-up, and
// only that session can confirm it. With a factor enrolled, a correct
// password opens no session: it buys one code check (pkg/session second
// factor), and every code check runs under the login guard, so wrong codes
// lock the account exactly as wrong passwords do.

import (
	"errors"
	"fmt"

	"github.com/MustardSeedNetworks/roots/pkg/lockout"
	"github.com/MustardSeedNetworks/roots/pkg/session"
	"github.com/MustardSeedNetworks/roots/pkg/totp"
)

// totpIssuer names niac in the operator's authenticator app.
const totpIssuer = "NIAC"

// SignIn is the outcome of a correct password: either a session, or the
// challenge the second-factor step redeems.
type SignIn struct {
	// Tokens is the new session when no second factor is due.
	Tokens session.Tokens
	// Challenge is set instead when a TOTP code is due.
	Challenge *session.Pending
}

// TOTPEnabled reports whether an authenticator app is enrolled.
func (a *Account) TOTPEnabled() (bool, error) {
	enabled, err := a.totp.Enabled()
	if err != nil {
		return false, fmt.Errorf("read the administrator account: %w", err)
	}
	return enabled, nil
}

// BeginTOTP stages an enrolment for the browser session c. The caller has
// stepped up. totp.ErrAlreadyEnrolled when a factor is already enrolled.
func (a *Account) BeginTOTP(c session.Claims) (totp.Enrolment, error) {
	return a.totp.BeginEnrolment(c.SessionID)
}

// ConfirmTOTP saves the enrolment the session c began, once code verifies.
// totp.ErrNoEnrolment when c began none (another session's is refused and
// kept), totp.ErrInvalidCode for a wrong code. A wrong code here does not
// count toward the lock: the caller was shown the secret, so there is nothing
// to guess.
func (a *Account) ConfirmTOTP(c session.Claims, code string) error {
	return a.totp.ConfirmEnrolment(c.SessionID, c.Epoch, code)
}

// DisableTOTP removes the factor once a current code proves the operator
// still holds it. The caller has stepped up with the password. The code is
// checked under the login guard: a wrong one counts toward the lock, and a
// locked account answers lockout.ErrLocked.
func (a *Account) DisableTOTP(c session.Claims, code string) error {
	if err := a.verifyCode(code); err != nil {
		return err
	}
	return a.totp.Disable(c.Epoch)
}

// verifyCode checks a TOTP code under the login guard. A wrong or replayed
// code records a failure; a store error frees the slot without one.
func (a *Account) verifyCode(code string) error {
	release, ok := a.guard.BeginAttempt()
	if !ok {
		return lockout.ErrLocked
	}
	err := a.totp.Verify(code)
	release(err == nil || !errors.Is(err, totp.ErrInvalidCode))
	return err
}

// FinishTOTPSignIn redeems the challenge a correct password returned with a
// code. The challenge is spent whatever the answer, so one password buys one
// guess; session.ErrInvalidToken means it was spent or expired. A completed
// sign-in clears the failure count, as a password-only sign-in does.
func (a *Account) FinishTOTPSignIn(challenge, code string) (string, session.Tokens, error) {
	var username string
	tokens, err := a.sessions.FinishSecondFactor(challenge, func(name string) error {
		username = name
		return a.verifyCode(code)
	})
	if err != nil {
		return username, session.Tokens{}, err
	}
	a.guard.Reset()
	return username, tokens, nil
}
