import { warnOnce } from '../utils/diagnostics';
import { NetworkError, TimeoutError } from './errors';
import { pageFetch } from './pageFetch';
import { buildUrl, requestJson } from './requestCore';
import { NO_RETRY, stepUpHeaders } from './stepUp';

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

/**
 * Dispatched as the restart request leaves, and again (RESTART_ABANDONED_EVENT)
 * if it fails. The restarted daemon can refuse the app's other requests before
 * this browser has read the 202, and those refusals are the restart, not an
 * expired session.
 */
export const RESTART_PENDING_EVENT = 'niac:restart-pending';
export const RESTART_ABANDONED_EVENT = 'niac:restart-abandoned';

/** Ask NIAC to restart, confirmed with the administrator's password. */
export async function restartNiac(password: string): Promise<void> {
  window.dispatchEvent(new Event(RESTART_PENDING_EVENT));
  const restarting = (since: string) =>
    window.dispatchEvent(new CustomEvent<string>(RESTARTING_EVENT, { detail: since }));
  try {
    // Read before asking: if NIAC goes away before its 202 reaches this
    // browser, the restart is recognised by a different startedAt.
    const since = await daemonStartedAt(new AbortController().signal);
    if (since === null) throw new NetworkError();
    const headers = await stepUpHeaders(password);
    try {
      const accepted = await requestJson<RestartAccepted>(
        '/api/v1/service/restart',
        {},
        { method: 'POST', headers },
        NO_RETRY,
      );
      restarting(accepted.startedAt);
      return;
    } catch (err) {
      // The connection closing under an accepted, authorised request is what
      // a restart looks like from here; the wait tells the two apart.
      if (err instanceof NetworkError || err instanceof TimeoutError) {
        restarting(since);
        return;
      }
      // Any other failure may be the restart too: a request whose connection
      // closed under it can be resent to the new process, which refuses the
      // ended session, and a reply cut off mid-body does not parse. Only the
      // daemon that was asked can refuse the restart, so ask which one is up.
      if ((await daemonStartedAt(new AbortController().signal)) !== since) {
        restarting(since);
        return;
      }
      throw err;
    }
  } catch (err) {
    window.dispatchEvent(new Event(RESTART_ABANDONED_EVENT));
    throw err;
  }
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
    response = await pageFetch(buildUrl('/__version'), {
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
