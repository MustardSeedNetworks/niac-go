import { ApiError, type ApiErrorDetail, NetworkError, TimeoutError } from './errors';

/**
 * Core HTTP request infrastructure for the API client. Everything that
 * is shared by every endpoint lives here:
 *
 *   - case conversion (toCamelCase in; nothing converts on the way out)
 *   - CSRF header injection (the session itself is an HttpOnly cookie)
 *   - one session refresh and retry when a request answers 401
 *   - timeout + signal forwarding
 *   - retry-with-backoff for transient 5xx (not 503) and network errors
 *   - in-flight GET deduplication
 *
 * Endpoint wrappers live in endpoints.ts and import request / requestJson
 * / deduplicatedGet from here.
 */

const API_BASE = import.meta.env.VITE_API_BASE ?? '';
export const AUTH_FAILURE_EVENT = 'niac:authentication-required';
export const AUTH_DISCONNECT_EVENT = 'niac:disconnect';
const REFRESH_PATH = '/api/v1/auth/refresh';
const LOGOUT_PATH = '/api/v1/auth/logout';

let authenticationGeneration = 0;
let readGeneration = 0;

export function invalidatePendingReads() {
  readGeneration += 1;
}

const isPlainObject = (value: unknown): value is Record<string, unknown> =>
  value !== null &&
  typeof value === 'object' &&
  !Array.isArray(value) &&
  !(value instanceof Date) &&
  !(value instanceof File) &&
  !(value instanceof Blob) &&
  !(value instanceof FormData);

const toCamelKey = (key: string) =>
  key.replace(/_([a-z0-9])/g, (_, char: string) => char.toUpperCase());

export const toCamelCase = <T>(value: T): T => {
  if (Array.isArray(value)) {
    return value.map((item) => toCamelCase(item)) as T;
  }
  if (isPlainObject(value)) {
    const result: Record<string, unknown> = {};
    for (const [key, entry] of Object.entries(value)) {
      const camelKey = key.includes('_') ? toCamelKey(key) : key;
      result[camelKey] = toCamelCase(entry);
    }
    return result as T;
  }
  return value;
};

export function buildUrl(path: string) {
  if (path.startsWith('http')) {
    return path;
  }
  if (path.startsWith('/')) {
    return `${API_BASE}${path}`;
  }
  return `${API_BASE}/${path}`;
}

const REQUEST_TIMEOUT_MS = 30_000;
const MAX_RETRIES = 3;
const BASE_DELAY_MS = 1_000;
const CSRF_TOKEN_PATH = '/api/v1/csrf-token';

let csrfTokenPromise: Promise<string> | null = null;
let refreshPromise: Promise<boolean> | null = null;

/**
 * The signed-in identity changed (sign in, sign out, a rejected session): a
 * cached CSRF token belongs to the old session and an in-flight read must not
 * be handed to the new one.
 */
export function resetSession() {
  authenticationGeneration += 1;
  csrfTokenPromise = null;
}

/**
 * Redeems the refresh cookie once for new session cookies. Concurrent callers
 * share one attempt: a refresh token works once, and replaying a rotated one
 * ends the session on the server.
 */
export function refreshSession(): Promise<boolean> {
  if (refreshPromise) return refreshPromise;
  refreshPromise = (async () => {
    try {
      const response = await fetch(buildUrl(REFRESH_PATH), {
        method: 'POST',
        headers: { Accept: 'application/json' },
        credentials: 'same-origin',
      });
      // The CSRF token is keyed to the access token the refresh replaced.
      csrfTokenPromise = null;
      return response.ok;
    } catch {
      return false;
    } finally {
      refreshPromise = null;
    }
  })();
  return refreshPromise;
}

/** The detail of AUTH_DISCONNECT_EVENT: whether the server ended the session. */
export interface DisconnectDetail {
  confirmed: boolean;
}

