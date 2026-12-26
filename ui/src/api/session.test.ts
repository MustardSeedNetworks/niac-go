import { SessionUndecidedError } from '@mustardseednetworks/auth-ui/refresh';
import { waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mockFetch = vi.fn();
vi.stubGlobal('fetch', mockFetch);

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
const urlOf = (call: unknown[] | undefined) => String(call?.[0]);

describe('cookie session', () => {
  const authRequired = vi.fn();
  const disconnected = vi.fn();

  beforeEach(async () => {
    mockFetch.mockReset();
    authRequired.mockReset();
    disconnected.mockReset();
    window.addEventListener('niac:authentication-required', authRequired);
    window.addEventListener('niac:disconnect', disconnected);
    const { resetSession } = await import('./requestCore');
    resetSession();
    localStorage.clear();
    sessionStorage.clear();
  });

  afterEach(() => {
    window.removeEventListener('niac:authentication-required', authRequired);
    window.removeEventListener('niac:disconnect', disconnected);
  });

  it('sends no bearer and stores nothing: the session is the HttpOnly cookie', async () => {
    mockFetch.mockResolvedValueOnce(json({ scope: 'admin' }));
    const { request } = await import('./requestCore');
    await request('/api/v1/auth/scope');

    const [, init] = mockFetch.mock.calls[0] as [string, RequestInit];
    expect((init.headers as Headers).get('Authorization')).toBeNull();
    expect(init.credentials).toBe('same-origin');
    expect(localStorage.length).toBe(0);
    expect(sessionStorage.length).toBe(0);
  });

  it.each(['/api/v1/auth/scope', '/api/v1/config'])(
    'does not hand a read begun under the previous session to the next one (%s)',
    async (path) => {
      let finishFirst: ((response: Response) => void) | undefined;
      mockFetch
        .mockImplementationOnce(
          () =>
            new Promise<Response>((resolve) => {
              finishFirst = resolve;
            }),
        )
        .mockResolvedValueOnce(json({ actor: 'second' }));
      const { deduplicatedGet, resetSession } = await import('./requestCore');
      const first = deduplicatedGet(path);
      await waitFor(() => expect(mockFetch).toHaveBeenCalledTimes(1));
      resetSession();
      const second = deduplicatedGet(path);
      expect(second).not.toBe(first);
      await expect(second).resolves.toEqual({ actor: 'second' });
      finishFirst?.(json({ actor: 'first' }));
      await first;
    },
  );

  it('drops the cached CSRF token when the session changes', async () => {
    mockFetch
      .mockResolvedValueOnce(json({ token: 'old-csrf' }))
      .mockResolvedValueOnce(json({}))
      .mockResolvedValueOnce(json({ token: 'new-csrf' }))
      .mockResolvedValueOnce(json({}));
    const { request, resetSession } = await import('./requestCore');
    await request('/api/v1/alerts', { method: 'PUT' });
    resetSession();
    await request('/api/v1/alerts', { method: 'PUT' });

    expect(urlOf(mockFetch.mock.calls[2])).toContain('/api/v1/csrf-token');
    const headers = mockFetch.mock.calls[3]?.[1]?.headers as Headers;
    expect(headers.get('X-Csrf-Token')).toBe('new-csrf');
  });

  it('refreshes an expired access cookie once and retries the request', async () => {
    mockFetch
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      )
      .mockResolvedValueOnce(json({ scope: 'admin' }))
      .mockResolvedValueOnce(json({ devices: [] }));
    const { request } = await import('./requestCore');

    await expect(request('/api/v1/devices')).resolves.toEqual({ devices: [] });
    expect(urlOf(mockFetch.mock.calls[1])).toContain('/api/v1/auth/refresh');
    expect(mockFetch.mock.calls[1]?.[1]?.method).toBe('POST');
    expect(authRequired).not.toHaveBeenCalled();
  });

  it('signs the operator out when the refresh is refused too', async () => {
    mockFetch
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      )
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      )
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      ); // sent once more: another tab may have refreshed
    const { request } = await import('./requestCore');

    await expect(request('/api/v1/devices')).rejects.toThrow('The session has ended.');
    expect(mockFetch).toHaveBeenCalledTimes(3);
    expect(authRequired).toHaveBeenCalledOnce();
  });

  it('shares one refresh between concurrent 401s: a refresh token works once', async () => {
    let live = false;
    let finishRefresh: (() => void) | undefined;
    mockFetch.mockImplementation((url: string) => {
      if (url.includes('/api/v1/auth/refresh')) {
        return new Promise<Response>((resolve) => {
          finishRefresh = () => {
            live = true;
            resolve(json({}));
          };
        });
      }
      return Promise.resolve(live ? json({ ok: true }) : json({ code: 'unauthenticated' }, 401));
    });
    const { request } = await import('./requestCore');
    const both = Promise.all([request('/api/v1/devices'), request('/api/v1/alerts')]);
    await waitFor(() => expect(finishRefresh).toBeDefined());
    finishRefresh?.();

    await expect(both).resolves.toEqual([{ ok: true }, { ok: true }]);
    const refreshes = mockFetch.mock.calls.filter((c) => urlOf(c).includes('/auth/refresh'));
    expect(refreshes).toHaveLength(1);
    // Leaving the page must not lose the next refresh token (#3744).
    expect(refreshes[0]?.[1]).toMatchObject({ keepalive: true });
  });

  it('keeps the session another tab renewed when its own refresh is refused', async () => {
    mockFetch
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      )
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      )
      .mockResolvedValueOnce(json({ devices: [] }));
    const { request } = await import('./requestCore');

    await expect(request('/api/v1/devices')).resolves.toEqual({ devices: [] });
    expect(authRequired).not.toHaveBeenCalled();
  });

  it.each([
    ['limited', () => json({ code: 'rate_limited', message: 'Slow down.' }, 429)],
    ['failing', () => json({ code: 'unavailable', message: 'Starting up.' }, 503)],
    ['beaten by another tab', () => json({ code: 'conflict', message: 'Renewed.' }, 409)],
    ['unreachable', () => Promise.reject(new TypeError('offline'))],
  ])('keeps the operator signed in when the refresh is %s', async (_name, refresh) => {
    mockFetch.mockImplementation(async (url: string) =>
      url.includes('/auth/refresh') ? refresh() : json({ code: 'unauthenticated' }, 401),
    );
    const { request } = await import('./requestCore');
    const { fetchSession } = await import('./session');

    await expect(request('/api/v1/devices')).rejects.toThrow(SessionUndecidedError);
    await expect(request('/api/v1/alerts', { method: 'PUT' })).rejects.toThrow(
      SessionUndecidedError,
    );
    await expect(fetchSession()).rejects.toThrow(SessionUndecidedError);
    expect(authRequired).not.toHaveBeenCalled();
  });

  it('keeps the operator signed in when a request itself is answered 503', async () => {
    mockFetch.mockImplementation(async () =>
      json({ code: 'unavailable', message: 'The account could not be read.' }, 503),
    );
    const { request } = await import('./requestCore');
    const { fetchSession } = await import('./session');

    await expect(request('/api/v1/devices')).rejects.toMatchObject({ status: 503 });
    await expect(fetchSession()).rejects.toMatchObject({ status: 503 });
    expect(authRequired).not.toHaveBeenCalled();
    expect(mockFetch.mock.calls.filter(([url]) => url.includes('/auth/refresh'))).toEqual([]);
  });

  it('reports no session on first load without raising session expiry', async () => {
    mockFetch
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      )
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      )
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      );
    const { fetchSession } = await import('./session');

    await expect(fetchSession()).resolves.toBeNull();
    expect(authRequired).not.toHaveBeenCalled();
  });

  it('resumes a session whose access cookie expired', async () => {
    mockFetch
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      )
      .mockResolvedValueOnce(json({ scope: 'admin' }))
      .mockResolvedValueOnce(json({ scope: 'admin', username: 'admin' }));
    const { fetchSession } = await import('./session');

    await expect(fetchSession()).resolves.toEqual({
      scope: 'admin',
      username: 'admin',
    });
  });

  it('signs out on the server with the session CSRF token, then tells the gate', async () => {
    mockFetch
      .mockResolvedValueOnce(json({ token: 'csrf-1' }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    const { signOut } = await import('./session');
    await expect(signOut()).resolves.toBe(true);

    const [url, init] = mockFetch.mock.calls[1] as [string, RequestInit];
    expect(url).toContain('/api/v1/auth/logout');
    expect(init.method).toBe('POST');
    expect((init.headers as Headers).get('X-Csrf-Token')).toBe('csrf-1');
    expect(disconnected).toHaveBeenCalledOnce();
    expect((disconnected.mock.calls.at(0)?.at(0) as CustomEvent | undefined)?.detail).toEqual({
      confirmed: true,
    });
  });

  it('refreshes an expired session and retries the logout once', async () => {
    mockFetch
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      ) // CSRF token, access expired
      .mockResolvedValueOnce(json({ scope: 'admin' })) // refresh
      .mockResolvedValueOnce(json({ token: 'csrf-2' }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    const { signOut } = await import('./session');
    await expect(signOut()).resolves.toBe(true);

    expect(urlOf(mockFetch.mock.calls[1])).toContain('/api/v1/auth/refresh');
    const [url, init] = mockFetch.mock.calls[3] as [string, RequestInit];
    expect(url).toContain('/api/v1/auth/logout');
    expect((init.headers as Headers).get('X-Csrf-Token')).toBe('csrf-2');
    expect(authRequired).not.toHaveBeenCalled();
  });

  it('signs out with the current CSRF token after another tab renewed the session', async () => {
    mockFetch
      .mockResolvedValueOnce(json({ token: 'csrf-1' }))
      .mockResolvedValueOnce(
        json({ code: 'permission_denied', message: 'Invalid.', field: 'X-CSRF-Token' }, 403),
      )
      .mockResolvedValueOnce(json({ token: 'csrf-2' }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    const { signOut } = await import('./session');
    await expect(signOut()).resolves.toBe(true);

    const [url, init] = mockFetch.mock.calls[3] as [string, RequestInit];
    expect(url).toContain('/api/v1/auth/logout');
    expect((init.headers as Headers).get('X-Csrf-Token')).toBe('csrf-2');
  });

  it('falls back to the refresh cookie alone when the refresh is refused', async () => {
    mockFetch
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      ) // CSRF token
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      ) // refresh
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      ) // CSRF token again
      .mockResolvedValueOnce(new Response(null, { status: 204 })); // logout, no CSRF
    const { signOut } = await import('./session');
    await expect(signOut()).resolves.toBe(true);

    const [url, init] = mockFetch.mock.calls[3] as [string, RequestInit];
    expect(url).toContain('/api/v1/auth/logout');
    expect((init.headers as Headers).get('X-Csrf-Token')).toBeNull();
  });

  it('takes a 401 to the last logout as a session that is already over', async () => {
    mockFetch.mockImplementation(() =>
      Promise.resolve(json({ code: 'unauthenticated', message: 'Sign in.' }, 401)),
    );
    const { signOut } = await import('./session');
    await expect(signOut()).resolves.toBe(true);
  });

  it('reports an unconfirmed sign-out instead of pretending', async () => {
    mockFetch.mockRejectedValue(new TypeError('offline'));
    const { signOut } = await import('./session');
    await expect(signOut()).resolves.toBe(false);
    expect((disconnected.mock.calls.at(0)?.at(0) as CustomEvent | undefined)?.detail).toEqual({
      confirmed: false,
    });
  });

  it('refreshes one stale CSRF token when network retries are disabled', async () => {
    mockFetch
      .mockResolvedValueOnce(json({ token: 'stale-csrf' }))
      .mockResolvedValueOnce(json(csrfRefusal('stale token'), 403))
      .mockResolvedValueOnce(json({ token: 'fresh-csrf' }))
      .mockResolvedValueOnce(json({ saved: true }));
    const { request } = await import('./requestCore');
    await request('/api/v1/walk/import', { method: 'POST' }, { maxRetries: 0, baseDelay: 0 });

    expect(mockFetch).toHaveBeenCalledTimes(4);
    const retriedHeaders = mockFetch.mock.calls[3]?.[1]?.headers as Headers;
    expect(retriedHeaders.get('X-Csrf-Token')).toBe('fresh-csrf');
  });

  it('says the session changed, not "Invalid CSRF token", when a fresh token is refused too', async () => {
    mockFetch
      .mockResolvedValueOnce(json({ token: 'stale-csrf' }))
      .mockResolvedValueOnce(json(csrfRefusal('Invalid CSRF token'), 403))
      .mockResolvedValueOnce(json({ token: 'fresh-csrf' }))
      .mockResolvedValueOnce(json(csrfRefusal('Invalid CSRF token'), 403));
    const { request } = await import('./requestCore');

    const failure = request(
      '/api/v1/simulation',
      { method: 'POST' },
      { maxRetries: 0, baseDelay: 0 },
    );

    await expect(failure).rejects.toMatchObject({
      code: 'session_changed',
      message: expect.stringContaining('session changed'),
      hint: expect.stringContaining('Reload the page'),
    });
    expect(mockFetch).toHaveBeenCalledTimes(4);
  });

  it('does not retry a network failure when retries are disabled', async () => {
    mockFetch.mockRejectedValueOnce(new TypeError('offline'));
    const { request } = await import('./requestCore');

    await expect(
      request('/api/v1/walk/import', { method: 'POST' }, { maxRetries: 0, baseDelay: 0 }),
    ).rejects.toThrow('Unable to reach the server');
    expect(mockFetch).toHaveBeenCalledOnce();
  });

  it('preserves camelCase payloads for migrated API contracts', async () => {
    mockFetch.mockResolvedValueOnce(json({ saved: true }));
    const { requestJson } = await import('./requestCore');

    await requestJson('/api/v1/migrated', {
      walkName: 'captured/access.walk',
      capture: { authProtocol: 'sha256', timeoutSeconds: 20 },
    });

    const body = JSON.parse(String(mockFetch.mock.calls[0]?.[1]?.body)) as Record<string, unknown>;
    expect(body).toEqual({
      walkName: 'captured/access.walk',
      capture: { authProtocol: 'sha256', timeoutSeconds: 20 },
    });
  });

  it('raises the authentication event when CSRF retrieval is unauthorized', async () => {
    mockFetch.mockImplementation(
      async () => new Response('Unauthorized', { status: 401, statusText: 'Unauthorized' }),
    );
    const { request } = await import('./requestCore');

    await expect(request('/api/v1/alerts', { method: 'PUT' })).rejects.toThrow('Unauthorized');
    expect(authRequired).toHaveBeenCalledOnce();
  });
});

