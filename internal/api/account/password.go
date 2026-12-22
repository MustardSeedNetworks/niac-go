// SPDX-License-Identifier: BUSL-1.1

package account

import (
	"context"
	"errors"

	"github.com/MustardSeedNetworks/roots/pkg/passwordchange"
	"github.com/MustardSeedNetworks/roots/pkg/session"
)

// ChangePassword replaces the password for the browser session c, proved by
// the current one (roots pkg/passwordchange). A wrong current password counts
// toward the sign-in lock. Every other session ends, the local CLI credential
// included, and so does every passkey ceremony and
// recovery grant; the caller gets the new session's tokens. Refusals and
// passwordchange.ErrSignInAgain are passwordchange's.
func (a *Account) ChangePassword(
	ctx context.Context, client string, c session.Claims, current, next string,
) (session.Tokens, error) {
	tokens, err := a.changer.Change(ctx, client, c, current, next)
	if err == nil || errors.Is(err, passwordchange.ErrSignInAgain) {
		a.passwordReplaced()
	}
	return tokens, err
}
