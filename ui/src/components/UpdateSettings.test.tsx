import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { UpdateState } from '../api/update';
import '../i18n';
import { UpdateSettings } from './UpdateSettings';

const api = vi.hoisted(() => ({
  fetchUpdateState: vi.fn(),
  saveUpdateSettings: vi.fn(),
  checkForUpdate: vi.fn(),
  installUpdate: vi.fn(),
}));
const scope = vi.hoisted(() => ({ isAdmin: true }));
vi.mock('../api/update', () => api);
vi.mock('../contexts/ScopeContext', () => ({ useScope: () => scope }));

const password = 'correct horse battery staple 42';

const off: UpdateState = {
  settings: { check: false, automatic: false, source: 'github' },
  availability: null,
  lastAttempt: null,
  requestPending: false,
  runActive: false,
};

const available: UpdateState = {
  settings: { check: true, automatic: false, source: 'github' },
  availability: {
    checkedAt: '2026-12-14T10:00:00Z',
    running: '1.4.0',
    latest: '1.5.0',
    available: true,
    notesUrl: 'https://github.com/MustardSeedNetworks/niac-go/releases/tag/v1.5.0',
  },
  lastAttempt: null,
  requestPending: false,
  runActive: false,
};

describe('UpdateSettings', () => {
  beforeEach(() => {
    for (const fn of Object.values(api)) fn.mockReset();
    scope.isAdmin = true;
  });

  it('starts off and, turned on, saves the setting and looks at once', async () => {
    const user = userEvent.setup();
    api.fetchUpdateState.mockResolvedValue(off);
    api.saveUpdateSettings.mockResolvedValue({
      ...off,
      settings: { ...off.settings, check: true },
    });
    api.checkForUpdate.mockResolvedValue(available);
    render(<UpdateSettings />);

    const check = await screen.findByTestId('update-check-toggle');
    expect(check).not.toBeChecked();
    expect(screen.getByTestId('update-automatic-toggle')).toBeDisabled();
    await user.click(check);

    await waitFor(() => expect(api.saveUpdateSettings).toHaveBeenCalledWith(true, false));
    expect(api.checkForUpdate).toHaveBeenCalledTimes(1);
    expect(await screen.findByTestId('update-notice')).toHaveTextContent('NIAC 1.5.0 is available');
  });

  it('turning checking off turns automatic installs off with it', async () => {
    const user = userEvent.setup();
    api.fetchUpdateState.mockResolvedValue({
      ...available,
      settings: { ...available.settings, automatic: true },
    });
    api.saveUpdateSettings.mockResolvedValue(off);
    render(<UpdateSettings />);

    await user.click(await screen.findByTestId('update-check-toggle'));
    await waitFor(() => expect(api.saveUpdateSettings).toHaveBeenCalledWith(false, false));
    expect(api.checkForUpdate).not.toHaveBeenCalled();
    await waitFor(() => expect(screen.queryByTestId('update-notice')).toBeNull());
  });

  it('shows the notice with notes and installs after the password', async () => {
    const user = userEvent.setup();
    api.fetchUpdateState.mockResolvedValue(available);
    api.installUpdate.mockResolvedValue({ ...available, requestPending: true });
    render(<UpdateSettings />);

    expect(await screen.findByTestId('update-notes-link')).toHaveAttribute(
      'href',
      available.availability?.notesUrl,
    );
    await user.click(screen.getByTestId('update-install-open'));
    expect(screen.getByTestId('update-install-warning')).toHaveTextContent('signs everyone out');
    await user.type(screen.getByTestId('step-up-password'), `${password}{Enter}`);

    await waitFor(() => expect(api.installUpdate).toHaveBeenCalledWith(password));
    expect(await screen.findByTestId('update-requested')).toBeVisible();
    expect(screen.queryByTestId('update-install-open')).toBeNull();
  });

  it('says a running simulation holds the install back', async () => {
    api.fetchUpdateState.mockResolvedValue({ ...available, runActive: true });
    render(<UpdateSettings />);
    expect(await screen.findByTestId('update-run-active')).toHaveTextContent(
      'installs once it is stopped',
    );
  });

  it('offers no install or settings change to anyone but an administrator', async () => {
    scope.isAdmin = false;
    api.fetchUpdateState.mockResolvedValue(available);
    render(<UpdateSettings />);

    expect(await screen.findByTestId('update-notice')).toBeVisible();
    expect(screen.queryByTestId('update-install-open')).toBeNull();
    expect(screen.getByTestId('update-install-admin-only')).toBeVisible();
    expect(screen.getByTestId('update-check-toggle')).toBeDisabled();
    expect(screen.queryByTestId('update-check-now')).toBeNull();
  });

  it('reports the last attempt from the host', async () => {
    api.fetchUpdateState.mockResolvedValue({
      ...available,
      lastAttempt: {
        at: '2026-12-13T03:10:00Z',
        outcome: 'rolled_back',
        from: '1.4.0',
        to: '1.5.0',
        error: 'health check failed',
      },
    });
    render(<UpdateSettings />);
    expect(await screen.findByTestId('update-last-attempt')).toHaveTextContent(
      /1\.4\.0 was restored.*health check failed/,
    );
  });
});
