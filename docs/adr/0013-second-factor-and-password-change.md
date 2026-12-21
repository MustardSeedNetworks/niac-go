# ADR 0013: Authenticator second factor and password change

**Status:** Accepted (2026-12-21)

## Context

The owner ruled on 2026-12-21 that all four products get the shared roots
auth: TOTP, passkeys and passkey recovery, the same as Seed and Stem. Until now
NIAC had one factor: the administrator's password, set at first run and
reset only through file-trigger recovery. There was no way to change it from
the UI. This ADR covers the authenticator app and password change. Passkeys
follow in their own change, which amends this ADR.

## Decision

1. **The mechanism is roots'.** Codes are verified by `pkg/totp` (six digits,
   30 s steps, one step of skew, each step accepted once per account). The
   sign-in challenge comes from `pkg/session` second-factor tokens, and the
   password change from `pkg/passwordchange`. The guard is the `pkg/lockout`
   guard that sign-in and step-up already share. NIAC keeps only the routes,
   the copy and the wiring in `internal/api/account`.
2. **Sign-in.** When a code is due, a correct password answers 200
   `{totpRequired, challenge, expiresAt}` and sets no cookies. It does not
   reset the guard. `POST /api/v1/auth/login/totp` redeems the challenge once:
   **one password buys one guess**, so a wrong code spends the challenge and
   the operator enters the password again. A wrong code is 401 with field
   `code`, and a spent or expired challenge is 401 with no field. A wrong code
   counts toward the same five-failure lock as a wrong password. A completed
   sign-in resets the guard. Both routes are behind `limitAuth`.
3. **Settings** (`GET /api/v1/auth/totp`, `POST …/totp/begin`,
   `…/totp/confirm`, `…/totp/disable`, `POST /api/v1/auth/password`) need a
   signed-in **browser session**. An API token or the local CLI credential is
   refused with a scope refusal: neither has a password to re-prove or a
   screen to show a secret on.
   - Beginning and removing the factor need a password step-up (ADR 0010).
     Removing it also needs a current code.
   - Confirming needs neither, because the enrolment is bound to the session
     that began it, and another session cannot confirm it.
   - A wrong code in settings is 403 with field `code`, not 401, so the
     client keeps its session.
4. **Password change** proves the current password (a wrong one is 403 with
   field `password` and counts toward the lock) and applies the shared
   password policy (400, field `newPassword`). It ends every other session,
   the local CLI credential included, and answers with a new session for the
   caller.
5. The UI is auth-ui's `SignIn` (with its code step) and `AccountSecurity`
   in Settings → Account, plus the setup wizard's Secure step.

## Consequences

- A stolen password alone no longer signs in once the factor is on.
- Losing the authenticator means file-trigger recovery, which clears the
  factor (unchanged since design B).
- A thief with the password can still lock the administrator out for fifteen
  minutes, the exposure ADR 0010 already accepts.
- Factor enrolment, removal and password change are not yet logged as their
  own events. They wait on roots authlog events (F-100) and are wired when
  that release lands.
