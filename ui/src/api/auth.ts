import {
  isRecoveryStatus,
  isSetupStatus,
  type RecoveryCompleteRequest,
  type RecoveryStatus,
  type SetupCompleteRequest,
  type SetupStatus,
} from '@mustardseednetworks/auth-ui/firstrun';
import { pageFetch } from './pageFetch';
import { parseApiError } from './parseApiError';
import { buildUrl, resetSession } from './requestCore';
import type { SessionInfo } from './session';

/**
 * The public account endpoints: first-run setup, sign-in and password
 * recovery. They run before there is a session, so they carry no CSRF token;
 * setup and recovery are proved by a one-time code read from the daemon's
 * host. Sign-in and setup answer with the session cookies.
 */

export type { RecoveryStatus, SetupStatus };

async function call<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await pageFetch(buildUrl(path), {
    ...init,
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    credentials: 'same-origin',
  });
  if (!response.ok) {
    throw parseApiError(await response.text(), response.status, response.statusText);
  }
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

/** A status body the shared first-run contract does not describe is a daemon fault. */
async function status<T>(
  path: string,
  valid: (value: unknown) => value is T,
  signal?: AbortSignal,
): Promise<T> {
  const body = await call<unknown>(path, { signal });
  if (!valid(body)) throw new Error(`NIAC answered ${path} with an unexpected body.`);
  return body;
}

export const getSetupStatus = (signal?: AbortSignal) =>
  status('/api/v1/setup/status', isSetupStatus, signal);

export const getRecoveryStatus = () => status('/api/v1/recovery/status', isRecoveryStatus);

export async function completeSetup(request: SetupCompleteRequest, signal?: AbortSignal) {
  const session = await call<SessionInfo>('/api/v1/setup/complete', {
    method: 'POST',
    body: JSON.stringify(request),
    signal,
  });
  resetSession();
  return session;
}

export async function login(username: string, password: string) {
  const session = await call<SessionInfo>('/api/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username, password }),
  });
  resetSession();
  return session;
}

export const completeRecovery = (request: RecoveryCompleteRequest) =>
  call<void>('/api/v1/recovery/complete', {
    method: 'POST',
    body: JSON.stringify(request),
  });
