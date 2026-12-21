/**
 * ScopeContext — the caller's scope and UI gating helpers.
 *
 * Fetches GET /api/v1/auth/scope once at app boot, caches the result,
 * and exposes it via `useScope()`. UI components use this to render
 * scope-aware controls so a read-only token doesn't see (and click)
 * write buttons that would 403 against #743's scope enforcement.
 *
 * niac's tiers (from internal/api/token_store.go):
 *   read-only  < read-write  < admin
 * The auth() middleware stashes the resolved scope on the request
 * context; handleAuthScope echoes it. A signed-in browser session is
 * the administrator, so the browser always sees "admin"; the narrower scopes
 * belong to API tokens.
 *
 * Fail-closed: on fetch error or while the initial request is in
 * flight, `canWrite` and `isAdmin` are false so write/admin controls
 * hide rather than flash visible.
 */

import {
  createContext,
  type ReactElement,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useState,
} from 'react';
import { useTranslation } from 'react-i18next';
import { deduplicatedGet } from '../api/requestCore';
import { type Action, can as canPerform, type Scope } from './permissions';

/** Allowed scope values, mirroring TokenScope.String() on the server. */
export type { Scope } from './permissions';

const SCOPE_RANK: Record<Scope, number> = {
  'read-only': 1,
  'read-write': 2,
  admin: 3,
};

interface AuthScopeResponse {
  scope: Scope;
  /** True for a browser session, false for the CLI credential or an API token. */
  browser?: boolean;
}

interface ScopeContextValue {
  can: (action: Action) => boolean;
  /** Latest /auth/scope fetch, or null while loading / on fetch error. */
  scope: Scope | null;
  /** True while the initial fetch is in flight. */
  loading: boolean;
  /** Last fetch error message, or null if none. */
  error: string | null;
  /** Force a re-fetch (e.g. after rotating tokens via niac CLI). */
  refresh: () => Promise<void>;
  /**
   * True iff the current token may perform state-changing operations
   * (read-write or admin). Fail-closed while loading / on error.
   */
  canWrite: boolean;
  /**
   * True iff the current token is admin-scoped. Use for admin-only UI
   * surfaces such as /api/v1/config/import (#743).
   */
  isAdmin: boolean;
  /**
   * True iff the caller is a signed-in browser session, the only caller the
   * account settings admit (not the CLI credential or an API token).
   */
  signedIn: boolean;
}

const ScopeContext = createContext<ScopeContextValue | null>(null);

interface ScopeProviderProps {
  children: ReactNode;
}

export function ScopeProvider({ children }: ScopeProviderProps): ReactElement {
  const [scope, setScope] = useState<Scope | null>(null);
  const [signedIn, setSignedIn] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const refresh = useCallback(async (): Promise<void> => {
    setLoading(true);
    setScope(null);
    setSignedIn(false);
    setError(null);
    try {
      const fresh = await deduplicatedGet<AuthScopeResponse>('/api/v1/auth/scope');
      setScope(fresh.scope);
      setSignedIn(fresh.browser === true);
    } catch (err) {
      setScope(null);
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const canWrite = scope !== null && SCOPE_RANK[scope] >= SCOPE_RANK['read-write'];
  const isAdmin = scope === 'admin';
  const can = useCallback((action: Action) => canPerform(scope, action), [scope]);

  return (
    <ScopeContext.Provider
      value={{ scope, loading, error, refresh, canWrite, isAdmin, signedIn, can }}
    >
      {children}
    </ScopeContext.Provider>
  );
}

export function useActionPermission(
  action?: Action,
): { disabled: false; title?: undefined } | { disabled: true; title: string } {
  const { t } = useTranslation('common');
  const context = useContext(ScopeContext);
  if (!action || context?.can(action)) return { disabled: false };
  return {
    disabled: true,
    title:
      !context || context.loading
        ? t('permissions.checking')
        : context.error
          ? t('permissions.unavailable')
          : t('permissions.denied'),
  };
}

/**
 * useScope returns the active token scope state. Throws if called
 * outside a `<ScopeProvider>` — that always indicates a wiring bug.
 */
export function useScope(): ScopeContextValue {
  const ctx = useContext(ScopeContext);
  if (!ctx) {
    throw new Error('useScope() must be called inside <ScopeProvider>');
  }
  return ctx;
}
