// SPDX-License-Identifier: BUSL-1.1

package account_test

import (
	"errors"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/session"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
)

// TestFactorChangesNeedTheirSession: the account store refuses a factor change
// asked for from a session that has ended.
func TestFactorChangesNeedTheirSession(t *testing.T) {
	a, _ := claimed(t)
	ended := session.Claims{SessionID: "s", Epoch: a.Epoch(setupcode.DefaultUsername) - 1}
	for name, change := range map[string]func() error{
		"rename a passkey": func() error { return a.RenamePasskey(ended, "id", "name") },
		"remove a passkey": func() error { return a.RemovePasskey(ended, "id") },
	} {
		if err := change(); !errors.Is(err, credstore.ErrSessionEnded) {
			t.Errorf("%s: %v, want ErrSessionEnded", name, err)
		}
	}
}