describe('refresh on the paths that do not go through request()', () => {
  beforeEach(async () => {
    mockFetch.mockReset();
    const { resetSession } = await import('./requestCore');
    resetSession();
  });

  it('refreshes before the first write when the CSRF token fetch answers 401', async () => {
    mockFetch
      .mockResolvedValueOnce(
        json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
      ) // CSRF token
      .mockResolvedValueOnce(json({ scope: 'admin' })) // refresh
      .mockResolvedValueOnce(json({ token: 'fresh' })) // CSRF token again
      .mockResolvedValueOnce(json({ saved: true }));
    const { request } = await import('./requestCore');

    await expect(request('/api/v1/alerts', { method: 'PUT' })).resolves.toEqual({ saved: true });
    expect(urlOf(mockFetch.mock.calls[1])).toContain('/api/v1/auth/refresh');
    const [, retried] = mockFetch.mock.calls[3] as [string, RequestInit];
    expect((retried.headers as Headers).get('X-Csrf-Token')).toBe('fresh');
  });

  it.each(['requestText', 'requestBlob'] as const)(
    '%s refreshes an expired session and retries once',
    async (name) => {
      mockFetch
        .mockResolvedValueOnce(
          json({ code: 'unauthenticated', message: 'The session has ended.', requestId: 'R' }, 401),
        )
        .mockResolvedValueOnce(json({ scope: 'admin' }))
        .mockResolvedValueOnce(new Response('digraph {}', { status: 200 }));
      const core = await import('./requestCore');

      const result = await core[name]('/api/v1/topology/export?format=dot');
      expect(typeof result === 'string' ? result : await result.text()).toBe('digraph {}');
      expect(urlOf(mockFetch.mock.calls[1])).toContain('/api/v1/auth/refresh');
    },
  );
});

function csrfRefusal(message: string) {
  return { code: 'permission_denied', message, field: 'X-CSRF-Token', requestId: 'R' };
}
