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

export interface SetupStatus {
  needsSetup: boolean;
  setupCodeFile?: string;
  /** Prints the code on the host: sudo, sudo -u <account>, or administrator PowerShell. */
  setupCodeCommand?: string;
  expiresAt?: string;
  defaultUsername?: string;
}

export interface RecoveryStatus {
  active: boolean;
  tokenFile?: string;
  tokenCommand?: string;
  triggerFile?: string;
  triggerCommand?: string;
  expiresAt?: string;
}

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

export const getSetupStatus = () => call<SetupStatus>('/api/v1/setup/status');

export const getRecoveryStatus = () => call<RecoveryStatus>('/api/v1/recovery/status');

export async function completeSetup(code: string, username: string, password: string) {
  const session = await call<SessionInfo>('/api/v1/setup/complete', {
    method: 'POST',
    body: JSON.stringify({ code, username, password }),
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

export const completeRecovery = (token: string, password: string) =>
  call<void>('/api/v1/recovery/complete', {
    method: 'POST',
    body: JSON.stringify({ token, password }),
  });
