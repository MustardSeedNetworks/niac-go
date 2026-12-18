import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/errors';

const mocks = vi.hoisted(() => ({
  fetchSession: vi.fn(),
  resetSession: vi.fn(),
  getSetupStatus: vi.fn(),
  getRecoveryStatus: vi.fn(),
  completeSetup: vi.fn(),
  login: vi.fn(),
  completeRecovery: vi.fn(),
  probeVersion: vi.fn<(signal: AbortSignal) => Promise<Response>>(),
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

vi.mock('../api/session', () => ({ fetchSession: mocks.fetchSession }));

vi.mock('../api/auth', () => ({
  getSetupStatus: mocks.getSetupStatus,
  getRecoveryStatus: mocks.getRecoveryStatus,
  completeSetup: mocks.completeSetup,
  login: mocks.login,
  completeRecovery: mocks.completeRecovery,
}));

vi.mock('react-i18next', () => ({
  useTranslation: () => ({
    t: (key: string, options?: Record<string, string>) =>
      options ? `${key} ${JSON.stringify(options)}` : key,
  }),
}));

import { AuthGate } from './AuthGate';

const PASSWORD = 'correct horse battery staple 42';

const renderGate = (children: ReactNode = <div>protected content</div>) =>
  render(<AuthGate>{children}</AuthGate>);

const type = (testId: string, value: string) =>
  fireEvent.change(screen.getByTestId(testId), { target: { value } });

describe('AuthGate', () => {
  beforeEach(() => {
    for (const mock of Object.values(mocks)) mock.mockReset();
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
    mocks.login.mockResolvedValueOnce({ scope: 'admin', username: 'admin' });
    renderGate();

    await screen.findByTestId('login-title');
    type('login-username', 'admin');
    type('login-password', PASSWORD);
    fireEvent.click(screen.getByTestId('login-submit'));

    expect(await screen.findByText('protected content')).toBeVisible();
    expect(mocks.login).toHaveBeenCalledWith('admin', PASSWORD);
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

  it('runs first-run setup with the code from the host', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValueOnce({
      needsSetup: true,
      setupCodeStep: {
        file: '/var/lib/niac/auth-setup/setup-code',
        command: 'sudo -u niac cat /var/lib/niac/auth-setup/setup-code',
        shell: 'posix',
      },
      defaultUsername: 'admin',
      expiresAt: '2026-12-17T18:30:00Z',
    });
    mocks.completeSetup.mockResolvedValueOnce({
      scope: 'admin',
      username: 'admin',
    });
    renderGate();

    expect(await screen.findByTestId('setup-title')).toBeVisible();
    // The exact command to run on the host, not just the path.
    expect(screen.getByTestId('setup-code-command')).toHaveTextContent(
      'sudo -u niac cat /var/lib/niac/auth-setup/setup-code',
    );
    expect(screen.getByTestId('setup-code-command-copy')).toBeVisible();
    expect(screen.getByTestId('setup-code-command-shell')).toHaveTextContent(
      'auth.hostCommand.posix',
    );
    expect(screen.getByTestId('setup-code-command-file')).toHaveTextContent(
      'auth.hostCommand.file',
    );
    expect(screen.getByTestId('setup-username')).toHaveValue('admin');
    type('setup-code', '  code-123 ');
    type('new-password', PASSWORD);
    type('confirm-password', `${PASSWORD}x`);
    expect(screen.getByTestId('setup-submit')).toBeDisabled();
    expect(screen.getByText('auth.passwordMismatch')).toBeVisible();
    type('confirm-password', PASSWORD);
    fireEvent.click(screen.getByTestId('setup-submit'));

    expect(await screen.findByText('protected content')).toBeVisible();
    expect(mocks.completeSetup).toHaveBeenCalledWith({
      code: 'code-123',
      username: 'admin',
      password: PASSWORD,
    });
  });

  it('shows the policy reason when setup rejects the password', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValueOnce({
      needsSetup: true,
      setupCodeStep: { file: '/f', command: 'sudo cat /f', shell: 'posix' },
    });
    mocks.completeSetup.mockRejectedValueOnce(
      new ApiError('Use at least 12 characters.', 400, 'invalid_input'),
    );
    renderGate();

    await screen.findByTestId('setup-title');
    type('setup-code', 'code');
    type('new-password', 'short');
    type('confirm-password', 'short');
    fireEvent.click(screen.getByTestId('setup-submit'));

    expect(await screen.findByTestId('setup-error')).toHaveTextContent(
      'Use at least 12 characters.',
    );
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
    mocks.completeRecovery.mockResolvedValueOnce(undefined);
    renderGate();

    fireEvent.click(await screen.findByTestId('forgot-password'));
    expect(await screen.findByTestId('recovery-title')).toBeVisible();
    expect(screen.getByTestId('recovery-token-command')).toHaveTextContent(
      'Get-Content -LiteralPath',
    );
    // A Windows host's step runs in PowerShell as administrator, not a terminal.
    expect(screen.getByTestId('recovery-token-command-shell')).toHaveTextContent(
      'auth.hostCommand.powershellAdmin',
    );
    type('recovery-token', 'tok');
    type('new-password', PASSWORD);
    type('confirm-password', PASSWORD);
    fireEvent.click(screen.getByTestId('recovery-submit'));

    expect(await screen.findByTestId('login-notice')).toHaveTextContent('auth.recovery.done');
    expect(mocks.completeRecovery).toHaveBeenCalledWith({ token: 'tok', password: PASSWORD });
  });

  it('tells the operator how to ask for recovery when none is outstanding', async () => {
    mocks.fetchSession.mockResolvedValueOnce(null);
    mocks.getSetupStatus.mockResolvedValueOnce({ needsSetup: false });
    renderGate();

    expect(await screen.findByTestId('recovery-trigger-command')).toHaveTextContent(
      'sudo -u niac touch /data/auth-recovery/recover',
    );
    expect(screen.queryByTestId('forgot-password')).toBeNull();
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
  });

  it('warns when the server could not confirm the sign-out', async () => {
    mocks.fetchSession.mockResolvedValueOnce({ scope: 'admin' });
    mocks.getSetupStatus.mockResolvedValue({ needsSetup: false });
    renderGate();
    await screen.findByText('protected content');

    act(() => {
      window.dispatchEvent(new CustomEvent('niac:disconnect', { detail: { confirmed: false } }));
    });

    expect(await screen.findByTestId('login-notice')).toHaveTextContent('auth.signOutUnconfirmed');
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
});