async function postLogout(withCSRF: boolean): Promise<Response | null> {
  const headers = new Headers({ Accept: 'application/json' });
  try {
    if (withCSRF) headers.set('X-Csrf-Token', await fetchCSRFToken());
    return await fetch(buildUrl(LOGOUT_PATH), {
      method: 'POST',
      headers,
      credentials: 'same-origin',
    });
  } catch {
    return null;
  }
}

/**
 * Operator-initiated sign out: ends the session on the server, then tells the
 * AuthGate to return to the sign-in screen. An expired access cookie cannot
 * fetch a CSRF token, so the session is refreshed and the logout retried;
 * failing that, the logout is sent with the refresh cookie alone, which the
 * server accepts without a CSRF token and uses to revoke the session. Only
 * when none of that reached the server is the sign-out reported unconfirmed,
 * so the gate can say so instead of pretending.
 */
export async function signOut(): Promise<boolean> {
  // Fetching the CSRF token refreshes an expired session first.
  let response = await postLogout(true);
  if (!response?.ok) response = await postLogout(false);
  const confirmed = response?.ok === true;
  resetSession();
  if (typeof window !== 'undefined') {
    window.dispatchEvent(
      new CustomEvent<DisconnectDetail>(AUTH_DISCONNECT_EVENT, { detail: { confirmed } }),
    );
  }
  return confirmed;
}

export function notifyAuthenticationRequired() {
  if (typeof window !== 'undefined') {
    window.dispatchEvent(new Event(AUTH_FAILURE_EVENT));
  }
}

export function notifyIfAuthenticationFailed(status: number) {
  if (status === 401) {
    notifyAuthenticationRequired();
  }
}

export interface RetryConfig {
  readonly maxRetries: number;
  readonly baseDelay: number;
}

const DEFAULT_RETRY: RetryConfig = { maxRetries: MAX_RETRIES, baseDelay: BASE_DELAY_MS };

function isStateChangingMethod(method: string | undefined) {
  const normalized = (method ?? 'GET').toUpperCase();
  return (
    normalized === 'POST' ||
    normalized === 'PUT' ||
    normalized === 'PATCH' ||
    normalized === 'DELETE'
  );
}

async function fetchCSRFToken() {
  if (csrfTokenPromise) return csrfTokenPromise;

  const pending = (async () => {
    const fetchToken = () =>
      fetch(buildUrl(CSRF_TOKEN_PATH), {
        headers: { Accept: 'application/json' },
        credentials: 'same-origin',
      });
    let response = await fetchToken();
    // The first write after the access cookie expired: refresh, then ask again
    // for a token bound to the new access token.
    if (response.status === 401 && (await refreshSession())) response = await fetchToken();
    if (!response.ok) {
      const text = await response.text();
      throw new ApiError(text || response.statusText, response.status);
    }

    const data = (await response.json()) as { token?: string };
    if (!data.token) {
      throw new ApiError('CSRF token response did not include a token', response.status);
    }

    return data.token;
  })();
  csrfTokenPromise = pending;

  try {
    return await pending;
  } catch (error) {
    csrfTokenPromise = null;
    throw error;
  }
}

/**
 * Force the next CSRF token use to refetch from the server. Called when a
 * state-changing request fails with csrf_token_invalid — typically because
 * the daemon was restarted and rotated its in-memory token, leaving the
 * client with a stale cached promise.
 */
function resetCSRFToken() {
  csrfTokenPromise = null;
}

export async function buildRequestHeaders(path: string, init: RequestInit) {
  const headers = new Headers(init.headers);
  headers.set('Accept', 'application/json');
  if (isStateChangingMethod(init.method) && path !== CSRF_TOKEN_PATH) {
    // One cached promise serves every caller, so the 401 notification belongs to
    // the operator-initiated consumer rather than to the fetch: a write that
    // joins a background report's in-flight token fetch must still sign the
    // operator out, and the background report itself must not.
    try {
      headers.set('X-Csrf-Token', await fetchCSRFToken());
    } catch (error) {
      if (error instanceof ApiError) {
        notifyIfAuthenticationFailed(error.status);
      }
      throw error;
    }
  }

  return headers;
}

