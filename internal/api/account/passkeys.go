// SPDX-License-Identifier: BUSL-1.1

package account

// Passkeys (roots pkg/passkey over the credential store). The relying party
// is the origin operators browse to (ADR 0013): --public-origin, else
// https://localhost on the bound port. Enrolment belongs to the browser
// session that stepped up for it; sign-in is discoverable, so no username is
// asked for. A passkey sign-in is not a password attempt: it never takes a
// slot from the login guard, a refused assertion does not count toward the
// lock, and a verified one clears the lock, because it proved a factor the
// guessing the lock stops cannot reach.

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/passkey"
	"github.com/MustardSeedNetworks/roots/pkg/session"
	"github.com/go-webauthn/webauthn/protocol"
)

// The finish routes. Each ceremony cookie is scoped to its own, so it travels
// with no other request.
const (
	WebAuthnRegisterFinishPath = "/api/v1/auth/passkeys/finish"
	WebAuthnLoginFinishPath    = "/api/v1/auth/passkey/login/finish"
)

// registerScope and loginScope are the ceremony cookies, each scoped to its
// finish route.
func registerScope() passkey.CookieScope {
	return passkey.CookieScope{
		Purpose: passkey.Registration, Name: cookiePrefix + "_passkey_register", Path: WebAuthnRegisterFinishPath,
	}
}

func loginScope() passkey.CookieScope {
	return passkey.CookieScope{
		Purpose: passkey.Login,
		Name:    cookiePrefix + "_passkey_login",
		Path:    WebAuthnLoginFinishPath,
	}
}

var (
	// ErrPasskeysOff means the daemon has no relying party: the configured
	// public origin was refused at start-up.
	ErrPasskeysOff = errors.New("account: passkeys are not available on this daemon")
	// ErrNoCeremony means the ceremony cookie is missing, spent, expired or
	// belongs to another browser or session.
	ErrNoCeremony = errors.New("account: no passkey ceremony in progress")
	// ErrPasskeyRejected means the authenticator's answer did not verify.
	ErrPasskeyRejected = errors.New("account: the passkey could not be verified")
)

// EnablePasskeys builds the relying party. Call it once, before the daemon
// serves; an error leaves passkeys off, never on another origin.
func (a *Account) EnablePasskeys(cfg passkey.Config) error {
	service, err := passkey.New(cfg)
	if err != nil {
		return fmt.Errorf("passkeys off for origin %q: %w", cfg.Origin, err)
	}
	a.passkeys, a.passkeyOrigin = service, cfg.Origin
	return nil
}

// PasskeyOrigin is the relying party's origin, empty while passkeys are off.
// The UI offers passkeys only on a page served from it.
func (a *Account) PasskeyOrigin() string { return a.passkeyOrigin }

// Passkeys lists the administrator's passkeys.
func (a *Account) Passkeys() ([]credstore.Passkey, error) {
	acct, err := a.store.Account()
	if err != nil {
		return nil, fmt.Errorf("read the administrator account: %w", err)
	}
	return acct.Passkeys, nil
}

// BeginPasskeyRegistration issues a creation challenge for the browser
// session c, which has stepped up, and the cookie that binds it to c.
func (a *Account) BeginPasskeyRegistration(
	c session.Claims,
) (*protocol.CredentialCreation, *http.Cookie, error) {
	if a.passkeys == nil {
		return nil, nil, ErrPasskeysOff
	}
	user, err := a.store.PasskeyUser()
	if err != nil {
		return nil, nil, fmt.Errorf("read the administrator account: %w", err)
	}
	options, ceremony, err := a.passkeys.BeginRegistration(user)
	if err != nil {
		return nil, nil, fmt.Errorf("begin passkey registration: %w", err)
	}
	cookie, err := a.ceremonies.Begin(*ceremony, string(user.WebAuthnID()), c.SessionID, registerScope())
	if err != nil {
		return nil, nil, fmt.Errorf("keep the passkey ceremony: %w", err)
	}
	return options, cookie, nil
}

