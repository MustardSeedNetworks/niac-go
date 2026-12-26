import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { RESTART_ABANDONED_EVENT, RESTARTING_EVENT, restartNiac } from './restart';

const fetchMock = vi.fn();

function json(status: number, body: unknown) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

const route = (handlers: Record<string, () => Promise<Response>>) =>
  fetchMock.mockImplementation((input: RequestInfo | URL) => {
    const path = new URL(String(input), 'https://niac.test').pathname;
    const handler = handlers[path];
    if (!handler) throw new Error(`unexpected request to ${path}`);
    return handler();
  });

const RUNNING_SINCE = '2026-12-10T02:33:20Z';

describe('restartNiac', () => {
  const events: string[] = [];
  const restartingSince: string[] = [];
  const onRestarting = (event: Event) => {
    events.push(event.type);
    restartingSince.push((event as CustomEvent<string>).detail);
  };
  const onAbandoned = (event: Event) => events.push(event.type);

  beforeEach(() => {
    events.length = 0;
    restartingSince.length = 0;
    fetchMock.mockReset();
    vi.stubGlobal('fetch', fetchMock);
    window.addEventListener(RESTARTING_EVENT, onRestarting);
    window.addEventListener(RESTART_ABANDONED_EVENT, onAbandoned);
  });
  afterEach(() => {
    window.removeEventListener(RESTARTING_EVENT, onRestarting);
    window.removeEventListener(RESTART_ABANDONED_EVENT, onAbandoned);
    vi.unstubAllGlobals();
  });

  it('waits for the restart when NIAC goes away before its answer arrives', async () => {
    route({
      '/__version': () => Promise.resolve(json(200, { startedAt: RUNNING_SINCE })),
      '/api/v1/csrf-token': () => Promise.resolve(json(200, { token: 'csrf' })),
      '/api/v1/auth/step-up': () =>
        Promise.resolve(json(200, { token: 'step-up', expiresAt: '2026-12-10T02:38:20Z' })),
      // The daemon re-executes and the connection closes before the 202 is read.
      '/api/v1/service/restart': () => Promise.reject(new TypeError('Load failed')),
    });

    await restartNiac('correct horse battery staple 42');

    expect(events).toEqual([RESTARTING_EVENT]);
    expect(restartingSince).toEqual([RUNNING_SINCE]);
  });

  it('waits for the restart when the restarted daemon answers the request', async () => {
    const versions = [RUNNING_SINCE, '2026-12-10T02:33:41Z'];
    route({
      '/__version': () => Promise.resolve(json(200, { startedAt: versions.shift() })),
      '/api/v1/csrf-token': () => Promise.resolve(json(200, { token: 'csrf' })),
      '/api/v1/auth/step-up': () =>
        Promise.resolve(json(200, { token: 'step-up', expiresAt: '2026-12-10T02:38:20Z' })),
      // Resent after the connection closed, the request reaches the new
      // process, which no longer knows the session.
      '/api/v1/service/restart': () =>
        Promise.resolve(json(401, { message: 'authentication required' })),
      '/api/v1/auth/refresh': () =>
        Promise.resolve(json(401, { message: 'authentication required' })),
    });

    await restartNiac('correct horse battery staple 42');

    expect(events).toEqual([RESTARTING_EVENT]);
    expect(restartingSince).toEqual([RUNNING_SINCE]);
  });

  it('reports a restart the running daemon refused as a failure', async () => {
    route({
      '/__version': () => Promise.resolve(json(200, { startedAt: RUNNING_SINCE })),
      '/api/v1/csrf-token': () => Promise.resolve(json(200, { token: 'csrf' })),
      '/api/v1/auth/step-up': () =>
        Promise.resolve(json(200, { token: 'step-up', expiresAt: '2026-12-10T02:38:20Z' })),
      '/api/v1/service/restart': () => Promise.resolve(json(403, { message: 'admin only' })),
    });

    await expect(restartNiac('correct horse battery staple 42')).rejects.toThrow();

    expect(events).toEqual([RESTART_ABANDONED_EVENT]);
  });

  it('reports a step-up that never reached NIAC as a failure, not a restart', async () => {
    route({
      '/__version': () => Promise.resolve(json(200, { startedAt: RUNNING_SINCE })),
      '/api/v1/csrf-token': () => Promise.resolve(json(200, { token: 'csrf' })),
      '/api/v1/auth/step-up': () => Promise.reject(new TypeError('Load failed')),
    });

    await expect(restartNiac('correct horse battery staple 42')).rejects.toThrow();

    expect(events).toEqual([RESTART_ABANDONED_EVENT]);
  });

  it('stops before the password when NIAC does not answer at all', async () => {
    route({
      '/__version': () => Promise.reject(new TypeError('Load failed')),
    });

    await expect(restartNiac('correct horse battery staple 42')).rejects.toThrow();

    expect(events).toEqual([RESTART_ABANDONED_EVENT]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
