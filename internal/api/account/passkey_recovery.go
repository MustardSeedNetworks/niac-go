// SPDX-License-Identifier: BUSL-1.1

package account

// "Forgot password" for an administrator with a passkey (roots pkg/recovery).
// Begin and finish are a discoverable sign-in ceremony whose proof earns a
// grant, never a session; the grant buys one new password. The ceremony cookie
// carries the browser secret, and keeps it once finish has spent the ceremony,
// so only the browser that proved the passkey can spend the grant.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/passkey"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"
	"github.com/go-webauthn/webauthn/protocol"
)

// PasskeyRecoveryPath is the path the three passkey recovery routes share, and
// the only one their cookie travels to.
const PasskeyRecoveryPath = "/api/v1/recovery/passkey/"

func recoveryScope() passkey.CookieScope {
	return passkey.CookieScope{
		Purpose: passkey.Recovery, Name: cookiePrefix + "_passkey_recovery", Path: PasskeyRecoveryPath,
	}
}

// BeginPasskeyRecovery issues a discoverable assertion challenge and its
// cookie. The answer is the same whether or not the administrator has a
// passkey, so it tells a caller nothing about the account.
func (a *Account) BeginPasskeyRecovery() (*protocol.CredentialAssertion, *http.Cookie, error) {
	return a.beginAssertion(recoveryScope())
}

// FinishPasskeyRecovery verifies the assertion in r's body and issues the
// grant to set a new password. It opens no session and leaves the login guard
// alone, a refusal included. A non-nil cookie replaces the ceremony's; set it
// whatever the outcome.
func (a *Account) FinishPasskeyRecovery(r *http.Request) (recovery.PasskeyGrant, *http.Cookie, error) {
	browser := recoveryBrowser(r)
	acct, cookie, err := a.finishAssertion(r, recoveryScope())
	if err != nil {
		return recovery.PasskeyGrant{}, cookie, err
	}
	grant, err := a.grants.Issue(grantAccount(acct), browser)
	if err != nil {
		return recovery.PasskeyGrant{}, cookie, fmt.Errorf("issue the recovery grant: %w", err)
	}
	scope := recoveryScope()
	return grant, &http.Cookie{
		Name: scope.Name, Value: browser, Path: scope.Path, MaxAge: int(recovery.GrantTTL.Seconds()),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	}, nil
}

// RecoverWithPasskey spends the grant FinishPasskeyRecovery issued to r's
// browser on a new password, ends every session, the local CLI credential
// included, and returns the administrator's username for the audit record. The
// passkeys and authenticator app stay: the operator has just proved one.
// recovery.ErrNoGrant means the grant is spent, expired, another browser's, or
// was earned before the password last changed. A password the policy refuses
// leaves the grant usable. The returned cookie expires the grant's.
func (a *Account) RecoverWithPasskey(
	r *http.Request, client string, req recovery.PasskeyCompleteRequest,
) (string, *http.Cookie, error) {
	var username string
	err := a.grants.Redeem(r.Context(), req.Grant, recoveryBrowser(r),
		func(ctx context.Context, granted string) error {
			acct, err := a.store.Account()
			if err != nil {
				return fmt.Errorf("read the administrator account: %w", err)
			}
			hash, err := a.guardedHash(ctx, client, acct.Username, req.Password)
			if err != nil {
				return err
			}
			username = acct.Username
			return a.store.Update(func(next *credstore.Account) error {
				if grantAccount(*next) != granted {
					return recovery.ErrNoGrant
				}
				next.PasswordHash = hash
				return nil
			})
		})
	if err != nil && !errors.Is(err, recovery.ErrNoGrant) {
		return "", nil, err
	}
	scope := recoveryScope()
	spent := &http.Cookie{
		Name: scope.Name, Path: scope.Path, MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	}
	if err != nil {
		return "", spent, err
	}
	a.passwordReplaced()
	a.sessions.RevokeAll()
	a.guard.Reset()
	return username, spent, nil
}

// passwordReplaced ends the passkey ceremonies and recovery grants begun under
// the old password, so none of them finishes after it changed.
func (a *Account) passwordReplaced() {
	a.ceremonies.Clear()
	a.grants.Clear()
}

// grantAccount is what a grant is issued for: the single account at its current
// epoch, which moves when the password changes. A grant held out of the store
// while passwordReplaced clears it is refused by this instead.
func grantAccount(acct credstore.Account) string {
	return strconv.FormatUint(acct.Epoch, 10)
}

// recoveryBrowser is the browser secret in the recovery cookie:
// "<ceremony id>.<secret>" during the ceremony, the secret alone after it.
func recoveryBrowser(r *http.Request) string {
	cookie, err := r.Cookie(recoveryScope().Name)
	if err != nil {
		return ""
	}
	if _, secret, ok := strings.Cut(cookie.Value, "."); ok {
		return secret
	}
	return cookie.Value
}
