# ADR 0010: Password step-up for actions that change the host

**Status:** Amended (2026-12-09; 2026-12-21 by ADR 0013)

## Context

The owner wants every normal setup and use task done from the web UI by a
signed-in administrator, never `sudo niac …` in a terminal (2026-12-09). A
browser cannot raise OS privileges. On macOS and Windows the daemon already
runs as root or LocalSystem; on Linux it runs as the `niac` service account and
reaches root only through the narrow helper tracked in #3351.

So the daemon performs the privileged work, and NIAC has to decide who may ask
for it. Until now a live browser session was enough for every admin action. A
session cookie left in an unlocked browser, or stolen, would then be enough to
trust a root certificate on the host or put simulated traffic on a new network.

## Decision

Actions that change the host, rather than NIAC's own configuration, need a
**password step-up**:

1. The browser sends the administrator's password to
   `POST /api/v1/auth/step-up` (session, CSRF, auth rate limiter, admin
   scope). The check is roots' lockout guard, the same one sign-in uses,
   so wrong passwords count toward the same five-failure, fifteen-minute lock.
2. A correct password returns a random 256-bit token, held by the daemon only
   as its SHA-256, **bound to the calling session**, valid for **five
   minutes**, and **spent on first use**, matching or not.
3. The guarded request carries the token in `X-Niac-Step-Up`. A handler
   wrapper (`requireStepUp`) refuses a mutating request without a valid token
   with 403 `permission_denied`, field `X-Niac-Step-Up`. Safe methods pass.
   The UI asks for the password inside the action's own dialog, before it
   sends anything, trades it for a token and sends the action at once; neither
   request is retried. The field is cleared after every attempt and on cancel.
4. A wrong password is 403 with field `password`, **not 401**, so the client
   does not refresh or end a session that is still valid.
5. Who can use it:
   - **Browser session:** needs a step-up for every guarded request.
   - **Local CLI credential:** passes without one. Reading it already takes
     the daemon's account or root on the host, the proof `sudo` asks for.
   - **API token, any scope:** refused. It has no password to re-enter, and
     automation should not trust roots or approve interfaces unattended.
6. Every step-up is logged as `event=auth.step_up` and every refusal as
   `event=auth.forbidden`; the password is never logged. The guarded action
   logs its own event.

**Guarded today:** interface approval (`POST /api/v1/attachment-policies`),
changing an approval's mode (`PUT /api/v1/attachment-policies`), removing an
approval (`DELETE /api/v1/attachment-policies`) and restarting NIAC
(`POST /api/v1/service/restart`). Adding or removing the authenticator
app (`POST /api/v1/auth/totp/begin`, `POST /api/v1/auth/totp/disable`) is
guarded too, though it changes the account rather than the host: a stolen
session must not be able to swap the second factor (ADR 0013). Each later host action is added to this list
when it lands. Trusting the certificate needs no step-up: it is a download of the
public certificate that the browser's own computer installs.
Ordinary configuration (devices, scenarios, simulation start and stop) is not
guarded: it changes NIAC, not the host.

The mechanism is roots' `pkg/stepup` (F-24, roots v0.44.0), which
seed, stem and trellis adopt too; `internal/api/account` binds it to the
account's password and login guard, and the list of guarded routes, the
`X-Niac-Step-Up` header and the copy stay in NIAC. A correct step-up password
does not clear the guard's failure count: a step-up is not a completed sign-in,
and clearing the shared count would let an administrator's step-ups forgive
someone else's concurrent wrong passwords or codes at sign-in.

## Consequences

- A stolen session cookie is no longer enough for a host action; the thief
  also needs the password.
- A thief holding a session can lock the administrator out for fifteen minutes
  by failing step-ups. That is the same exposure sign-in already has, and it is
  accepted: the lock expires, and recovery still works.
- Sessions live in memory, so a daemon restart ends every session and every
  outstanding step-up token. A restart action therefore signs the operator
  out, and its UI must say so.
- Automation that approved interfaces with an admin API token must use the CLI
  on the host or a person in the web UI instead.
