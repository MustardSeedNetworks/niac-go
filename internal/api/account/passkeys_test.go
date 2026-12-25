// SPDX-License-Identifier: BUSL-1.1

package account_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/lockout"
	"github.com/MustardSeedNetworks/roots/pkg/passkey"
	"github.com/MustardSeedNetworks/roots/pkg/session"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/go-webauthn/webauthn/protocol"

	"github.com/MustardSeedNetworks/roots/pkg/passkey/passkeytest"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

const (
	testRPID   = "niac.example.com"
	testOrigin = "https://niac.example.com:8445"
)

// passkeyAccount is a claimed account with passkeys on for testOrigin.
func passkeyAccount(t *testing.T) *account.Account {
	t.Helper()
	a, _ := claimed(t)
	if err := a.EnablePasskeys(passkey.ConfigFor(testOrigin, 8445, "NIAC")); err != nil {
		t.Fatal(err)
	}
	return a
}

// finishRequest is the browser's POST to a finish route: the authenticator's
// answer, with the ceremony cookie begin set.
func finishRequest(t *testing.T, path string, cookie *http.Cookie, body []byte) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, bytes.NewReader(body))
	if cookie != nil {
		r.AddCookie(cookie)
	}
	return r
}

// enrol registers a soft authenticator for the browser session c.
func enrol(t *testing.T, a *account.Account, c session.Claims) *passkeytest.Authenticator {
	t.Helper()
	c.Epoch = a.Epoch(c.Username)
	options, cookie, err := a.BeginPasskeyRegistration(c)
	if err != nil {
		t.Fatal(err)
	}
	handle, ok := options.Response.User.ID.(protocol.URLEncodedBase64)
	if !ok {
		t.Fatalf("user handle is %T", options.Response.User.ID)
	}
	auth := passkeytest.New(t, testRPID, testOrigin)
	body := auth.Register(t, options.Response.Challenge.String(), handle)
	if _, _, err = a.FinishPasskeyRegistration(c,
		finishRequest(t, account.WebAuthnRegisterFinishPath, cookie, body), "laptop"); err != nil {
		t.Fatalf("FinishPasskeyRegistration: %v", err)
	}
	return auth
}

// signInWith runs a passkey sign-in, signing with handle.
func signInWith(t *testing.T, a *account.Account, auth *passkeytest.Authenticator, handle []byte) error {
	t.Helper()
	options, cookie, err := a.BeginPasskeyLogin()
	if err != nil {
		t.Fatal(err)
	}
	body := auth.Assert(t, options.Response.Challenge.String(), handle)
	_, _, spent, err := a.FinishPasskeyLogin(finishRequest(t, account.WebAuthnLoginFinishPath, cookie, body))
	if spent == nil || spent.MaxAge >= 0 {
		t.Fatalf("finish did not expire the ceremony cookie: %+v", spent)
	}
	return err
}

func lock(t *testing.T, a *account.Account, failures int) {
	t.Helper()
	for range failures {
		if _, err := a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, otherPassword); err == nil {
			t.Fatal("wrong password accepted")
		}
	}
}

func TestPasskeysOffWithoutRelyingParty(t *testing.T) {
	t.Parallel()
	a, _ := claimed(t)
	if a.PasskeyOrigin() != "" {
		t.Fatalf("origin %q before EnablePasskeys", a.PasskeyOrigin())
	}
	if _, _, err := a.BeginPasskeyLogin(); !errors.Is(err, account.ErrPasskeysOff) {
		t.Fatalf("BeginPasskeyLogin = %v, want ErrPasskeysOff", err)
	}
	if err := a.EnablePasskeys(passkey.ConfigFor("https://192.0.2.7:8445", 8445, "NIAC")); err == nil {
		t.Fatal("an IP-address origin was accepted")
	}
	if a.PasskeyOrigin() != "" {
		t.Fatal("a refused origin turned passkeys on")
	}
}

func TestCeremonyCookiesAreScopedAndHardened(t *testing.T) {
	t.Parallel()
	a := passkeyAccount(t)
	_, login, err := a.BeginPasskeyLogin()
	if err != nil {
		t.Fatal(err)
	}
	_, register, err := a.BeginPasskeyRegistration(browser("s1"))
	if err != nil {
		t.Fatal(err)
	}
	for path, c := range map[string]*http.Cookie{
		account.WebAuthnLoginFinishPath: login, account.WebAuthnRegisterFinishPath: register,
	} {
		if c.Path != path || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.MaxAge <= 0 {
			t.Errorf("cookie %s = %+v, want HttpOnly, Secure, SameSite=Strict on %s", c.Name, c, path)
		}
	}
}

func TestPasskeyEnrolSignInAndCounter(t *testing.T) {
	t.Parallel()
	a := passkeyAccount(t)
	auth := enrol(t, a, browser("s1"))
	passkeys, err := a.Passkeys()
	if err != nil || len(passkeys) != 1 || passkeys[0].Name != "laptop" {
		t.Fatalf("Passkeys = %+v, %v", passkeys, err)
	}
	if err = signInWith(t, a, auth, auth.Handle); err != nil {
		t.Fatalf("sign-in: %v", err)
	}
	if passkeys, _ = a.Passkeys(); passkeys[0].LastUsedAt.IsZero() ||
		passkeys[0].Credential.Authenticator.SignCount != 1 {
		t.Fatalf("sign-in not recorded: %+v", passkeys[0])
	}
}

