import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { pageFetch } from './requestCore';

const mockFetch = vi.fn<typeof fetch>();

/** A fetch that stays pending until its signal aborts, like a slow request. */
function pendingUntilAborted(_input: RequestInfo | URL, init?: RequestInit) {
  return new Promise<Response>((_resolve, reject) => {
    init?.signal?.addEventListener('abort', () => reject(init.signal?.reason));
  });
}

const restoreFromBackForwardCache = () =>
  window.dispatchEvent(Object.assign(new Event('pageshow'), { persisted: true }));

describe('pageFetch', () => {
  beforeEach(() => {
    mockFetch.mockReset();
    mockFetch.mockImplementation(pendingUntilAborted);
    vi.stubGlobal('fetch', mockFetch);
  });

  afterEach(() => {
    restoreFromBackForwardCache();
    vi.unstubAllGlobals();
  });

  it.each(['beforeunload', 'pagehide'])('aborts a request still in flight at %s', async (type) => {
    const pending = pageFetch('/api/v1/simulation');
    window.dispatchEvent(new Event(type));
    await expect(pending).rejects.toMatchObject({ name: 'AbortError' });
  });

  it('keeps working once a navigation that never committed has been given up on', async () => {
    vi.useFakeTimers();
    window.dispatchEvent(new Event('beforeunload'));
    await vi.advanceTimersByTimeAsync(10_000);
    vi.useRealTimers();
    mockFetch.mockResolvedValueOnce(new Response('{}'));
    await pageFetch('/api/v1/simulation');
    expect(mockFetch.mock.calls[0]?.[1]?.signal?.aborted).toBe(false);
  });

  it('aborts when either the page or the caller ends the request', async () => {
    const caller = new AbortController();
    const pending = pageFetch('/api/v1/simulation', { signal: caller.signal });
    caller.abort();
    await expect(pending).rejects.toMatchObject({ name: 'AbortError' });
    const passed = mockFetch.mock.calls[0]?.[1]?.signal;
    expect(passed?.aborted).toBe(true);

    const later = pageFetch('/api/v1/simulation', { signal: new AbortController().signal });
    window.dispatchEvent(new Event('pagehide'));
    await expect(later).rejects.toMatchObject({ name: 'AbortError' });
  });

  it('starts requests unaborted again once the page is restored from the cache', async () => {
    window.dispatchEvent(new Event('pagehide'));
    restoreFromBackForwardCache();
    mockFetch.mockResolvedValueOnce(new Response('{}'));
    await pageFetch('/api/v1/simulation');
    expect(mockFetch.mock.calls[0]?.[1]?.signal?.aborted).toBe(false);
  });
});
