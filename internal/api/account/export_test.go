// SPDX-License-Identifier: BUSL-1.1

package account

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
)

// SetClock replaces the clock step-up grants are judged by.
func (a *Account) SetClock(now func() time.Time) { a.now = now }

// Epoch is the epoch the session manager binds sessions for name to, 0 when the
// store cannot be read.
func (a *Account) Epoch(name string) uint64 {
	epoch, _ := a.epoch(context.Background(), name)
	return epoch
}

// BreakSetupCode leaves a with a setup-code manager whose directory is a file,
// so the next code it issues cannot be written.
func (a *Account) BreakSetupCode(t *testing.T) {
	t.Helper()
	trust, err := credstore.ProcessTrust()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "setup")
	m, err := setupcode.New(dir, setupcode.DefaultTTL, setupcode.Options{Trust: trust})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a.setup = m
}

// IssueStaleGrant issues a recovery grant for the epoch before the current one,
// and the cookie of the browser that holds it.
func (a *Account) IssueStaleGrant(t *testing.T) (string, *http.Cookie) {
	t.Helper()
	acct, err := a.store.Account()
	if err != nil {
		t.Fatal(err)
	}
	acct.Epoch--
	const browser = "the-browser-that-proved-the-passkey"
	grant, err := a.grants.Issue(grantAccount(acct), browser)
	if err != nil {
		t.Fatal(err)
	}
	return grant.Grant, &http.Cookie{Name: recoveryScope().Name, Value: browser}
}

// HoldHashSlots takes every password-hash slot the login guard gives client,
// until the function it returns is called.
func (a *Account) HoldHashSlots(t *testing.T, client string) func() {
	t.Helper()
	done := make(chan struct{})
	var held, finished sync.WaitGroup
	for range maxVerifiesPerClient {
		held.Add(1)
		finished.Go(func() {
			err := a.guard.Hash(t.Context(), client, func() error {
				held.Done()
				<-done
				return nil
			})
			if err != nil {
				t.Errorf("hold a hash slot: %v", err)
				held.Done()
			}
		})
	}
	held.Wait()
	return func() {
		close(done)
		finished.Wait()
	}
}
