/**
 * Ends with the page. WebKit cancels the requests still in flight as a
 * navigation commits, before it fires pagehide, and logs each one as an
 * uncaught "Fetch API cannot load ... due to access control checks" error
 * whatever the caller does with the rejection. Aborting our own requests when
 * the navigation starts makes them end as ordinary aborts, which WebKit does
 * not log.
 *
 * beforeunload also fires for a navigation that never commits (the operator
 * presses Stop), so the signal is replaced afterwards; a page that really goes
 * away never runs the timer. The delay has to outlast the commit: requests
 * started in between would be cancelled and logged all the same. A page
 * restored from the back/forward cache gets a fresh signal after pagehide for
 * the same reason.
 */
const NAVIGATION_COMMIT_ALLOWANCE_MS = 5000;
let pageLifetime = new AbortController();
if (typeof window !== 'undefined') {
  window.addEventListener('beforeunload', () => {
    pageLifetime.abort();
    setTimeout(() => {
      pageLifetime = new AbortController();
    }, NAVIGATION_COMMIT_ALLOWANCE_MS);
  });
  window.addEventListener('pagehide', () => pageLifetime.abort());
  window.addEventListener('pageshow', (event) => {
    if (event.persisted) pageLifetime = new AbortController();
  });
}

/** fetch() whose request is also cancelled when the page goes away. */
export function pageFetch(input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> {
  const signal = init.signal
    ? AbortSignal.any([init.signal, pageLifetime.signal])
    : pageLifetime.signal;
  return fetch(input, { ...init, signal });
}