/**
 * sendBackgroundReport posts telemetry the operator did not ask for -- today
 * the ErrorBoundary's crash reports. It carries the same session cookie and
 * CSRF header as request(), because /api/v1/client-errors is an authenticated,
 * CSRF-protected route, but it deliberately drops the two behaviours that
 * belong to an operator-initiated call: a 401 here must not log the operator
 * out (the report may outlive the session that produced it) -- which is why the
 * logout notification lives in buildRequestHeaders and not in fetchCSRFToken --
 * and a failed report is not worth a retry.
 */
export async function sendBackgroundReport(path: string, payload: unknown): Promise<void> {
  try {
    const headers = new Headers({
      Accept: 'application/json',
      'Content-Type': 'application/json',
    });
    headers.set('X-Csrf-Token', await fetchCSRFToken());

    await fetch(buildUrl(path), {
      method: 'POST',
      headers,
      credentials: 'same-origin',
      body: JSON.stringify(payload),
    });
  } catch {
    // Best effort: a crash report that cannot be delivered is dropped.
  }
}

export interface SessionInfo {
  scope: string;
  username?: string;
}

/**
 * fetchSession reports who this tab is signed in as, refreshing an expired
 * access cookie once, or null when there is no session. A missing session is
 * the ordinary first state of the page, so it does not raise the
 * authentication-required event the way a rejected request does.
 */
export async function fetchSession(): Promise<SessionInfo | null> {
  const path = '/api/v1/auth/scope';
  for (let attempt = 0; attempt < 2; attempt += 1) {
    const response = await fetch(buildUrl(path), {
      headers: { Accept: 'application/json' },
      credentials: 'same-origin',
    });
    // A 200 is a session; an unreadable body does not undo that.
    if (response.ok) return (await response.json().catch(() => ({ scope: '' }))) as SessionInfo;
    if (response.status !== 401) {
      throw parseApiError(await response.text(), response.status, response.statusText);
    }
    if (attempt === 0 && !(await refreshSession())) return null;
  }
  return null;
}

/** A 401 on these is the answer, not an expired session to refresh. */
function refreshable(path: string) {
  return path !== REFRESH_PATH && path !== LOGOUT_PATH && !path.startsWith('/api/v1/auth/login');
}

/**
 * fetchRefreshing sends one request with the shared headers and, when it
 * answers 401 because the access cookie expired, refreshes the session and
 * sends it once more. requestText and requestBlob go through it.
 */
async function fetchRefreshing(path: string, init: RequestInit, signal: AbortSignal) {
  const send = async () =>
    fetch(buildUrl(path), {
      ...init,
      headers: await buildRequestHeaders(path, init),
      credentials: 'same-origin',
      signal,
    });
  const response = await send();
  return (await refreshedAfter(response.status, path)) ? send() : response;
}

/** refreshedAfter refreshes the session for a 401 and reports whether it worked. */
async function refreshedAfter(status: number, path: string) {
  return status === 401 && refreshable(path) && (await refreshSession());
}

function isStaleCSRFRejection(status: number, method: string | undefined, text: string) {
  return status === 403 && isStateChangingMethod(method) && /csrf_token_invalid/i.test(text);
}

/**
 * Server error payloads are JSON like `{error: "config_read_failed",
 * message: "Failed to read configuration", ...}`. Surface the message
 * field as the throwable's .message so callers don't end up rendering
 * the raw JSON blob; copy the error field into ApiError.code so feature
 * pages can branch on the failure kind.
 */
export function parseApiError(text: string, status: number, fallback = ''): ApiError {
  if (text) {
    try {
      const parsed = JSON.parse(text) as {
        error?: string;
        message?: string;
        details?: ApiErrorDetail[];
      };
      const message = parsed.message || fallback || text;
      const code = parsed.error || 'API_ERROR';
      return new ApiError(message, status, code, parsed.details ?? []);
    } catch {
      // Body wasn't JSON — fall through to raw text.
    }
  }
  return new ApiError(text || fallback || 'Request failed', status);
}

