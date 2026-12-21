import type { TotpEnrolment } from '@mustardseednetworks/auth-ui/setup';
import { request, requestJson, resetSession } from './requestCore';
import { NO_RETRY, stepUpHeaders } from './stepUp';

/**
 * The signed-in administrator's own security settings: the authenticator-app
 * second factor and the password. Adding or removing a factor first trades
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
