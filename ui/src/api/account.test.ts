import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { beginTotp, changePassword, confirmTotp, disableTotp, totpEnabled } from './account';
import { resetSession } from './requestCore';
import { STEP_UP_HEADER } from './stepUp';

const fetchMock = vi.fn();

function json(status: number, body: unknown) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

const path = (input: unknown) => new URL(String(input), 'https://niac.test').pathname;

function route(handlers: Record<string, () => Response>) {
  fetchMock.mockImplementation((input: RequestInfo | URL) => {
    const handler = handlers[path(input)];
    if (!handler) throw new Error(`unexpected request to ${path(input)}`);
    return Promise.resolve(handler());
  });
}

function calls(to: string) {
  return fetchMock.mock.calls
    .filter(([input]) => path(input) === to)
    .map(([, init]) => init as RequestInit);
}

const csrf = () => json(200, { token: 'csrf' });
const grant = () => json(200, { token: 'step-up-token', expiresAt: '2026-12-21T00:05:00Z' });
const refused = (field: string) =>
  json(403, { code: 'permission_denied', message: 'Not correct.', field });

describe('account security wire', () => {
  beforeEach(() => {
    fetchMock.mockReset();
    resetSession();
    vi.stubGlobal('fetch', fetchMock);
  });
  afterEach(() => vi.unstubAllGlobals());

  it.each([
    [{ enabled: true }, true],
    [{ enabled: false }, false],
    [{ enabled: 'yes' }, false],
  ])('reads %j as enabled=%s', async (body, want) => {
    route({ '/api/v1/auth/totp': () => json(200, body) });
    await expect(totpEnabled()).resolves.toBe(want);
  });

  it('begins enrolment with the step-up token', async () => {
    const enrolment = { secret: 'JBSWY3DP', uri: 'otpauth://totp/NIAC:admin?secret=JBSWY3DP' };
    route({
      '/api/v1/csrf-token': csrf,
      '/api/v1/auth/step-up': grant,
      '/api/v1/auth/totp/begin': () => json(200, enrolment),
    });

    await expect(beginTotp('secret')).resolves.toEqual(enrolment);
    expect(JSON.parse(String(calls('/api/v1/auth/step-up')[0]?.body))).toEqual({
      password: 'secret',
    });
    const [begin] = calls('/api/v1/auth/totp/begin');
    expect(new Headers(begin?.headers).get(STEP_UP_HEADER)).toBe('step-up-token');
  });

  it('refuses an enrolment answer without its secret', async () => {
    route({
      '/api/v1/csrf-token': csrf,
      '/api/v1/auth/step-up': grant,
      '/api/v1/auth/totp/begin': () => json(200, { uri: 'otpauth://x' }),
    });
    await expect(beginTotp('secret')).rejects.toThrow('unexpected body');
  });

  it('does not begin or retry when the password is wrong', async () => {
    route({ '/api/v1/csrf-token': csrf, '/api/v1/auth/step-up': () => refused('password') });

    await expect(beginTotp('wrong')).rejects.toMatchObject({ status: 403, field: 'password' });
    expect(calls('/api/v1/auth/step-up')).toHaveLength(1);
    expect(calls('/api/v1/auth/totp/begin')).toHaveLength(0);
  });

  it('sends a wrong confirm code once, without a step-up', async () => {
    route({ '/api/v1/csrf-token': csrf, '/api/v1/auth/totp/confirm': () => refused('code') });

    await expect(confirmTotp('000000')).rejects.toMatchObject({ status: 403, field: 'code' });
    const [confirm, ...again] = calls('/api/v1/auth/totp/confirm');
    expect(again).toHaveLength(0);
    expect(JSON.parse(String(confirm?.body))).toEqual({ code: '000000' });
    expect(calls('/api/v1/auth/step-up')).toHaveLength(0);
  });

  it('disables with the step-up token and the code, once', async () => {
    route({
      '/api/v1/csrf-token': csrf,
      '/api/v1/auth/step-up': grant,
      '/api/v1/auth/totp/disable': () => refused('code'),
    });

    await expect(disableTotp('secret', '123456')).rejects.toMatchObject({ field: 'code' });
    const [disable, ...again] = calls('/api/v1/auth/totp/disable');
    expect(again).toHaveLength(0);
    expect(new Headers(disable?.headers).get(STEP_UP_HEADER)).toBe('step-up-token');
    expect(JSON.parse(String(disable?.body))).toEqual({ code: '123456' });
  });

  it('fetches a new CSRF token after the password changes', async () => {
    let issued = 0;
    route({
      '/api/v1/csrf-token': () => json(200, { token: `csrf-${++issued}` }),
      '/api/v1/auth/password': () => new Response(null, { status: 204 }),
      '/api/v1/auth/totp/confirm': () => new Response(null, { status: 204 }),
    });

    await changePassword('old-password', 'new-password');
    expect(calls('/api/v1/csrf-token')).toHaveLength(1);
    expect(JSON.parse(String(calls('/api/v1/auth/password')[0]?.body))).toEqual({
      currentPassword: 'old-password',
      newPassword: 'new-password',
    });
    await confirmTotp('123456');
    expect(calls('/api/v1/csrf-token')).toHaveLength(2);
  });

  it('does not retry a refused password change', async () => {
    route({ '/api/v1/csrf-token': csrf, '/api/v1/auth/password': () => refused('password') });

    await expect(changePassword('wrong', 'new-password')).rejects.toMatchObject({
      field: 'password',
    });
    expect(calls('/api/v1/auth/password')).toHaveLength(1);
  });
});
