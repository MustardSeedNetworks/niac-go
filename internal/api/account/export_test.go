// SPDX-License-Identifier: BUSL-1.1

package account

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
)

// SetClock replaces the clock step-up grants are judged by.
func (a *Account) SetClock(now func() time.Time) { a.now = now }

// Epoch is the epoch the session manager binds sessions for name to.
func (a *Account) Epoch(name string) uint64 { return a.epoch(name) }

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
