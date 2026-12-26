import { CSRF_HEADER } from '@mustardseednetworks/auth-ui/session';
import { warnOnce } from '../utils/diagnostics';
import { pageFetch } from './pageFetch';
import { parseApiError } from './parseApiError';
import {
  AUTH_DISCONNECT_EVENT,
  buildUrl,
  fetchCSRFToken,
  LOGOUT_PATH,
  resetCSRFToken,
  resetSession,
  withSession,
} from './requestCore';

/**
 * The browser session's lifecycle beside the request core: who this tab is
 * signed in as, and signing out. The session itself is the daemon's HttpOnly
 * cookies; requestCore refreshes them when a request answers 401.
 */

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
  const response = await withSession(() =>
    pageFetch(buildUrl('/api/v1/auth/scope'), {
      headers: { Accept: 'application/json' },
      credentials: 'same-origin',
    }),
  );
  // A 200 is a session; an unreadable body does not undo that.
  if (response.ok) return (await response.json().catch(() => ({ scope: '' }))) as SessionInfo;
  if (response.status === 401) return null;
  throw parseApiError(await response.text(), response.status, response.statusText);
}

/** The detail of AUTH_DISCONNECT_EVENT: whether the server ended the session. */
export interface DisconnectDetail {
  confirmed: boolean;
}

async function postLogout(withCSRF: boolean): Promise<Response | null> {
  const headers = new Headers({ Accept: 'application/json' });
  try {
    if (withCSRF) headers.set(CSRF_HEADER, await fetchCSRFToken());
    return await pageFetch(buildUrl(LOGOUT_PATH), {
      method: 'POST',
      headers,
      credentials: 'same-origin',
    });
  } catch (error) {
    warnOnce(withCSRF ? 'logout-with-csrf' : 'logout-refresh-cookie', error);
    return null;
  }
}

/**
 * Operator-initiated sign out: ends the session on the server, then tells the
 * AuthGate how it went. A renewal in another tab replaces the session's CSRF
 * token, so a logout refused with 403 is sent once more with the current one.
 * Any 403 will do: a sign-out that is sent twice ends the session once. An expired access cookie cannot fetch a CSRF token, so the
 * session is refreshed first; failing that, the logout is sent with the refresh
 * cookie alone, which the server accepts without a CSRF token and uses to
 * revoke the session. Only when none of that reached the server is the sign-out
 * reported unconfirmed, so the gate can say so instead of pretending.
 */
export async function signOut(): Promise<boolean> {
  // Fetching the CSRF token refreshes an expired session first.
  let response = await postLogout(true);
  if (response?.status === 403) {
    resetCSRFToken();
    response = await postLogout(true);
  }
  if (!response?.ok) response = await postLogout(false);
  // A 401 means there is no session left to end.
  const confirmed = response?.ok === true || response?.status === 401;
  resetSession();
  if (typeof window !== 'undefined') {
    window.dispatchEvent(
      new CustomEvent<DisconnectDetail>(AUTH_DISCONNECT_EVENT, { detail: { confirmed } }),
    );
  }
  return confirmed;
}
