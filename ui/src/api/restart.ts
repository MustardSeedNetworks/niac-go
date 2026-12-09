import { buildUrl } from './requestCore';
import { requestWithStepUp } from './stepUp';

/**
 * Restarting NIAC (Settings > Daemon). The daemon re-executes itself (inside
 * the service on Windows), which ends every session, so the app hands the
 * screen to AuthGate: it waits for the restarted daemon, then shows sign-in.
 */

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
 * answers (it is restarting). /__version is public, so this works with the
 * session already gone.
 */
export async function daemonStartedAt(signal: AbortSignal): Promise<string | null> {
  try {
    const response = await fetch(buildUrl('/__version'), { cache: 'no-store', signal });
    if (!response.ok) return null;
    const body = (await response.json()) as { startedAt?: string };
    return body.startedAt ?? null;
  } catch (err) {
    if (signal.aborted) throw err;
    return null;
  }
}
