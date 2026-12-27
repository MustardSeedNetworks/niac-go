import { SessionUndecidedError } from '@mustardseednetworks/auth-ui/refresh';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/errors';

const mocks = vi.hoisted(() => ({
  fetchSession: vi.fn(),
  signOut: vi.fn(),
  resetSession: vi.fn(),
  getSetupStatus: vi.fn(),
  getRecoveryStatus: vi.fn(),
  completeSetup: vi.fn(),
  login: vi.fn(),
  loginTotp: vi.fn(),
  completeRecovery: vi.fn(),
  beginTotp: vi.fn(),
  confirmTotp: vi.fn(),
  probeVersion: vi.fn<(signal: AbortSignal) => Promise<Response>>(),
  getPasskeyOrigin: vi.fn(),
  beginPasskeyRecovery: vi.fn(),
  finishPasskeyRecovery: vi.fn(),
  completePasskeyRecovery: vi.fn(),
}));

vi.mock('../api/restart', () => ({
  RESTART_PENDING_EVENT: 'niac:restart-pending',
  RESTART_ABANDONED_EVENT: 'niac:restart-abandoned',
  RESTARTING_EVENT: 'niac:restarting',
  probeVersion: mocks.probeVersion,
}));

vi.mock('../api/requestCore', () => ({
  AUTH_FAILURE_EVENT: 'niac:authentication-required',
  AUTH_DISCONNECT_EVENT: 'niac:disconnect',
  resetSession: mocks.resetSession,
}));

// The wizard's last step lists the host's interfaces; none needs approval here.
vi.mock('../api/client', () => ({
  fetchInterfaces: () => Promise.resolve({ interfaces: [] }),
  approveAttachment: vi.fn(),
}));
vi.mock('../api/session', () => ({ fetchSession: mocks.fetchSession, signOut: mocks.signOut }));

vi.mock('../api/account', () => ({
  beginTotp: mocks.beginTotp,
  confirmTotp: mocks.confirmTotp,
  beginPasskey: vi.fn(),
  finishPasskey: vi.fn(),
}));

vi.mock('../api/auth', () => ({
  getSetupStatus: mocks.getSetupStatus,
  getRecoveryStatus: mocks.getRecoveryStatus,
  completeSetup: mocks.completeSetup,
  login: mocks.login,
  loginTotp: mocks.loginTotp,
  completeRecovery: mocks.completeRecovery,
  getPasskeyOrigin: mocks.getPasskeyOrigin,
  beginPasskeySignIn: vi.fn(),
  finishPasskeySignIn: vi.fn(),
  beginPasskeyRecovery: mocks.beginPasskeyRecovery,
  finishPasskeyRecovery: mocks.finishPasskeyRecovery,
  completePasskeyRecovery: mocks.completePasskeyRecovery,
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, options?: Record<string, string>) =>
      options ? `${key} ${JSON.stringify(options)}` : key,
    i18n: { language: 'en' },
  }),
}));

import { AuthGate } from './AuthGate';

const PASSWORD = 'correct horse battery staple 42';

const renderGate = (children: ReactNode = <div>protected content</div>, setupCode?: string) =>
  render(<AuthGate setupCode={setupCode}>{children}</AuthGate>);

const type = (testId: string, value: string) =>
  fireEvent.change(screen.getByTestId(testId), { target: { value } });

