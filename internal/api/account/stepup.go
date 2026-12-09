// SPDX-License-Identifier: BUSL-1.1

package account

// Step-up: an administrator who is already signed in re-enters the password
// before an action that changes the host (ADR 0010). The proof is a random
// token bound to the browser session that asked for it, redeemable once and
// for StepUpLifetime, so a stolen session cookie alone cannot run those
// actions. The mechanism is niac's own for now; it is a foundation candidate
// once a second product needs it.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
)

// StepUpLifetime is how long a step-up token stays redeemable. Long enough to
// confirm a dialog, short enough that a token left in memory is soon useless.
const StepUpLifetime = 5 * time.Minute

// stepUpTokenBytes is the token's entropy: 256 bits.
const stepUpTokenBytes = 32

// ErrStepUpRequired means a sensitive request carried no step-up token, or one
// that is unknown, expired, already used or minted for another session.
var ErrStepUpRequired = errors.New("account: re-enter the password to confirm this action")

type stepUpGrant struct {
	sessionID string
	expires   time.Time
}

// StepUp re-checks the administrator's password for the session sessionID
// and returns a single-use token for one sensitive action. The check runs
// under the login guard, so failures count toward the account lock exactly as
// failed sign-ins do and refusals are lockout.ErrInvalidCredentials,
// lockout.ErrLocked or lockout.ErrBusy.
func (a *Account) StepUp(ctx context.Context, client, sessionID, plaintext string) (string, time.Time, error) {
	acct, err := a.store.Account()
	if err != nil {
		return "", time.Time{}, fmt.Errorf("read the administrator account: %w", err)
	}
	if err = a.guard.CheckPassword(ctx, client, true, acct.PasswordHash, plaintext); err != nil {
		return "", time.Time{}, err
	}
	a.guard.Reset()

	raw := make([]byte, stepUpTokenBytes)
	if _, err = rand.Read(raw); err != nil {
		return "", time.Time{}, fmt.Errorf("generate the step-up token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := a.now()
	expires := now.Add(StepUpLifetime)

	a.stepUpMu.Lock()
	defer a.stepUpMu.Unlock()
	for key, grant := range a.stepUps {
		if !now.Before(grant.expires) {
			delete(a.stepUps, key)
		}
	}
	a.stepUps[stepUpKey(token)] = stepUpGrant{sessionID: sessionID, expires: expires}
	return token, expires, nil
}

// RedeemStepUp spends token for the session sessionID. A token is removed on
// any redemption attempt, matching or not, so it can never be tried twice.
func (a *Account) RedeemStepUp(sessionID, token string) error {
	if token == "" || sessionID == "" {
		return ErrStepUpRequired
	}
	key := stepUpKey(token)
	a.stepUpMu.Lock()
	grant, ok := a.stepUps[key]
	delete(a.stepUps, key)
	a.stepUpMu.Unlock()
	if !ok || grant.sessionID != sessionID || !a.now().Before(grant.expires) {
		return ErrStepUpRequired
	}
	return nil
}

// stepUpKey is the map key for a token: its SHA-256, so the map never holds a
// redeemable value and a lookup leaks nothing through timing.
func stepUpKey(token string) [sha256.Size]byte {
	return sha256.Sum256([]byte(token))
}