func TestPasskeyRegistrationBelongsToItsSession(t *testing.T) {
	t.Parallel()
	a := passkeyAccount(t)
	options, cookie, err := a.BeginPasskeyRegistration(browser("s1"))
	if err != nil {
		t.Fatal(err)
	}
	handle, _ := options.Response.User.ID.(protocol.URLEncodedBase64)
	body := passkeytest.New(t, testRPID, testOrigin).Register(t, options.Response.Challenge.String(), handle)
	_, _, err = a.FinishPasskeyRegistration(browser("s2"),
		finishRequest(t, account.WebAuthnRegisterFinishPath, cookie, body), "laptop")
	if !errors.Is(err, account.ErrNoCeremony) {
		t.Fatalf("another session finished the enrolment: %v", err)
	}
}

func TestPasskeySignInClearsTheLock(t *testing.T) {
	t.Parallel()
	a := passkeyAccount(t)
	auth := enrol(t, a, browser("s1"))
	lock(t, a, account.MaxFailedLogins)
	if _, err := a.Login(
		t.Context(),
		"192.0.2.1",
		setupcode.DefaultUsername,
		goodPassword,
	); !errors.Is(
		err,
		lockout.ErrLocked,
	) {
		t.Fatalf("locked account admitted a password: %v", err)
	}
	if err := signInWith(t, a, auth, auth.Handle); err != nil {
		t.Fatalf("passkey refused while the password is locked: %v", err)
	}
	if _, err := a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, goodPassword); err != nil {
		t.Fatalf("passkey sign-in left the lock in place: %v", err)
	}
}

func TestFailedPasskeyDoesNotCountTowardTheLock(t *testing.T) {
	t.Parallel()
	a := passkeyAccount(t)
	auth := enrol(t, a, browser("s1"))
	lock(t, a, account.MaxFailedLogins-1)
	for _, handle := range [][]byte{[]byte("not-the-account"), auth.Handle} {
		stranger := passkeytest.New(t, testRPID, testOrigin)
		if err := signInWith(t, a, stranger, handle); !errors.Is(err, account.ErrPasskeyRejected) {
			t.Fatalf("unknown passkey: %v, want ErrPasskeyRejected", err)
		}
	}
	if _, err := a.Login(t.Context(), "192.0.2.1", setupcode.DefaultUsername, goodPassword); err != nil {
		t.Fatalf("refused passkeys counted toward the lock: %v", err)
	}
}

func TestPasskeySignInNeedsItsCeremonyCookie(t *testing.T) {
	t.Parallel()
	a := passkeyAccount(t)
	auth := enrol(t, a, browser("s1"))
	options, _, err := a.BeginPasskeyLogin()
	if err != nil {
		t.Fatal(err)
	}
	body := auth.Assert(t, options.Response.Challenge.String(), auth.Handle)
	if _, _, _, err = a.FinishPasskeyLogin(
		finishRequest(t, account.WebAuthnLoginFinishPath, nil, body),
	); !errors.Is(
		err,
		account.ErrNoCeremony,
	) {
		t.Fatalf("finish without the cookie: %v, want ErrNoCeremony", err)
	}
}

func TestRecoveryEndsPasskeyCeremonies(t *testing.T) {
	t.Parallel()
	a, _ := claimed(t)
	if err := a.EnablePasskeys(passkey.ConfigFor(testOrigin, 8445, "NIAC")); err != nil {
		t.Fatal(err)
	}
	auth := enrol(t, a, browser("s1"))
	options, cookie, err := a.BeginPasskeyLogin()
	if err != nil {
		t.Fatal(err)
	}
	recoverWithToken(t, a)
	body := auth.Assert(t, options.Response.Challenge.String(), auth.Handle)
	if _, _, _, err = a.FinishPasskeyLogin(
		finishRequest(t, account.WebAuthnLoginFinishPath, cookie, body),
	); !errors.Is(
		err,
		account.ErrNoCeremony,
	) {
		t.Fatalf("a ceremony begun before recovery finished after it: %v", err)
	}
	if passkeys, _ := a.Passkeys(); len(passkeys) != 0 {
		t.Fatalf("recovery kept %d passkeys", len(passkeys))
	}
}

// recoverWithToken resets the password with a recovery token from the host.
func recoverWithToken(t *testing.T, a *account.Account) {
	t.Helper()
	status, err := a.RecoveryStatus()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(status.TriggerStep.File, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if status, err = a.RecoveryStatus(); err != nil || !status.Active {
		t.Fatalf("RecoveryStatus after trigger = %+v, %v", status, err)
	}
	if _, err = a.Recover(t.Context(), "192.0.2.1", readFile(t, status.TokenStep.File), otherPassword); err != nil {
		t.Fatalf("Recover: %v", err)
	}
}
