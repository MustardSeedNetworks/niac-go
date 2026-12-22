# ADR 0013: Authenticator second factor and password change

**Status:** Accepted (2026-12-21); amended the same day for passkeys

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
   in Settings → Account, plus the setup wizard's Secure step. Settings →
   Account is shown only to a browser session (`/api/v1/auth/scope` answers
   `browser`), since the routes refuse anything else.
6. **Passkeys (amendment).** `pkg/passkey` runs the ceremonies, the
   credential store keeps the passkeys, and `passkey.Store` keeps each
   ceremony server-side behind an HttpOnly, Secure, SameSite=Strict cookie
   scoped to its finish route.
   - **Origin.** A passkey is bound to one origin. NIAC has no config file,
     so it is the daemon flag `--public-origin` (or `NIAC_PUBLIC_ORIGIN`),
     checked at start-up with `passkey.New`. An origin passkeys cannot use
     (not HTTPS, an IP address, a path) stops the daemon. Unset, it is
     `https://localhost` on the bound port. `GET /api/v1/auth/passkey`
     names it, and a page served from any other origin offers no passkeys
     and says where they work.
   - **Enrolment** (`POST /api/v1/auth/passkeys/begin`, `…/finish`) needs a
     browser session and, to begin, a step-up; the ceremony is bound to the
     session that began it. Listing and renaming need the session; removing
     needs a step-up.
   - **Sign-in** (`POST /api/v1/auth/passkey/login/begin`, `…/finish`) is
     discoverable and public, behind `limitAuth`, and opens a session with no
     code step: a passkey with user verification is two factors. It never
     takes a slot from the password guard. A refused assertion is logged as
     `auth.forbidden` (reason `credentials`) and does not count toward the
     lock, since a passkey cannot be guessed; a verified one resets the
     guard, a lock included. The sign counter is saved before the session
     opens.
   - File-trigger recovery removes every passkey (unchanged) and now also
     drops ceremonies in progress.
7. **Passkey recovery (amendment).** "Forgot password" on the sign-in page
   resets the password with a passkey (`POST /api/v1/recovery/passkey/begin`,
   `…/finish`, `…/complete`, roots `pkg/recovery`).
   - The routes are public behind `limitAuth`, with no CSRF token, because the
     caller has no session. One it does carry is ignored. The new password is
     hashed under the login guard's caps.
   - `finish` opens no session. It answers a grant, held in memory for five
     minutes, that only the same browser can spend on one new password. The
     HttpOnly, Secure, SameSite=Strict cookie that proves the browser is
     scoped to these three routes.
   - `complete` ends every session and the local CLI credential, and keeps
     the passkeys and authenticator app: the operator has just proved one.
   - A password change, either recovery, or a restart voids outstanding
     grants. A grant also names the account epoch, so one being spent while
     the password changes is refused.
   - A refused proof or grant is logged as `auth.forbidden` and does not count
     toward the password lock; a completed recovery clears it.

## Consequences

- A stolen password alone no longer signs in once the factor is on.
- Losing the authenticator means file-trigger recovery, which clears the
  factor (unchanged since design B). It stays the fallback for an account
  with no passkey.
- A passkey alone can now replace the password, as it could already sign in
  alone.
- A thief with the password can still lock the administrator out for fifteen
  minutes, the exposure ADR 0010 already accepts.
- A password lockout does not stop a passkey sign-in, and a passkey sign-in
  ends the lockout.
- Operators who browse to NIAC by IP address, or by a name other than the
  public origin, see no passkeys until they use that address.
- Factor enrolment and removal are logged as `auth.factor.enrolled` and
  `auth.factor.removed` with `factor` `totp` or `passkey`; a password change
  as `auth.password_changed`; either recovery as `auth.recovery`
  (roots authlog, F-100).
