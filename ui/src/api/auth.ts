import {
  isPasskeyRecoveryGrant,
  isRecoveryStatus,
  isSetupStatus,
  type PasskeyRecoveryCompleteRequest,
  type PasskeyRecoveryGrant,
  type RecoveryCompleteRequest,
  type RecoveryStatus,
  type SetupCompleteRequest,
  type SetupStatus,
} from '@mustardseednetworks/auth-ui/firstrun';
import type { PasswordSignIn } from '@mustardseednetworks/auth-ui/signin';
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
  const session = await call<SessionInfo & KeptTokens>('/api/v1/setup/complete', {
    method: 'POST',
    body: JSON.stringify(request),
    signal,
  });
  resetSession();
  return session;
}

/**
 * Sign in with a password. With an authenticator app enrolled the daemon
 * sets no session yet: it answers a one-time challenge for loginTotp.
 */
export async function login(
  username: string,
  password: string,
  signal?: AbortSignal,
): Promise<PasswordSignIn> {
  const body = await call<{ totpRequired?: unknown; challenge?: unknown }>('/api/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username, password }),
    signal,
  });
  if (body.totpRequired === true) {
    if (typeof body.challenge !== 'string') {
      throw new Error('NIAC asked for a code without a sign-in challenge.');
    }
    return { status: 'totp-required', challenge: body.challenge };
  }
  resetSession();
  return { status: 'signed-in' };
}

/** Finish a sign-in with the code for the challenge login returned. */
export async function loginTotp(challenge: string, code: string, signal?: AbortSignal) {
  await call<SessionInfo>('/api/v1/auth/login/totp', {
    method: 'POST',
    body: JSON.stringify({ challenge, code }),
    signal,
  });
  resetSession();
}

/** The API tokens that still work after setup or a recovery, which stop none of them. */
export interface KeptTokens {
  apiTokens: number;
  /** In the token file, where `niac token revoke` removes them; else the daemon was started with it. */
  apiTokensInFile: boolean;
}

export const completeRecovery = (request: RecoveryCompleteRequest) =>
  call<KeptTokens>('/api/v1/recovery/complete', {
    method: 'POST',
    body: JSON.stringify(request),
  });

/** GET /api/v1/auth/passkey: the origin passkeys work on, empty while they are off. */
export async function getPasskeyOrigin(signal?: AbortSignal): Promise<string> {
  const body = await call<{ origin?: unknown }>('/api/v1/auth/passkey', { signal });
  return typeof body.origin === 'string' ? body.origin : '';
}

/** Begin a username-free passkey sign-in. */
export const beginPasskeySignIn = (signal: AbortSignal) =>
  call<PublicKeyCredentialRequestOptionsJSON>('/api/v1/auth/passkey/login/begin', {
    method: 'POST',
    signal,
  });

/** Finish a passkey sign-in; the answer carries the session cookies. */
export async function finishPasskeySignIn(
  credential: AuthenticationResponseJSON,
  signal: AbortSignal,
): Promise<void> {
  await call<SessionInfo>('/api/v1/auth/passkey/login/finish', {
    method: 'POST',
    body: JSON.stringify(credential),
    signal,
  });
  resetSession();
}

/** Begin a password recovery: a username-free prompt whose proof opens no session. */
export const beginPasskeyRecovery = (signal: AbortSignal) =>
  call<PublicKeyCredentialRequestOptionsJSON>('/api/v1/recovery/passkey/begin', {
    method: 'POST',
    signal,
  });

/** Trade the passkey's proof for the grant to set a new password. */
export async function finishPasskeyRecovery(
  credential: AuthenticationResponseJSON,
  signal: AbortSignal,
): Promise<PasskeyRecoveryGrant> {
  const body = await call<unknown>('/api/v1/recovery/passkey/finish', {
    method: 'POST',
    body: JSON.stringify(credential),
    signal,
  });
  if (!isPasskeyRecoveryGrant(body)) {
    throw new Error('NIAC answered a passkey recovery with an unexpected body.');
  }
  return body;
}

/** Spend the grant on the new password. Every session ends, this browser's included. */
export async function completePasskeyRecovery(
  request: PasskeyRecoveryCompleteRequest,
  signal: AbortSignal,
): Promise<KeptTokens> {
  const kept = await call<KeptTokens>('/api/v1/recovery/passkey/complete', {
    method: 'POST',
    body: JSON.stringify(request),
    signal,
  });
  resetSession();
  return kept;
}
