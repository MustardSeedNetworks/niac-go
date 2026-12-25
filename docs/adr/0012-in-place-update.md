# ADR 0012: In-place update waits for the simulation to stop

**Status:** Accepted (2026-12-15)

## Context

Plan row U1 (owner decision 2026-12-14) gives NIAC the fleet's in-place update
on roots `pkg/update` (roots ADR 0009): opt-in at install time and
in Settings, default off, and with both settings off NIAC makes no update
request. Installing restarts the service, and a restart ends every running
simulation. Seed and Stem name a "run" (a test or a capture) that an update
must not interrupt. NIAC needs the same decision for its own runs.

## Decision

1. **A running simulation is the run.** Starting one takes roots' run
   lock (`update.RunGuard` in the data directory); stopping it releases the
   lock. A simulation cannot start while an update holds it, and the API says
   an update is installing.
2. **An update never stops a simulation.** `niac update --scheduled` checks
   the lock before it takes the request. With a simulation running it logs
   `event=update.skipped reason=run_active`, records the attempt in
   `update-status.json`, and leaves the request in place. A manual
   `niac update` refuses and tells the operator to stop the simulation.
3. **The install happens once the simulation is stopped.** When the operator
   stops the last simulation, the daemon rewrites a waiting request, which
   fires the trigger (systemd `niac-update.path`, launchd `WatchPaths`). A
   daemon shutdown does not: its simulations come back after the restart.
   Windows has no file watch, so the service starts the `NiAC Update` task
   itself after writing the request, here and on Install.
4. **The UI says so.** `GET /api/v1/update` reports `runActive`, and the
   notice tells the operator the update installs once the simulation is
   stopped.
5. **Install needs a password step-up** (ADR 0010). It changes the host
   rather than NIAC's configuration, so it takes the same step-up as
   restarting NIAC and trusting its certificate, and an API token cannot ask
   for it. Seed's Install takes admin scope and CSRF only; NIAC adds the
   step-up by its own ADR.

The request names no version and no source. The root updater installs only a
release newer than the running one, from the source saved in `update.json`,
after verifying its signature and provenance (roots ADR 0009).

## Consequences

- Going back to the previous version restores the data directory, except for the
  entries `updatepolicy.keepOnRollback` names: the log, the administrator's
  sign-in and the approved interfaces. The API token file has a step of its own.
  After a failed update about a minute of changes is at stake. An administrator
  can also ask for it (`POST /api/v1/update/rollback`, with the same step-up as
  Install), and then it can be days: whatever says who may do what has to be on
  that list, or carried over. The previous release must be able to read what
  stays.
- Roll back is refused while a simulation runs, where Install waits: a rollback
  that waited would discard what was saved in the meantime. One that a simulation
  overtakes is dropped, and Settings says so.
- Run history and captures go back too. They are in the data directory, and the
  previous release may not read what a newer one wrote.
- A lab that runs a simulation around the clock never updates unattended. That
  is the intent: the operator chooses when the simulation stops.
- Run records and captures do not record the NIAC version that produced them
  (`storage.RunRecord` has no version field), so after an update a result
  cannot be traced to the version that made it. Not addressed here.
- An installed `niac-content` package follows to the same release. A content
  failure is reported and never undoes the `niac` update (#3552).
