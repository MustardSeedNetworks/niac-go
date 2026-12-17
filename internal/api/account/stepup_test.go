// SPDX-License-Identifier: BUSL-1.1

package account_test

import (
	"errors"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/lockout"
	"github.com/MustardSeedNetworks/foundation/pkg/session"
	"github.com/MustardSeedNetworks/foundation/pkg/setupcode"
	"github.com/MustardSeedNetworks/foundation/pkg/stepup"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

func browser(id string) session.Claims {
	return session.Claims{Username: setupcode.DefaultUsername, SessionID: id, Kind: session.KindBrowser}
}

func TestStepUpTokenIsSingleUseAndBoundToItsSession(t *testing.T) {
	t.Parallel()
	a, _ := claimed(t)
	token, expires, err := a.StepUp(t.Context(), "192.0.2.1", browser("session-a"), goodPassword)
	if err != nil {
		t.Fatalf("StepUp: %v", err)
	}
	if got := time.Until(expires); got <= 0 || got > account.StepUpLifetime {
		t.Fatalf("expires in %v, want within %v", got, account.StepUpLifetime)
	}
	if err = a.StepUps().Redeem(browser("session-b"), token); !errors.Is(err, stepup.ErrRequired) {
		t.Fatalf("other session: got %v, want ErrRequired", err)
	}
	if err = a.StepUps().Redeem(browser("session-a"), token); !errors.Is(err, stepup.ErrRequired) {
		t.Fatalf("a token another session tried must be spent: got %v", err)
	}
	token, _, err = a.StepUp(t.Context(), "192.0.2.1", browser("session-a"), goodPassword)
	if err != nil {
		t.Fatalf("StepUp: %v", err)
	}
	if err = a.StepUps().Redeem(browser("session-a"), token); err != nil {
		t.Fatalf("first redemption: %v", err)
	}
	if err = a.StepUps().Redeem(browser("session-a"), token); !errors.Is(err, stepup.ErrRequired) {
		t.Fatalf("second redemption: got %v, want ErrRequired", err)
	}
}

func TestStepUpTokenExpiresOnTheAccountClock(t *testing.T) {
	t.Parallel()
	a, _ := claimed(t)
	now := time.Now()
	a.SetClock(func() time.Time { return now })
	token, _, err := a.StepUp(t.Context(), "192.0.2.1", browser("session-a"), goodPassword)
	if err != nil {
		t.Fatalf("StepUp: %v", err)
	}
	now = now.Add(account.StepUpLifetime)
	if err = a.StepUps().Redeem(browser("session-a"), token); !errors.Is(err, stepup.ErrRequired) {
		t.Fatalf("expired token: got %v, want ErrRequired", err)
	}
}

func TestStepUpWrongPasswordCountsTowardTheLock(t *testing.T) {
	t.Parallel()
	a, _ := claimed(t)
	for range account.MaxFailedLogins {
		if _, _, err := a.StepUp(t.Context(), "192.0.2.1", browser("session-a"), otherPassword); !errors.Is(
			err, lockout.ErrInvalidCredentials) && !errors.Is(err, lockout.ErrLocked) {
			t.Fatalf("wrong password: got %v", err)
		}
	}
	if _, _, err := a.StepUp(
		t.Context(),
		"192.0.2.1",
		browser("session-a"),
		goodPassword,
	); !errors.Is(
		err,
		lockout.ErrLocked,
	) {
		t.Fatalf("after %d failures: got %v, want ErrLocked", account.MaxFailedLogins, err)
	}
}

func TestStepUpSuccessDoesNotForgiveEarlierFailures(t *testing.T) {
	t.Parallel()
	a, _ := claimed(t)
	for range account.MaxFailedLogins - 1 {
		_, _, _ = a.StepUp(t.Context(), "192.0.2.1", browser("session-a"), otherPassword)
	}
	if _, _, err := a.StepUp(t.Context(), "192.0.2.1", browser("session-a"), goodPassword); err != nil {
		t.Fatalf("StepUp: %v", err)
	}
	_, _, _ = a.StepUp(t.Context(), "192.0.2.1", browser("session-a"), otherPassword)
	if _, _, err := a.StepUp(
		t.Context(),
		"192.0.2.1",
		browser("session-a"),
		goodPassword,
	); !errors.Is(
		err,
		lockout.ErrLocked,
	) {
		t.Fatalf("a step-up is not a sign-in and must not clear the count: got %v, want ErrLocked", err)
	}
}

func TestStepUpRefusesAnythingButABrowserSession(t *testing.T) {
	t.Parallel()
	a, _ := claimed(t)
	local := session.Claims{Username: setupcode.DefaultUsername, SessionID: "local", Kind: session.KindLocal}
	if _, _, err := a.StepUp(t.Context(), "192.0.2.1", local, goodPassword); !errors.Is(err, stepup.ErrBrowserOnly) {
		t.Fatalf("local credential: got %v, want ErrBrowserOnly", err)
	}
}