describe('AuthGate', () => {
  beforeEach(() => {
    for (const mock of Object.values(mocks)) mock.mockReset();
    mocks.getPasskeyOrigin.mockResolvedValue('');
    mocks.getRecoveryStatus.mockResolvedValue({
      active: false,
      triggerStep: {
        file: '/data/auth-recovery/recover',
        command: 'sudo -u niac touch /data/auth-recovery/recover',
        shell: 'posix',
      },
    });
  });

  it('shows the app when the browser already has a session', async () => {
    mocks.fetchSession.mockResolvedValueOnce({
      scope: 'admin',
      username: 'admin',
    });
    renderGate();
    expect(await screen.findByText('protected content')).toBeVisible();
    expect(mocks.getSetupStatus).not.toHaveBeenCalled();
  });

  it('identifies the product on the sign-in card', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValueOnce({ needsSetup: false });
    renderGate();

    expect(await screen.findByTestId('login-title')).toHaveTextContent('auth.login.title');
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('app.title');
    expect(screen.getByTestId('product-mark')).toBeVisible();
    expect(screen.getByText('app.tagline')).toBeVisible();
  });

  it('signs in with username and password', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValueOnce({ needsSetup: false });
    mocks.login.mockResolvedValueOnce({ status: 'signed-in' });
    renderGate();

    await screen.findByTestId('login-title');
    type('login-username', 'admin');
    type('login-password', PASSWORD);
    fireEvent.click(screen.getByTestId('login-submit'));

    expect(await screen.findByText('protected content')).toBeVisible();
    expect(mocks.login).toHaveBeenCalledWith('admin', PASSWORD, expect.any(AbortSignal));
  });

  it('asks for the authenticator code when the password is not enough', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValueOnce({ needsSetup: false });
    mocks.login.mockResolvedValueOnce({ status: 'totp-required', challenge: 'challenge-1' });
    mocks.loginTotp.mockResolvedValueOnce(undefined);
    renderGate();

    await screen.findByTestId('login-title');
    type('login-username', 'admin');
    type('login-password', PASSWORD);
    fireEvent.click(screen.getByTestId('login-submit'));
    await screen.findByTestId('login-totp-code');
    type('login-totp-code', '123456');
    fireEvent.click(screen.getByTestId('login-totp-submit'));

    expect(await screen.findByText('protected content')).toBeVisible();
    expect(mocks.loginTotp).toHaveBeenCalledWith('challenge-1', '123456', expect.any(AbortSignal));
  });

  it('says only "invalid username or password" for a refused sign-in', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValueOnce({ needsSetup: false });
    mocks.login.mockRejectedValueOnce(
      new ApiError('account locked after repeated failures', 401, 'unauthenticated'),
    );
    renderGate();

    await screen.findByTestId('login-title');
    type('login-username', 'admin');
    type('login-password', 'wrong');
    fireEvent.click(screen.getByTestId('login-submit'));

    expect(await screen.findByTestId('login-error')).toHaveTextContent('auth.login.invalid');
    expect(screen.queryByText('protected content')).toBeNull();
  });

  const pending = {
    needsSetup: true,
    setupCodeStep: {
      file: '/var/lib/niac/auth-setup/setup-code',
      command: 'sudo -u niac cat /var/lib/niac/auth-setup/setup-code',
      shell: 'posix',
    },
    defaultUsername: 'admin',
    expiresAt: '2026-12-17T18:30:00Z',
    defaultUpdates: 'on',
  } as const;

  const SET_UP = { scope: 'admin', username: 'admin', apiTokens: 0, apiTokensInFile: false };

  /** The Account step, filled in and continued to the Updates step. */
  const fillAccount = async (code?: string) => {
    expect(await screen.findByTestId('setup-title')).toBeVisible();
    await screen.findByTestId('setup-username');
    if (code !== undefined) type('setup-code', code);
    type('setup-password', PASSWORD);
    fireEvent.click(screen.getByTestId('setup-continue'));
    await screen.findByTestId('setup-submit');
  };

  it('runs first-run setup with the code from the host and the update choice', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValue(pending);
    mocks.completeSetup.mockResolvedValueOnce(SET_UP);
    renderGate();

    expect(await screen.findByTestId('setup-code-command')).toHaveTextContent(
      'sudo -u niac cat /var/lib/niac/auth-setup/setup-code',
    );
    expect(screen.getByTestId('setup-code-command-copy')).toHaveTextContent(
      'auth.hostCommand.copy',
    );
    expect(screen.getByTestId('setup-username')).toHaveValue('admin');
    await fillAccount('  code-123 ');
    // On is pre-selected; an air-gapped operator picks Off before the claim.
    expect(screen.getByTestId('setup-updates-on')).toBeChecked();
    fireEvent.click(screen.getByTestId('setup-updates-off'));
    fireEvent.click(screen.getByTestId('setup-submit'));
    fireEvent.click(await screen.findByTestId('setup-secure-skip'));
    fireEvent.click(await screen.findByTestId('setup-readiness-continue'));

    expect(await screen.findByText('protected content')).toBeVisible();
    expect(mocks.completeSetup).toHaveBeenCalledWith(
      { code: 'code-123', username: 'admin', password: PASSWORD, updates: 'off' },
      expect.any(AbortSignal),
    );
  });

  it.each([
    [{ apiTokens: 2, apiTokensInFile: true }, 'auth.recovery.tokensKept {"count":2}'],
    [{ apiTokens: 1, apiTokensInFile: false }, 'auth.recovery.startTokenKept'],
    [{ apiTokens: 0, apiTokensInFile: true }, ''],
  ])('names the API tokens that were there before setup: %o', async (kept, text) => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValue(pending);
    mocks.completeSetup.mockResolvedValueOnce({ ...SET_UP, ...kept });
    renderGate(<div>protected content</div>, 'LINK-CODE');

    await fillAccount();
    expect(screen.getByTestId('setup-tokens-kept')).toBeEmptyDOMElement();
    fireEvent.click(screen.getByTestId('setup-submit'));
    fireEvent.click(await screen.findByTestId('setup-secure-skip'));
    await screen.findByTestId('setup-readiness-continue');
    expect(screen.getByTestId('setup-tokens-kept').textContent).toBe(text);
  });

  it('takes the code from a first-run link instead of asking for it', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValue(pending);
    mocks.completeSetup.mockResolvedValueOnce(SET_UP);
    renderGate(<div>protected content</div>, 'LINK-CODE');

    await fillAccount();
    expect(screen.queryByTestId('setup-code')).toBeNull();
    fireEvent.click(screen.getByTestId('setup-submit'));
    fireEvent.click(await screen.findByTestId('setup-secure-skip'));
    fireEvent.click(await screen.findByTestId('setup-readiness-continue'));

    expect(await screen.findByText('protected content')).toBeVisible();
    expect(mocks.completeSetup).toHaveBeenCalledWith(
      { code: 'LINK-CODE', username: 'admin', password: PASSWORD, updates: 'on' },
      expect.any(AbortSignal),
    );
  });

  it('enrols an authenticator app at setup with the claim password', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValue(pending);
    mocks.completeSetup.mockResolvedValueOnce(SET_UP);
    mocks.beginTotp.mockResolvedValueOnce({
      secret: 'SECRETKEY',
      uri: 'otpauth://totp/NIAC:admin',
    });
    mocks.confirmTotp.mockResolvedValueOnce(undefined);
    renderGate(<div>protected content</div>, 'LINK-CODE');

    await fillAccount();
    fireEvent.click(screen.getByTestId('setup-submit'));
    fireEvent.click(await screen.findByTestId('setup-totp-start'));
    expect(await screen.findByTestId('setup-totp-secret')).toHaveTextContent('SECRETKEY');
    type('setup-totp-code', '123456');
    fireEvent.click(screen.getByTestId('setup-totp-confirm'));
    fireEvent.click(await screen.findByTestId('setup-secure-continue'));
    fireEvent.click(await screen.findByTestId('setup-readiness-continue'));

    expect(await screen.findByText('protected content')).toBeVisible();
    expect(mocks.beginTotp).toHaveBeenCalledWith(PASSWORD, expect.any(AbortSignal));
    expect(mocks.confirmTotp).toHaveBeenCalledWith('123456', expect.any(AbortSignal));
  });

  it.each([
    [
      'code',
      new ApiError(
        'The setup code does not match or has expired.',
        403,
        'permission_denied',
        [],
        undefined,
        undefined,
        'code',
      ),
    ],
    [
      'password',
      new ApiError(
        'Use at least 12 characters.',
        400,
        'invalid_input',
        [],
        undefined,
        undefined,
        'password',
      ),
    ],
  ])('puts a refused %s back on its field', async (_, refusal) => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValue(pending);
    mocks.completeSetup.mockRejectedValueOnce(refusal);
    renderGate();

    await fillAccount('code');
    fireEvent.click(screen.getByTestId('setup-submit'));

    expect(await screen.findByText(refusal.message)).toBeVisible();
    expect(screen.getByTestId('setup-continue')).toBeVisible();
    expect(screen.queryByText('protected content')).toBeNull();
  });

  it('sends the operator to sign-in when setup finished elsewhere', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValueOnce(pending).mockResolvedValue({ needsSetup: false });
    renderGate();

    expect(await screen.findByTestId('login-title')).toBeVisible();
  });

  it('offers recovery once a token is outstanding, then returns to sign-in', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValueOnce({ needsSetup: false });
    mocks.getRecoveryStatus.mockResolvedValueOnce({
      active: true,
      triggerStep: {
        file: 'C:\\ProgramData\\NiAC\\auth-recovery\\recover',
        command: "New-Item -ItemType File -Path 'C:\\ProgramData\\NiAC\\auth-recovery\\recover'",
        shell: 'powershell-admin',
      },
      tokenStep: {
        file: 'C:\\ProgramData\\NiAC\\auth-recovery\\recovery-token',
        command: "Get-Content -LiteralPath 'C:\\ProgramData\\NiAC\\auth-recovery\\recovery-token'",
        shell: 'powershell-admin',
      },
      expiresAt: '2026-12-17T18:30:00Z',
    });
    mocks.completeRecovery.mockResolvedValueOnce({ apiTokens: 2, apiTokensInFile: true });
    renderGate();

    fireEvent.click(await screen.findByTestId('login-forgot'));
    expect(await screen.findByTestId('recovery-title')).toBeVisible();
    expect(screen.getByTestId('recovery-token-command')).toHaveTextContent(
      'Get-Content -LiteralPath',
    );
    // A Windows host's step runs in PowerShell as administrator, not a terminal.
    expect(screen.getByTestId('recovery-token-command-where')).toHaveTextContent(
      'auth.hostCommand.powershellAdmin',
    );
    type('recovery-token', 'tok');
    type('new-password', PASSWORD);
    type('confirm-password', PASSWORD);
    fireEvent.click(screen.getByTestId('recovery-submit'));

    expect(await screen.findByTestId('login-notice')).toHaveTextContent(
      'auth.recovery.done auth.recovery.tokensKept',
    );
    expect(mocks.completeRecovery).toHaveBeenCalledWith({ token: 'tok', password: PASSWORD });
  });

  it('offers a passkey for a forgotten password where the page can use one', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValue({ needsSetup: false });
    mocks.getPasskeyOrigin.mockResolvedValue(window.location.origin);
    renderGate();

    fireEvent.click(await screen.findByTestId('login-forgot'));
    expect(await screen.findByTestId('passkey-recovery-title')).toBeVisible();
    // Without a passkey the way back still names the host command.
    fireEvent.click(screen.getByTestId('passkey-recovery-cancel'));
    expect(await screen.findByTestId('recovery-trigger-command')).toBeVisible();
  });

  it('tells the operator how to ask for recovery when none is outstanding', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValueOnce({ needsSetup: false });
    renderGate();

    expect(await screen.findByTestId('recovery-trigger-command')).toHaveTextContent(
      'sudo -u niac touch /data/auth-recovery/recover',
    );
    expect(screen.queryByTestId('login-forgot')).toBeNull();
  });

  it('shows the restart screen, not "session expired", then sign-in once NIAC is back', async () => {
    mocks.fetchSession.mockResolvedValueOnce({ scope: 'admin' });
    mocks.getSetupStatus.mockResolvedValue({ needsSetup: false });
    mocks.probeVersion.mockImplementation(() =>
      Promise.resolve(Response.json({ startedAt: '2026-12-09T12:00:09Z' })),
    );
    renderGate();
    await screen.findByText('protected content');

    act(() => {
      window.dispatchEvent(new Event('niac:restart-pending'));
      // The restarted daemon can refuse the app's other requests before the
      // browser reads the 202: that is the restart, not an expired session.
      window.dispatchEvent(new Event('niac:authentication-required'));
      window.dispatchEvent(new CustomEvent('niac:restarting', { detail: '2026-12-09T12:00:00Z' }));
    });

    expect(await screen.findByTestId('login-notice')).toHaveTextContent('restart.done');
    expect(screen.queryByText('auth.sessionExpired')).toBeNull();
  });

  it('keeps the restart notice when a request from before the restart is refused late', async () => {
    mocks.fetchSession.mockResolvedValueOnce({ scope: 'admin' });
    mocks.getSetupStatus.mockResolvedValue({ needsSetup: false });
    mocks.probeVersion.mockImplementation(() =>
      Promise.resolve(Response.json({ startedAt: '2026-12-09T12:00:09Z' })),
    );
    renderGate();
    await screen.findByText('protected content');

    act(() => {
      window.dispatchEvent(new Event('niac:restart-pending'));
      window.dispatchEvent(new CustomEvent('niac:restarting', { detail: '2026-12-09T12:00:00Z' }));
    });
    expect(await screen.findByTestId('login-notice')).toHaveTextContent('restart.done');

    // A request the app sent to the old daemon is answered by the new one with
    // a 401 after sign-in is already on screen.
    await act(async () => {
      window.dispatchEvent(new Event('niac:authentication-required'));
    });

    expect(screen.getByTestId('login-notice')).toHaveTextContent('restart.done');
  });

  it('treats a session that ends after an abandoned restart as expired', async () => {
    mocks.fetchSession.mockResolvedValueOnce({ scope: 'admin' });
    mocks.getSetupStatus.mockResolvedValue({ needsSetup: false });
    renderGate();
    await screen.findByText('protected content');

    act(() => {
      window.dispatchEvent(new Event('niac:restart-pending'));
      window.dispatchEvent(new Event('niac:restart-abandoned'));
      window.dispatchEvent(new Event('niac:authentication-required'));
    });

    expect(await screen.findByTestId('login-notice')).toHaveTextContent('auth.sessionExpired');
  });

  it('returns to sign-in when the session ends while the app is open', async () => {
    mocks.fetchSession.mockResolvedValueOnce({ scope: 'admin' });
    mocks.getSetupStatus.mockResolvedValue({ needsSetup: false });
    renderGate();
    await screen.findByText('protected content');

    act(() => {
      window.dispatchEvent(new Event('niac:authentication-required'));
    });

    expect(await screen.findByTestId('login-notice')).toHaveTextContent('auth.sessionExpired');
    expect(mocks.resetSession).toHaveBeenCalled();
    expect(screen.queryByText('protected content')).toBeNull();
  });

  it('returns to sign-in without a notice after signing out', async () => {
    mocks.fetchSession.mockResolvedValueOnce({ scope: 'admin' });
    mocks.getSetupStatus.mockResolvedValue({ needsSetup: false });
    renderGate();
    await screen.findByText('protected content');

    act(() => {
      window.dispatchEvent(new CustomEvent('niac:disconnect', { detail: { confirmed: true } }));
    });

    await screen.findByTestId('login-title');
    expect(screen.queryByTestId('login-notice')).toBeNull();

    // A poll sent before the sign-out is refused after it.
    act(() => {
      window.dispatchEvent(new Event('niac:authentication-required'));
    });
    expect(screen.queryByTestId('login-notice')).toBeNull();
  });

  it('offers no sign-in until the server has confirmed the sign-out', async () => {
    mocks.fetchSession.mockResolvedValueOnce({ scope: 'admin' });
    mocks.getSetupStatus.mockResolvedValue({ needsSetup: false });
    renderGate();
    await screen.findByText('protected content');

    act(() => {
      window.dispatchEvent(new CustomEvent('niac:disconnect', { detail: { confirmed: false } }));
    });

    const unconfirmed = await screen.findByTestId('sign-out-unconfirmed');
    expect(unconfirmed).toHaveTextContent('auth.signOutUnconfirmed');
    expect(screen.queryByTestId('login-title')).toBeNull();
    expect(screen.queryByText('protected content')).toBeNull();

    mocks.signOut.mockImplementation(() => {
      window.dispatchEvent(new CustomEvent('niac:disconnect', { detail: { confirmed: true } }));
      return Promise.resolve(true);
    });
    fireEvent.click(screen.getByRole('button', { name: 'actionError.retry' }));
    await screen.findByTestId('login-title');
    expect(mocks.signOut).toHaveBeenCalledOnce();
    expect(screen.queryByTestId('sign-out-unconfirmed')).toBeNull();
  });

  it('reports an unreachable daemon instead of a sign-in form', async () => {
    mocks.fetchSession.mockRejectedValueOnce(new TypeError('offline'));
    renderGate();
    await waitFor(() => expect(screen.getByTestId('auth-unreachable')).toBeVisible());
  });

  it("shows the daemon's own words when setup is unavailable", async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockRejectedValueOnce(
      new ApiError(
        'Setup is unavailable: the service could not write the one-time setup code.',
        503,
        'unavailable',
        [],
        'REQ-503',
        'Fix it and restart the service, or run `niac setup --generate-password`.',
      ),
    );
    renderGate();

    const shown = await screen.findByTestId('auth-unreachable-error');
    expect(shown).toHaveTextContent('could not write the one-time setup code');
    expect(shown).toHaveTextContent('niac setup --generate-password');
    expect(shown).not.toHaveTextContent('auth.connectionFailed');
  });

  it('says why the daemon could not be reached, and tries again on Retry', async () => {
    mocks.fetchSession.mockRejectedValueOnce(
      new ApiError('Bad gateway', 502, 'unreachable', [], 'REQ-GW'),
    );
    renderGate();

    const shown = await screen.findByTestId('auth-unreachable-error');
    expect(shown).toHaveTextContent('auth.connectionFailed');
    expect(screen.getByTestId('action-error-request-id')).toHaveTextContent('REQ-GW');

    mocks.getSetupStatus.mockResolvedValue({ needsSetup: false });
    mocks.getRecoveryStatus.mockResolvedValue({
      active: false,
      triggerStep: { file: '/x', command: 'sudo touch /x', shell: 'posix' },
    });
    fireEvent.click(screen.getByTestId('action-error-retry'));

    expect(await screen.findByTestId('login-username')).toBeVisible();
  });

  it('says why the session could not be checked, and Retry checks it again', async () => {
    mocks.fetchSession.mockRejectedValueOnce(
      new SessionUndecidedError({ code: 'rate_limited', message: 'Too many attempts.' }),
    );
    renderGate();

    const shown = await screen.findByTestId('auth-unreachable-error');
    expect(shown).toHaveTextContent('Too many attempts.');

    mocks.fetchSession.mockResolvedValueOnce({ scope: 'admin', username: 'admin' });
    fireEvent.click(screen.getByTestId('action-error-retry'));

    expect(await screen.findByText('protected content')).toBeVisible();
    expect(mocks.getSetupStatus).not.toHaveBeenCalled();
  });
});