// FIX #175: Check if an error is retryable (network errors thrown by fetch()).
// fetch() only ever rejects with a TypeError (network failure) or an
// AbortError; it never rejects with a Response — 5xx responses resolve
// normally and are handled via isRetryableStatus() on response.status below.
function isRetryableError(error: unknown): boolean {
  return error instanceof TypeError;
}

// FIX #175: Check if a response status is retryable. A 503 is excluded: the
// daemon uses it only to say it is not in the state the route needs (no
// scenario running, library unavailable), which a retry cannot change.
function isRetryableStatus(status: number): boolean {
  return status >= 500 && status !== 503;
}

// FIX #179: Accept optional signal parameter to allow caller-provided AbortController.
export async function request<T>(
  path: string,
  init: RequestInit = {},
  retry: RetryConfig = DEFAULT_RETRY,
  timeoutMs = REQUEST_TIMEOUT_MS,
) {
  const externalSignal = init.signal;
  let networkRetries = 0;
  let csrfRetries = 0;
  let refreshed = false;
  let retryDelay = 0;

  while (true) {
    if (retryDelay > 0) {
      await new Promise((resolve) => setTimeout(resolve, retryDelay));
      retryDelay = 0;
    }

    // Don't retry if the caller's signal was already aborted
    if (externalSignal?.aborted) {
      throw new DOMException('Request aborted', 'AbortError');
    }

    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), timeoutMs);

    // If caller provides a signal, abort our controller when it fires
    const onExternalAbort = () => controller.abort();
    externalSignal?.addEventListener('abort', onExternalAbort);

    try {
      const headers = await buildRequestHeaders(path, init);

      const response = await fetch(buildUrl(path), {
        ...init,
        headers,
        credentials: 'same-origin',
        signal: controller.signal,
      });

      clearTimeout(timeout);

      if (!response.ok) {
        // FIX #175: Retry on transient 5xx, don't retry on 4xx
        if (isRetryableStatus(response.status) && networkRetries < retry.maxRetries) {
          retryDelay = retry.baseDelay * 2 ** networkRetries;
          networkRetries += 1;
          continue;
        }
        if (!refreshed && (await refreshedAfter(response.status, path))) {
          refreshed = true;
          continue;
        }
        const text = await response.text();
        notifyIfAuthenticationFailed(response.status);
        // If the server rejected a stale CSRF token (typically because the
        // daemon was restarted and rotated its in-memory secret), drop the
        // cached token and retry once. Without this the SPA would keep
        // sending the stale token on every state-changing request until a
        // full reload.
        if (csrfRetries === 0 && isStaleCSRFRejection(response.status, init.method, text)) {
          resetCSRFToken();
          csrfRetries += 1;
          continue;
        }
        throw parseApiError(text, response.status, response.statusText);
      }

      // A committed write must not reuse a read that began before it.
      if (isStateChangingMethod(init.method)) invalidatePendingReads();

      // 204 No Content (e.g. DELETE /api/v1/library/networks/{name}) has no
      // body — calling response.json() on it throws a SyntaxError.
      if (response.status === 204) {
        return undefined as T;
      }

      const data = (await response.json()) as T;
      return toCamelCase(data);
    } catch (err) {
      clearTimeout(timeout);

      // Never retry aborts from caller's signal
      if (externalSignal?.aborted) {
        throw new DOMException('Request aborted', 'AbortError');
      }

      if (err instanceof DOMException && err.name === 'AbortError') {
        throw new TimeoutError();
      }

      // FIX #175: Retry network errors
      if (isRetryableError(err) && networkRetries < retry.maxRetries) {
        retryDelay = retry.baseDelay * 2 ** networkRetries;
        networkRetries += 1;
        continue;
      }

      if (err instanceof TypeError) {
        throw new NetworkError();
      }
      throw err;
    } finally {
      clearTimeout(timeout);
      externalSignal?.removeEventListener('abort', onExternalAbort);
    }
  }
}

