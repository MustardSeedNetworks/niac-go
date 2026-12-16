import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { requestWithStepUp, STEP_UP_HEADER, stepUpRefusal } from './stepUp';

const fetchMock = vi.fn();

function json(status: number, body: unknown) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('requestWithStepUp', () => {
  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal('fetch', fetchMock);
  });
  afterEach(() => vi.unstubAllGlobals());

  const route = (handlers: Record<string, () => Response>) =>
    fetchMock.mockImplementation((input: RequestInfo | URL) => {
      const path = new URL(String(input), 'https://niac.test').pathname;
      const handler = handlers[path];
      if (!handler) throw new Error(`unexpected request to ${path}`);
      return Promise.resolve(handler());
    });

  it('trades the password for a token and sends it on the action', async () => {
    route({
      '/api/v1/csrf-token': () => json(200, { token: 'csrf' }),
      '/api/v1/auth/step-up': () =>
        json(200, { token: 'step-up-token', expiresAt: '2026-12-09T00:05:00Z' }),
      '/api/v1/attachment-policies': () => json(200, { policies: [] }),
    });

    await requestWithStepUp(
      'secret',
      '/api/v1/attachment-policies',
      { interface: 'en10' },
      { method: 'POST' },
    );

    const calls = fetchMock.mock.calls.map(([input, init]) => ({
      path: new URL(String(input), 'https://niac.test').pathname,
      init: init as RequestInit,
    }));
    const stepUp = calls.find((call) => call.path === '/api/v1/auth/step-up');
    expect(JSON.parse(String(stepUp?.init.body))).toEqual({ password: 'secret' });
    const action = calls.find((call) => call.path === '/api/v1/attachment-policies');
    expect(new Headers(action?.init.headers).get(STEP_UP_HEADER)).toBe('step-up-token');
  });

  it('does not send the action or retry when the password is wrong', async () => {
    route({
      '/api/v1/csrf-token': () => json(200, { token: 'csrf' }),
      '/api/v1/auth/step-up': () =>
        json(403, {
          code: 'permission_denied',
          message: 'That password is not correct.',
          field: 'password',
        }),
    });

    await expect(
      requestWithStepUp('wrong', '/api/v1/attachment-policies', {}, { method: 'POST' }),
    ).rejects.toMatchObject({ status: 403, field: 'password' });
    const paths = fetchMock.mock.calls.map(
      ([input]) => new URL(String(input), 'https://niac.test').pathname,
    );
    expect(paths.filter((path) => path === '/api/v1/auth/step-up')).toHaveLength(1);
    expect(paths).not.toContain('/api/v1/attachment-policies');
  });

  it('refuses a step-up answer without a token', async () => {
    route({
      '/api/v1/csrf-token': () => json(200, { token: 'csrf' }),
      '/api/v1/auth/step-up': () => json(200, { expiresAt: '2026-12-09T00:05:00Z' }),
    });

    await expect(
      requestWithStepUp('secret', '/api/v1/attachment-policies', {}, { method: 'POST' }),
    ).rejects.toThrow('carried no token');
    const paths = fetchMock.mock.calls.map(
      ([input]) => new URL(String(input), 'https://niac.test').pathname,
    );
    expect(paths).not.toContain('/api/v1/attachment-policies');
  });
});

describe('stepUpRefusal', () => {
  const denied = (field: string) =>
    ({ code: 'permission_denied', message: 'refused', field }) as const;

  it('puts a wrong password and a refused step-up on the password field', () => {
    expect(stepUpRefusal(denied('password'))).toBe('refused');
    expect(stepUpRefusal(denied(STEP_UP_HEADER))).toBe('refused');
  });

  it('leaves every other failure to the dialog', () => {
    expect(stepUpRefusal(null)).toBeUndefined();
    expect(stepUpRefusal(denied('X-CSRF-Token'))).toBeUndefined();
    expect(
      stepUpRefusal({ code: 'invalid_input', message: 'bad', field: 'password' }),
    ).toBeUndefined();
  });
});
