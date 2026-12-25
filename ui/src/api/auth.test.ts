import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  completeRecovery,
  completeSetup,
  finishPasskeyRecovery,
  getRecoveryStatus,
  getSetupStatus,
} from './auth';

const mockFetch = vi.fn<typeof fetch>();
const json = (body: unknown) =>
  new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });

describe('first-run and recovery wire', () => {
  beforeEach(() => {
    mockFetch.mockReset();
    vi.stubGlobal('fetch', mockFetch);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('accepts the shared setup status shapes', async () => {
    const pending = {
      needsSetup: true,
      defaultUsername: 'admin',
      setupCodeStep: {
        file: '/var/lib/niac/.niac/auth-setup/setup-code',
        command: 'sudo -u niac cat /var/lib/niac/.niac/auth-setup/setup-code',
        shell: 'posix',
      },
      expiresAt: '2026-12-17T18:30:00Z',
      defaultUpdates: 'on',
    };
    mockFetch.mockResolvedValueOnce(json(pending));
    await expect(getSetupStatus()).resolves.toEqual(pending);
    mockFetch.mockResolvedValueOnce(json({ needsSetup: false }));
    await expect(getSetupStatus()).resolves.toEqual({ needsSetup: false });
  });

  it.each([
    ['the pre-contract flat fields', { needsSetup: true, setupCodeStep: '/f' }],
    [
      'a step without its shell',
      { needsSetup: true, setupCodeStep: { file: '/f', command: 'cat' } },
    ],
    ['no needsSetup', {}],
  ])('refuses a setup status with %s', async (_, body) => {
    mockFetch.mockResolvedValueOnce(json(body));
    await expect(getSetupStatus()).rejects.toThrow('unexpected body');
  });

  it('refuses a recovery status that is not the shared shape', async () => {
    mockFetch.mockResolvedValueOnce(json({ active: 'yes' }));
    await expect(getRecoveryStatus()).rejects.toThrow('unexpected body');
  });

  it('refuses a passkey recovery answer that is not a grant', async () => {
    mockFetch.mockResolvedValueOnce(json({ scope: 'admin', username: 'ops' }));
    await expect(
      finishPasskeyRecovery({} as AuthenticationResponseJSON, new AbortController().signal),
    ).rejects.toThrow('unexpected body');
  });

  it('posts the shared complete requests', async () => {
    mockFetch.mockResolvedValueOnce(json({ scope: 'admin', username: 'ops' }));
    await completeSetup({ code: 'ABCD-EFGH', username: 'ops', password: 'pw', updates: 'off' });
    const kept = { apiTokens: 2, apiTokensInFile: true };
    mockFetch.mockResolvedValueOnce(json(kept));
    await expect(completeRecovery({ token: 'tok', password: 'pw' })).resolves.toEqual(kept);

    const bodies = mockFetch.mock.calls.map(([, init]) => JSON.parse(String(init?.body)));
    expect(bodies).toEqual([
      { code: 'ABCD-EFGH', username: 'ops', password: 'pw', updates: 'off' },
      { token: 'tok', password: 'pw' },
    ]);
  });
});
