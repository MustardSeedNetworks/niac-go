import { type ComponentType, type LazyExoticComponent, lazy } from 'react';
import { warnOnce } from './diagnostics';

/**
 * A page's code could not be loaded. The usual cause is an upgrade: a tab
 * opened before it still names the previous build's chunks, which the daemon
 * no longer serves. Reloading loads the current build.
 */
export class PageLoadError extends Error {
  constructor(cause: unknown) {
    super('The page code could not be loaded', { cause });
    this.name = 'PageLoadError';
  }
}

const RELOAD_KEY = 'niac:page-load-reload';
/** A second load failure inside this window is not an upgrade a reload fixes. */
const RELOAD_WINDOW_MS = 30_000;

/**
 * True once the document has started to unload. A browser leaving the page
 * cancels the chunk loads still in flight (WebKit rejects them), and that
 * failure is the navigation, not a missing chunk: reloading then would cancel
 * the navigation the user asked for.
 */
let leaving = false;
if (typeof window !== 'undefined') {
  window.addEventListener('pagehide', () => {
    leaving = true;
  });
  window.addEventListener('beforeunload', () => {
    leaving = true;
  });
  window.addEventListener('pageshow', () => {
    leaving = false;
  });
}

/**
 * Records the reload about to happen and says whether to do it. Without
 * session storage there is no loop guard, so no automatic reload either.
 */
function claimReload(): boolean {
  try {
    const last = Number(sessionStorage.getItem(RELOAD_KEY));
    if (Date.now() - last < RELOAD_WINDOW_MS) return false;
    sessionStorage.setItem(RELOAD_KEY, String(Date.now()));
    return true;
  } catch (error) {
    warnOnce('page-load-reload', error);
    return false;
  }
}

/**
 * React.lazy for a page. A failed chunk load reloads the document once, which
 * picks up the current build; a failure that survives the reload rejects with
 * PageLoadError so the page boundary can say what happened. React.lazy caches
 * a rejection, so an in-place retry can never recover from one.
 */
export function lazyPage<T extends ComponentType>(load: () => Promise<T>): LazyExoticComponent<T> {
  return lazy(async () => {
    try {
      return { default: await load() };
    } catch (error) {
      if (leaving) return new Promise<never>(() => {});
      if (claimReload()) {
        window.location.reload();
        // Suspended until the reload replaces the document.
        return new Promise<never>(() => {});
      }
      throw new PageLoadError(error);
    }
  });
}
