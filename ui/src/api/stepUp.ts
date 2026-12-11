import { requestJson } from './requestCore';

/**
 * Password step-up (ADR 0010). An action that changes the host, not just
 * NIAC's configuration, needs the administrator's password once more: the
 * daemon trades it for a token bound to this session, good for one request
 * within five minutes. A wrong password is a 403 on the `password` field, so
 * the session is never refreshed or ended by a typo.
 */

export const STEP_UP_HEADER = 'X-Niac-Step-Up';

interface StepUpResponse {
  token: string;
  expiresAt: string;
}

/**
 * Neither request is retried: a retried password check counts as another
 * failure toward the lock, and a retried action would present a token the
 * first attempt already spent, hiding that attempt's real error.
 */
export const NO_RETRY = { maxRetries: 0, baseDelay: 0 };

/** Trade the password for the step-up header one guarded request carries. */
export async function stepUpHeaders(password: string): Promise<Record<string, string>> {
  const { token } = await requestJson<StepUpResponse>(
    '/api/v1/auth/step-up',
    { password },
    { method: 'POST' },
    NO_RETRY,
  );
  return { [STEP_UP_HEADER]: token };
}

/** Send one JSON request that needs a step-up, confirmed with password. */
export async function requestWithStepUp<T>(
  password: string,
  path: string,
  payload: unknown,
  init: RequestInit,
): Promise<T> {
  const headers = await stepUpHeaders(password);
  return requestJson<T>(
    path,
    payload,
    { ...init, headers: { ...(init.headers ?? {}), ...headers } },
    NO_RETRY,
  );
}
