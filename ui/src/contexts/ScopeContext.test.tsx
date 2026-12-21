/**
 * ScopeContext tests — pin the canWrite/isAdmin matrix and the
 * fail-closed loading/error state so the #762 UI gate can't silently
 * regress. Also exercise the wrapper components in their viewer +
 * operator paths.
 */

import { act, render, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { RequireScope } from '../components/ui/RequireScope';
import { type Scope, ScopeProvider, useScope } from './ScopeContext';

const mockGet = vi.fn<(path: string) => Promise<unknown>>();
vi.mock('../api/requestCore', () => ({
  deduplicatedGet: (path: string): Promise<unknown> => mockGet(path),
}));

const wrapper = ({ children }: { children: React.ReactNode }): React.ReactElement => (
  <ScopeProvider>{children}</ScopeProvider>
);

const respond = (scope: Scope): { scope: Scope } => ({ scope });

describe('ScopeContext / useScope', () => {
  beforeEach(() => {
    mockGet.mockReset();
  });

  it('fetches /api/v1/auth/scope on mount and exposes scope + helpers', async () => {
    mockGet.mockResolvedValueOnce(respond('read-write'));
    const { result } = renderHook(() => useScope(), { wrapper });
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(mockGet).toHaveBeenCalledWith('/api/v1/auth/scope');
    expect(result.current.scope).toBe('read-write');
    expect(result.current.canWrite).toBe(true);
    expect(result.current.isAdmin).toBe(false);
  });

  it('read-only token cannot write and is not admin', async () => {
    mockGet.mockResolvedValueOnce(respond('read-only'));
    const { result } = renderHook(() => useScope(), { wrapper });
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.canWrite).toBe(false);
    expect(result.current.isAdmin).toBe(false);
  });

  it('admin token can write and is admin', async () => {
    mockGet.mockResolvedValueOnce(respond('admin'));
    const { result } = renderHook(() => useScope(), { wrapper });
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.canWrite).toBe(true);
    expect(result.current.isAdmin).toBe(true);
  });

  it('a browser session is signed in; the CLI credential and a token are not', async () => {
    mockGet.mockResolvedValueOnce({ scope: 'admin', username: 'admin', browser: true });
    const session = renderHook(() => useScope(), { wrapper });
    await waitFor(() => expect(session.result.current.loading).toBe(false));
    expect(session.result.current.signedIn).toBe(true);

    mockGet.mockResolvedValueOnce({ scope: 'admin', username: 'admin', browser: false });
    const token = renderHook(() => useScope(), { wrapper });
    await waitFor(() => expect(token.result.current.loading).toBe(false));
    expect(token.result.current.signedIn).toBe(false);
  });

  it('fails closed on fetch error: canWrite=false, error surfaced', async () => {
    mockGet.mockRejectedValueOnce(new Error('boom'));
    const { result } = renderHook(() => useScope(), { wrapper });
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.scope).toBeNull();
    expect(result.current.canWrite).toBe(false);
    expect(result.current.isAdmin).toBe(false);
    expect(result.current.error).toBe('boom');
  });

  it('refresh() re-fetches /auth/scope and updates state', async () => {
    mockGet.mockResolvedValueOnce(respond('read-only'));
    const { result } = renderHook(() => useScope(), { wrapper });
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.canWrite).toBe(false);

    mockGet.mockResolvedValueOnce(respond('admin'));
    act(() => {
      void result.current.refresh();
    });
    await waitFor(() => expect(result.current.isAdmin).toBe(true));
  });

  it('throws when used outside <ScopeProvider>', () => {
    const orig = console.error;
    console.error = (): void => {};
    try {
      expect(() => renderHook(() => useScope())).toThrow(/inside <ScopeProvider>/);
    } finally {
      console.error = orig;
    }
  });
});

describe('<RequireScope>', () => {
  beforeEach(() => {
    mockGet.mockReset();
  });

  it('renders children when scope meets minimum', async () => {
    mockGet.mockResolvedValueOnce(respond('admin'));
    const { findByText } = render(
      <ScopeProvider>
        <RequireScope min="admin" fallback={<span>nope</span>}>
          <span>admin-only</span>
        </RequireScope>
      </ScopeProvider>,
    );
    await findByText('admin-only');
  });

  it('renders fallback when scope is below minimum', async () => {
    mockGet.mockResolvedValueOnce(respond('read-write'));
    const { findByText } = render(
      <ScopeProvider>
        <RequireScope min="admin" fallback={<span>nope</span>}>
          <span>admin-only</span>
        </RequireScope>
      </ScopeProvider>,
    );
    await findByText('nope');
  });
});