// FinishPasskeyRegistration verifies the attestation in r's body against the
// ceremony the session c began, and saves the passkey as name. A non-nil
// cookie expires the ceremony's; set it whatever the outcome.
func (a *Account) FinishPasskeyRegistration(
	c session.Claims, r *http.Request, name string,
) (credstore.Passkey, *http.Cookie, error) {
	if a.passkeys == nil {
		return credstore.Passkey{}, nil, ErrPasskeysOff
	}
	user, err := a.store.PasskeyUser()
	if err != nil {
		return credstore.Passkey{}, nil, fmt.Errorf("read the administrator account: %w", err)
	}
	ceremony, spent, ok := a.ceremonies.Finish(r.Header, string(user.WebAuthnID()), c.SessionID, registerScope())
	if !ok {
		return credstore.Passkey{}, spent, ErrNoCeremony
	}
	credential, err := a.passkeys.FinishRegistration(user, ceremony, r)
	if err != nil {
		return credstore.Passkey{}, spent, fmt.Errorf("%w: %w", ErrPasskeyRejected, err)
	}
	added, err := a.store.AddPasskey(c.Epoch, name, *credential, a.now())
	return added, spent, err
}

// RenamePasskey renames the passkey with the given ID.
func (a *Account) RenamePasskey(c session.Claims, id, name string) error {
	return a.store.RenamePasskey(c.Epoch, id, name)
}

// RemovePasskey removes the passkey with the given ID. The caller has
// stepped up; the password remains a way in.
func (a *Account) RemovePasskey(c session.Claims, id string) error {
	return a.store.RemovePasskey(c.Epoch, id)
}

// BeginPasskeyLogin issues a discoverable assertion challenge and its cookie.
func (a *Account) BeginPasskeyLogin() (*protocol.CredentialAssertion, *http.Cookie, error) {
	return a.beginAssertion(loginScope())
}

// FinishPasskeyLogin verifies the assertion in r's body and opens a session.
// Success clears the login guard, a lock included; a refusal leaves the guard
// alone. A non-nil cookie expires the ceremony's; set it whatever the outcome.
func (a *Account) FinishPasskeyLogin(r *http.Request) (string, session.Tokens, *http.Cookie, error) {
	acct, spent, err := a.finishAssertion(r, loginScope())
	if err != nil {
		return "", session.Tokens{}, spent, err
	}
	a.guard.Reset()
	tokens, err := a.sessions.Start(acct.Username)
	return acct.Username, tokens, spent, err
}

// beginAssertion starts a username-free ceremony for sign-in or recovery.
func (a *Account) beginAssertion(scope passkey.CookieScope) (*protocol.CredentialAssertion, *http.Cookie, error) {
	if a.passkeys == nil {
		return nil, nil, ErrPasskeysOff
	}
	options, ceremony, err := a.passkeys.BeginLogin()
	if err != nil {
		return nil, nil, fmt.Errorf("begin the passkey ceremony: %w", err)
	}
	cookie, err := a.ceremonies.Begin(*ceremony, "", "", scope)
	if err != nil {
		return nil, nil, fmt.Errorf("keep the passkey ceremony: %w", err)
	}
	return options, cookie, nil
}

// finishAssertion verifies the assertion in r's body against scope's ceremony
// and returns the account whose passkey answered. The passkey's new sign
// counter is saved before the proof counts for anything, so a cloned
// authenticator cannot replay after a restart.
func (a *Account) finishAssertion(
	r *http.Request, scope passkey.CookieScope,
) (credstore.Account, *http.Cookie, error) {
	if a.passkeys == nil {
		return credstore.Account{}, nil, ErrPasskeysOff
	}
	ceremony, spent, ok := a.ceremonies.Finish(r.Header, "", "", scope)
	if !ok {
		return credstore.Account{}, spent, ErrNoCeremony
	}
	_, credential, err := a.passkeys.FinishLogin(a.store.ResolvePasskey, ceremony, r)
	if err != nil {
		return credstore.Account{}, spent, fmt.Errorf("%w: %w", ErrPasskeyRejected, err)
	}
	if err = a.store.UsePasskey(*credential, a.now()); err != nil {
		return credstore.Account{}, spent, fmt.Errorf("save the passkey's use: %w", err)
	}
	acct, err := a.store.Account()
	if err != nil {
		return credstore.Account{}, spent, fmt.Errorf("read the administrator account: %w", err)
	}
	return acct, spent, nil
}
