import { renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetSession } from '../api/requestCore';
import { consumeEventStream, useEventSource } from './useEventSource';

const mockFetch = vi.fn();
vi.stubGlobal('fetch', mockFetch);

describe('consumeEventStream', () => {
  beforeEach(() => {
    mockFetch.mockReset();
    resetSession();
  });

  it('sends the SSE fetch with the session cookie and parses records split across chunks', async () => {
    const encoder = new TextEncoder();
    const body = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(encoder.encode('event: connected\r\ndata: {"stream":"logs"}\r\n\r'));
        controller.enqueue(
          encoder.encode('\ndata: {"type":"log","message":"ready"}\n\ndata: plain text\n\n'),
        );
        controller.close();
      },
    });
    mockFetch.mockResolvedValueOnce(
      new Response(body, { status: 200, headers: { 'Content-Type': 'text/event-stream' } }),
    );
    const messages: unknown[] = [];

    await consumeEventStream('/api/v1/stream/logs', new AbortController().signal, {
      onOpen: vi.fn(),
      onMessage: (message) => messages.push(message),
    });

    const headers = mockFetch.mock.calls[0]?.[1]?.headers as Headers;
    expect(headers.get('Authorization')).toBeNull();
    expect(mockFetch.mock.calls[0]?.[1]?.credentials).toBe('same-origin');
    expect(headers.get('Accept')).toBe('text/event-stream');
    expect(messages).toEqual([{ type: 'log', message: 'ready' }, 'plain text']);
  });

  it('raises the shared authentication event on a 401', async () => {
    mockFetch.mockImplementation(async () => new Response('Unauthorized', { status: 401 }));
    const listener = vi.fn();
    window.addEventListener('niac:authentication-required', listener);

    await expect(
      consumeEventStream('/api/v1/stream/logs', new AbortController().signal, {
        onOpen: vi.fn(),
        onMessage: vi.fn(),
      }),
    ).rejects.toThrow('Unauthorized');

    expect(listener).toHaveBeenCalledOnce();
    window.removeEventListener('niac:authentication-required', listener);
  });
});

describe('useEventSource', () => {
  afterEach(() => vi.useRealTimers());

  it('waits as long as the daemon asked before it tries a limited refresh again', async () => {
    vi.useFakeTimers();
    mockFetch.mockReset().mockImplementation(async (url: string) =>
      url.includes('/auth/refresh')
        ? new Response(JSON.stringify({ code: 'rate_limited', message: 'Slow down.' }), {
            status: 429,
            headers: { 'Retry-After': '5' },
          })
        : new Response('{}', { status: 401 }),
    );
    const refreshes = () =>
      mockFetch.mock.calls.filter(([url]) => String(url).includes('/auth/refresh')).length;
    const { unmount } = renderHook(() => useEventSource({ url: '/api/v1/stream/logs' }));

    await vi.advanceTimersByTimeAsync(4_900);
    expect(refreshes()).toBe(1);
    await vi.advanceTimersByTimeAsync(200);
    expect(refreshes()).toBe(2);
    unmount();
  });
});
