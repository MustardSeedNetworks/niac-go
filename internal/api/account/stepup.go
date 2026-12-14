// SPDX-License-Identifier: BUSL-1.1

package account

// Step-up: an administrator who is already signed in re-enters the password
// before an action that changes the host (ADR 0010). The mechanism is
// foundation's pkg/stepup; this binds it to the account's password and its
// login guard, so failures count toward the same lock as failed sign-ins.

import (
	"context"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/session"
	"github.com/MustardSeedNetworks/foundation/pkg/stepup"
)

// StepUpLifetime is how long a step-up token stays redeemable.
const StepUpLifetime = stepup.Lifetime

// StepUp re-checks the administrator's password for the browser session c and
// returns a single-use token for one sensitive action. Refusals are
// stepup.ErrBrowserOnly or the guard's lockout.ErrInvalidCredentials,
// lockout.ErrLocked or lockout.ErrBusy. A correct password does not clear the
// failure count; the next completed sign-in does.
func (a *Account) StepUp(
	ctx context.Context, client string, c session.Claims, plaintext string,
) (string, time.Time, error) {
	acct, err := a.store.Account()
	if err != nil {
		return "", time.Time{}, fmt.Errorf("read the administrator account: %w", err)
	}
	return a.stepUps.Grant(ctx, client, c, acct.PasswordHash, plaintext)
}

// StepUps holds the outstanding step-up grants that guarded routes redeem.
func (a *Account) StepUps() *stepup.Store { return a.stepUps }
