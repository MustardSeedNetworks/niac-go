// SPDX-License-Identifier: BUSL-1.1

package account_test

import (
	"errors"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/lockout"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

func TestStepUpTokenIsSingleUseAndBoundToItsSession(t *testing.T) {
	t.Parallel()
	a, _ := claimed(t)
	token, expires, err := a.StepUp(t.Context(), "192.0.2.1", "session-a", goodPassword)
	if err != nil {
		t.Fatalf("StepUp: %v", err)
	}
	if got := time.Until(expires); got <= 0 || got > account.StepUpLifetime {
		t.Fatalf("expires in %v, want within %v", got, account.StepUpLifetime)
	}
	tests := []struct {
		name      string
		sessionID string
		token     string
	}{
		{"empty token", "session-a", ""},
		{"empty session", "", token},
		{"unknown token", "session-a", "not-a-token"},
	}
	for _, tc := range tests {
		if err = a.RedeemStepUp(tc.sessionID, tc.token); !errors.Is(err, account.ErrStepUpRequired) {
			t.Errorf("%s: got %v, want ErrStepUpRequired", tc.name, err)
		}
	}
	if err = a.RedeemStepUp("session-a", token); err != nil {
		t.Fatalf("first redemption: %v", err)
	}
	if err = a.RedeemStepUp("session-a", token); !errors.Is(err, account.ErrStepUpRequired) {
		t.Fatalf("second redemption: got %v, want ErrStepUpRequired", err)
	}
}

func TestStepUpTokenForAnotherSessionIsSpentAndRefused(t *testing.T) {
	t.Parallel()
	a, _ := claimed(t)
	token, _, err := a.StepUp(t.Context(), "192.0.2.1", "session-a", goodPassword)
	if err != nil {
		t.Fatalf("StepUp: %v", err)
	}
	if err = a.RedeemStepUp("session-b", token); !errors.Is(err, account.ErrStepUpRequired) {
		t.Fatalf("other session: got %v, want ErrStepUpRequired", err)
	}
	if err = a.RedeemStepUp("session-a", token); !errors.Is(err, account.ErrStepUpRequired) {
		t.Fatalf("a token tried by another session must be spent: got %v", err)
	}
}

func TestStepUpTokenExpires(t *testing.T) {
	t.Parallel()
	a, _ := claimed(t)
	now := time.Now()
	a.SetClock(func() time.Time { return now })
	token, _, err := a.StepUp(t.Context(), "192.0.2.1", "session-a", goodPassword)
	if err != nil {
		t.Fatalf("StepUp: %v", err)
	}
	now = now.Add(account.StepUpLifetime)
	if err = a.RedeemStepUp("session-a", token); !errors.Is(err, account.ErrStepUpRequired) {
		t.Fatalf("expired token: got %v, want ErrStepUpRequired", err)
	}
}

func TestStepUpWrongPasswordCountsTowardTheLock(t *testing.T) {
	t.Parallel()
	a, _ := claimed(t)
	for range account.MaxFailedLogins {
		if _, _, err := a.StepUp(t.Context(), "192.0.2.1", "session-a", otherPassword); !errors.Is(
			err, lockout.ErrInvalidCredentials) && !errors.Is(err, lockout.ErrLocked) {
			t.Fatalf("wrong password: got %v", err)
		}
	}
	if _, _, err := a.StepUp(t.Context(), "192.0.2.1", "session-a", goodPassword); !errors.Is(err, lockout.ErrLocked) {
		t.Fatalf("after %d failures: got %v, want ErrLocked", account.MaxFailedLogins, err)
	}
}
