import { warnOnce } from '../utils/diagnostics';
import { buildUrl } from './requestCore';
import { requestWithStepUp } from './stepUp';

/**
 * Restarting NIAC (Settings > Daemon). The daemon re-executes itself (inside
 * the service on Windows), which ends every session, so the app hands the
 * screen to AuthGate: it waits for the restarted daemon, then shows sign-in.
 */

/** How long one /__version probe may take while NIAC restarts. */
const PROBE_TIMEOUT_MS = 2000;

/** Dispatched with the running daemon's startedAt once a restart is accepted. */
export const RESTARTING_EVENT = 'niac:restarting';

interface RestartAccepted {
  startedAt: string;
}

/** Ask NIAC to restart, confirmed with the administrator's password. */
export async function restartNiac(password: string): Promise<void> {
  const { startedAt } = await requestWithStepUp<RestartAccepted>(
    password,
    '/api/v1/service/restart',
    {},
    { method: 'POST' },
  );
  window.dispatchEvent(new CustomEvent<string>(RESTARTING_EVENT, { detail: startedAt }));
}

/**
 * The running daemon's startedAt from /__version, or null while nothing
 * answers: mid-restart a refused connection is the expected answer, not an
 * error to show. /__version is public, so this works with the session already
 * gone. An aborted wait also answers null; the caller checks its signal.
 */
export async function daemonStartedAt(signal: AbortSignal): Promise<string | null> {
  let response: Response;
  try {
    // Each probe gives up on its own: a connection to the process that just
    // went away must not hold the wait until the browser's own timeout.
    response = await fetch(buildUrl('/__version'), {
      cache: 'no-store',
      signal: AbortSignal.any([signal, AbortSignal.timeout(PROBE_TIMEOUT_MS)]),
    });
  } catch (err) {
    warnOnce('restart-poll', err);
    return null;
  }
  if (!response.ok) return null;
  const body = (await response.json()) as { startedAt?: string };
  return body.startedAt ?? null;
}
