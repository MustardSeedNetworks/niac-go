import type { PasskeyEntry } from '@mustardseednetworks/auth-ui/account';
import type { TotpEnrolment } from '@mustardseednetworks/auth-ui/setup';
import { request, requestJson, resetSession } from './requestCore';
import { NO_RETRY, stepUpHeaders } from './stepUp';

/**
 * The signed-in administrator's own security settings: passkeys, the
 * authenticator-app second factor and the password. Adding or removing a factor first trades
 * the password for a step-up token (ADR 0010); none of these requests is
 * retried, because each is spent or counted by the daemon.
 */

function isEnrolment(value: unknown): value is TotpEnrolment {
  if (typeof value !== 'object' || value === null) return false;
  const v = value as Record<string, unknown>;
  return typeof v.secret === 'string' && typeof v.uri === 'string';
}

export async function totpEnabled(signal?: AbortSignal): Promise<boolean> {
  const body = await request<{ enabled?: unknown }>('/api/v1/auth/totp', { signal });
  return body.enabled === true;
}

export async function beginTotp(password: string, signal?: AbortSignal): Promise<TotpEnrolment> {
  const headers = await stepUpHeaders(password);
  const body = await requestJson<unknown>(
    '/api/v1/auth/totp/begin',
    {},
    { method: 'POST', headers, signal },
    NO_RETRY,
  );
  if (!isEnrolment(body)) throw new Error('NIAC answered the enrolment with an unexpected body.');
  return body;
}

export async function confirmTotp(code: string, signal?: AbortSignal): Promise<void> {
  await requestJson<void>(
    '/api/v1/auth/totp/confirm',
    { code },
    { method: 'POST', signal },
    NO_RETRY,
  );
}

export async function disableTotp(password: string, code: string, signal?: AbortSignal) {
  const headers = await stepUpHeaders(password);
  await requestJson<void>(
    '/api/v1/auth/totp/disable',
    { code },
    { method: 'POST', headers, signal },
    NO_RETRY,
  );
}

/**
 * Change the password. Every other session ends; this one is replaced by the
 * session the answer carries, so the CSRF token is fetched afresh.
 */
export async function changePassword(
  currentPassword: string,
  newPassword: string,
  signal?: AbortSignal,
): Promise<void> {
  await requestJson<void>(
    '/api/v1/auth/password',
    { currentPassword, newPassword },
    { method: 'POST', signal },
    NO_RETRY,
  );
  resetSession();
}

function isPasskeyEntry(value: unknown): value is PasskeyEntry {
  if (typeof value !== 'object' || value === null) return false;
  const v = value as Record<string, unknown>;
  return (
    typeof v.id === 'string' &&
    typeof v.name === 'string' &&
    typeof v.createdAt === 'string' &&
    (v.lastUsedAt === undefined || typeof v.lastUsedAt === 'string')
  );
}

export async function listPasskeys(signal?: AbortSignal): Promise<readonly PasskeyEntry[]> {
  const body = await request<unknown>('/api/v1/auth/passkeys', { signal });
  if (!Array.isArray(body) || !body.every(isPasskeyEntry)) {
    throw new Error('NIAC answered the passkey list with an unexpected body.');
  }
  return body;
}

/** Step up with the password and begin a passkey registration. */
export async function beginPasskey(
  password: string,
  signal?: AbortSignal,
): Promise<PublicKeyCredentialCreationOptionsJSON> {
  const headers = await stepUpHeaders(password);
  return requestJson<PublicKeyCredentialCreationOptionsJSON>(
    '/api/v1/auth/passkeys/begin',
    {},
    { method: 'POST', headers, signal },
    NO_RETRY,
  );
}

/** Save the verified registration as `name`. */
export async function finishPasskey(
  credential: RegistrationResponseJSON,
  name: string,
  signal?: AbortSignal,
): Promise<void> {
  await requestJson<unknown>(
    '/api/v1/auth/passkeys/finish',
    { name, credential },
    { method: 'POST', signal },
    NO_RETRY,
  );
}

export async function renamePasskey(id: string, name: string, signal?: AbortSignal) {
  await requestJson<void>(
    '/api/v1/auth/passkeys/rename',
    { id, name },
    { method: 'POST', signal },
    NO_RETRY,
  );
}

export async function removePasskey(id: string, password: string, signal?: AbortSignal) {
  const headers = await stepUpHeaders(password);
  await requestJson<void>(
    '/api/v1/auth/passkeys/remove',
    { id },
    { method: 'POST', headers, signal },
    NO_RETRY,
  );
}
