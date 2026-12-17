// SPDX-License-Identifier: BUSL-1.1

package account

import (
	"os"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/credstore"
	"github.com/MustardSeedNetworks/foundation/pkg/setupcode"
)

// SetClock replaces the clock step-up grants are judged by.
func (a *Account) SetClock(now func() time.Time) { a.now = now }

// Epoch is the epoch the session manager binds sessions for name to.
func (a *Account) Epoch(name string) uint64 { return a.epoch(name) }

// BreakSetupCode leaves a with a setup-code manager whose directory is gone,
// so the next code it issues cannot be written.
func (a *Account) BreakSetupCode(t *testing.T) {
	t.Helper()
	trust, err := credstore.ProcessTrust()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	m, err := setupcode.New(dir, setupcode.DefaultTTL, setupcode.Options{Trust: trust})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	a.setup = m
}