/**
 * requestJson is the JSON-bodied cousin of request(). The payload is sent
 * exactly as given: per ADR-0007 the API speaks camelCase in both directions
 * with no exceptions, so there is nothing to convert on the way out.
 *
 * This used to snake_case the body, which was correct while the server still
 * had snake_case request tags. Those are gone, and the transform silently
 * broke every payload with a multi-word key — device create/clone,
 * error injection, PCAP replay, alert saving (D11). Responses are still
 * camel-cased on the way in by request(), for endpoints that predate the ADR.
 */
export const requestJson = <T>(
  path: string,
  payload: unknown,
  init: RequestInit = {},
  retry: RetryConfig = DEFAULT_RETRY,
  timeoutMs = REQUEST_TIMEOUT_MS,
) =>
  request<T>(
    path,
    {
      ...init,
      headers: { 'Content-Type': 'application/json', ...(init.headers ?? {}) },
      body: JSON.stringify(payload),
    },
    retry,
    timeoutMs,
  );

// requestJsonCamelCase is retained as an alias so the many call sites migrated
// during the ADR-0007 rollout keep working. It is now identical to requestJson;
// prefer requestJson for new code.
export const requestJsonCamelCase = <T>(
  path: string,
  payload: unknown,
  init: RequestInit = {},
  retry: RetryConfig = DEFAULT_RETRY,
  timeoutMs = REQUEST_TIMEOUT_MS,
) =>
  request<T>(
    path,
    {
      ...init,
      headers: { 'Content-Type': 'application/json', ...(init.headers ?? {}) },
      body: JSON.stringify(payload),
    },
    retry,
    timeoutMs,
  );

/**
 * requestText fetches a non-JSON body (e.g. the topology DOT/GraphML export)
 * through the same auth + URL machinery as request(), returning the raw text.
 * It shares buildRequestHeaders/buildUrl so auth stays identical, skips the
 * camel-case pass (the body isn't JSON), and keeps error handling aligned with
 * request(). Idempotent GET exports don't need the retry loop.
 */
export async function requestText(path: string, init: RequestInit = {}): Promise<string> {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);

  try {
    const response = await fetchRefreshing(path, init, controller.signal);

    if (!response.ok) {
      if (response.status === 401) {
        notifyAuthenticationRequired();
      }
      throw parseApiError(await response.text(), response.status, response.statusText);
    }

    return await response.text();
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') {
      throw new TimeoutError();
    }
    if (err instanceof TypeError) {
      throw new NetworkError();
    }
    throw err;
  } finally {
    clearTimeout(timeout);
  }
}

/**
 * requestBlob is requestText's binary twin, for endpoints that answer with a
 * file rather than JSON, through the same headers and error handling as
 * request(), so a rejected session signs the operator out here too.
 */
export async function requestBlob(path: string, init: RequestInit = {}): Promise<Blob> {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);

  try {
    const response = await fetchRefreshing(path, init, controller.signal);

    if (!response.ok) {
      if (response.status === 401) {
        notifyAuthenticationRequired();
      }
      throw parseApiError(await response.text(), response.status, response.statusText);
    }

    return await response.blob();
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') {
      throw new TimeoutError();
    }
    if (err instanceof TypeError) {
      throw new NetworkError();
    }
    throw err;
  } finally {
    clearTimeout(timeout);
  }
}

// Request deduplication for concurrent identical GET requests.
const inflightRequests = new Map<string, Promise<unknown>>();

/**
 * deduplicatedGet collapses concurrent GETs to the same path into a
 * single in-flight fetch. The promise is removed from the dedupe map
 * when it settles, so subsequent calls go through normally.
 */
export function deduplicatedGet<T>(path: string): Promise<T> {
  const key = `${authenticationGeneration}:${readGeneration}:${path}`;
  const existing = inflightRequests.get(key);
  if (existing) return existing as Promise<T>;

  const promise = request<T>(path).finally(() => {
    inflightRequests.delete(key);
  });
  inflightRequests.set(key, promise);
  return promise;
}
