// SPDX-License-Identifier: BUSL-1.1

package updatepolicy_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/password"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/go-webauthn/webauthn/webauthn"
)

const (
	oldPassword = "the password before the update"
	newPassword = "the password set since the update"

	oldAuthenticator = "JBSWY3DPEHPK3PXP"
	newAuthenticator = "KRSXG5CTMVRXEZLU"
)

// account opens the administrator's store as the daemon does at start.
func (i install) account() *credstore.Store {
	i.t.Helper()
	store, err := credstore.Open(filepath.Join(i.dataDir, "auth"), credstore.Options{Trust: i.updater.DataDirTrust})
	if err != nil {
		i.t.Fatal(err)
	}

	return store
}

func (i install) setPassword(value string) {
	i.t.Helper()
	hash, err := password.Hash(value)
	if err != nil {
		i.t.Fatal(err)
	}
	store := i.account()
	claimed, err := store.Claimed()
	if err == nil && claimed {
		// A change in Settings; a recovery would clear the other factors too.
		err = store.Update(func(a *credstore.Account) error { a.PasswordHash = hash; return nil })
	} else if err == nil {
		err = store.Claim("admin", hash)
	}
	if err != nil {
		i.t.Fatal(err)
	}
}

// wantNewPassword checks that the administrator signs in with the new password
// and not with the old one.
func (i install) wantNewPassword() {
	i.t.Helper()
	held, err := i.account().Account()
	if err != nil {
		i.t.Fatalf("the administrator is gone: %v", err)
	}
	for value, ok := range map[string]bool{newPassword: true, oldPassword: false} {
		if got, verifyErr := password.Verify(held.PasswordHash, value); verifyErr != nil || got != ok {
			i.t.Errorf("%q signs in: %v, %v; want %v", value, got, verifyErr, ok)
		}
	}
}

func TestRollbackKeepsTheChangedPassword(t *testing.T) {
	i := newInstall(t, fakeRelease{})
	i.setPassword(oldPassword)
	i.update()
	i.setPassword(newPassword)

	i.rollBack()

	i.wantNewPassword()
}

// epoch is the one a session started now would carry.
func (i install) epoch() uint64 {
	i.t.Helper()
	held, err := i.account().Account()
	if err != nil {
		i.t.Fatal(err)
	}

	return held.Epoch
}

// addPasskey enrols a passkey, which the store keeps under its ID.
func (i install) addPasskey(name string) string {
	i.t.Helper()
	added, err := i.account().AddPasskey(i.epoch(), name, webauthn.Credential{
		ID: []byte(name), PublicKey: []byte("key of " + name),
	}, time.Now())
	if err != nil {
		i.t.Fatal(err)
	}

	return added.ID()
}

func (i install) setAuthenticator(secret string) {
	i.t.Helper()
	err := i.account().Update(func(a *credstore.Account) error { a.TOTPSecret = secret; return nil })
	if err != nil {
		i.t.Fatal(err)
	}
}

// replaceFactors removes a lost passkey, enrols another and replaces the
// authenticator.
func (i install) replaceFactors(lost string) {
	i.t.Helper()
	if err := i.account().RemovePasskey(i.epoch(), lost); err != nil {
		i.t.Fatal(err)
	}
	i.addPasskey("replacement")
	i.setAuthenticator(newAuthenticator)
}

// wantNewFactors checks that neither the lost passkey nor the old authenticator
// admits anyone.
func (i install) wantNewFactors() {
	i.t.Helper()
	held, err := i.account().Account()
	if err != nil {
		i.t.Fatal(err)
	}
	if len(held.Passkeys) != 1 || held.Passkeys[0].Name != "replacement" {
		i.t.Errorf("there are %d passkeys, want only the replacement", len(held.Passkeys))
	}
	if _, err = i.account().ResolvePasskey([]byte("lost"), held.UserHandle); err == nil {
		i.t.Error("the removed passkey signs in")
	}
	if held.TOTPSecret != newAuthenticator {
		i.t.Error("the authenticator from before is back")
	}
}

func TestRollbackKeepsTheChangedPasskeyAndAuthenticator(t *testing.T) {
	i := newInstall(t, fakeRelease{})
	i.setPassword(newPassword)
	lost := i.addPasskey("lost")
	i.setAuthenticator(oldAuthenticator)
	i.update()
	i.replaceFactors(lost)

	i.rollBack()

	i.wantNewFactors()
}

// Setup finished since the update must not open again.
func TestRollbackLeavesSetupClosed(t *testing.T) {
	i := newInstall(t, fakeRelease{})
	i.write("niac.db", "before")
	i.update()
	i.setPassword(newPassword)

	i.rollBack()

	i.wantNewPassword()
}

// The new release comes up, the password is changed on it, and it is then found
// unhealthy.
func TestUndoneUpdateKeepsTheChangedPassword(t *testing.T) {
	i := newInstall(t, fakeRelease{})
	i.setPassword(oldPassword)
	i.updater.Health = func(_ context.Context, version string) error {
		if version == "0.1.0" {
			return nil
		}
		i.setPassword(newPassword)

		return errors.New("not healthy")
	}
	if _, err := i.updater.Run(t.Context()); !errors.Is(err, update.ErrRolledBack) {
		t.Fatalf("update = %v, want ErrRolledBack", err)
	}
	i.wantNewPassword()
}

// The same on the older release, when going back to it fails.
func TestFailedRollbackKeepsTheChangedPasswordAndFactors(t *testing.T) {
	i := newInstall(t, fakeRelease{})
	i.setPassword(oldPassword)
	lost := i.addPasskey("lost")
	i.setAuthenticator(oldAuthenticator)
	i.update()
	var once sync.Once // the updater asks again until its time is up
	i.updater.Health = func(_ context.Context, version string) error {
		if version != "0.1.0" {
			return nil
		}
		once.Do(func() {
			i.setPassword(newPassword)
			i.replaceFactors(lost)
		})

		return errors.New("not healthy")
	}
	request := update.Request{
		Action: update.ActionRollback, Version: "0.1.0",
		Trigger: update.TriggerRequest, RequestedAt: time.Now(), By: "admin",
	}
	if err := update.SaveRequest(i.dataDir, request); err != nil {
		t.Fatal(err)
	}
	if _, err := i.updater.Run(t.Context()); err == nil {
		t.Fatal("the rollback did not fail")
	}
	i.wantNewPassword()
	i.wantNewFactors()
}
