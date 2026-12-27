import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/errors';
import type { UpdateState } from '../api/update';
import '../i18n';
import { UpdateSettings } from './UpdateSettings';

const api = vi.hoisted(() => ({
  fetchUpdateState: vi.fn(),
  saveUpdateMode: vi.fn(),
  checkForUpdate: vi.fn(),
  installUpdate: vi.fn(),
  rollBackUpdate: vi.fn(),
  fetchUndoneLog: vi.fn(),
}));
const scope = vi.hoisted(() => ({ isAdmin: true }));
vi.mock('../api/update', () => api);
vi.mock('../contexts/ScopeContext', () => ({ useScope: () => scope }));

const password = 'correct horse battery staple 42';

const off: UpdateState = {
  settings: { mode: 'off', source: 'github' },
  availability: null,
  lastAttempt: null,
  cutShort: false,
  waiting: false,
  undone: null,
  requestPending: false,
  rollbackPending: false,
  rollback: null,
  runActive: false,
  updater: null,
};

const available: UpdateState = {
  settings: { mode: 'check', source: 'github' },
  availability: {
    checkedAt: '2026-12-14T10:00:00Z',
    running: '1.4.0',
    latest: '1.5.0',
    available: true,
    failed: false,
    notesUrl: 'https://github.com/MustardSeedNetworks/niac-go/releases/tag/v1.5.0',
  },
  lastAttempt: null,
  cutShort: false,
  waiting: false,
  undone: null,
  requestPending: false,
  rollbackPending: false,
  rollback: null,
  runActive: false,
  updater: null,
};

describe('UpdateSettings', () => {
  beforeEach(() => {
    for (const fn of Object.values(api)) fn.mockReset();
    scope.isAdmin = true;
  });

  it('shows the saved mode as one of three choices', async () => {
    api.fetchUpdateState.mockResolvedValue(available);
    render(<UpdateSettings />);

    expect(await screen.findByTestId('update-mode-check')).toBeChecked();
    expect(screen.getByTestId('update-mode-off')).not.toBeChecked();
    expect(screen.getByTestId('update-mode-automatic')).not.toBeChecked();
    expect(screen.getByTestId('update-mode')).toHaveTextContent('Install automatically');
  });

  it.each([
    ['off', 'check', true],
    ['off', 'automatic', true],
    ['check', 'automatic', false],
    ['automatic', 'check', false],
    ['check', 'off', false],
  ] as const)('from %s, choosing %s saves it (looks at once: %s)', async (from, to, looks) => {
    const user = userEvent.setup();
    const start: UpdateState = { ...available, settings: { mode: from, source: 'github' } };
    const saved: UpdateState = { ...available, settings: { mode: to, source: 'github' } };
    api.fetchUpdateState.mockResolvedValue(start);
    api.saveUpdateMode.mockResolvedValue(saved);
    api.checkForUpdate.mockResolvedValue(saved);
    render(<UpdateSettings />);

    await user.click(await screen.findByTestId(`update-mode-${to}`));
    await waitFor(() => expect(api.saveUpdateMode).toHaveBeenCalledWith(to));
    // Turning updates on looks at once rather than at the next 6-hour round.
    await waitFor(() => expect(api.checkForUpdate).toHaveBeenCalledTimes(looks ? 1 : 0));
    expect(await screen.findByTestId(`update-mode-${to}`)).toBeChecked();
  });

  it('turning updates off hides the notice and the check', async () => {
    const user = userEvent.setup();
    api.fetchUpdateState.mockResolvedValue(available);
    api.saveUpdateMode.mockResolvedValue({ ...off, availability: available.availability });
    render(<UpdateSettings />);

    await user.click(await screen.findByTestId('update-mode-off'));
    await waitFor(() => expect(screen.queryByTestId('update-notice')).toBeNull());
    expect(screen.queryByTestId('update-check-now')).toBeNull();
    expect(api.checkForUpdate).not.toHaveBeenCalled();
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

  const kept: UpdateState = {
    ...off,
    rollback: { version: '1.3.0', replacedBy: '1.4.0', at: '2026-12-13T03:10:00Z' },
  };

  it('rolls back after the password, and says what is lost', async () => {
    const user = userEvent.setup();
    api.fetchUpdateState.mockResolvedValue(kept);
    api.rollBackUpdate.mockResolvedValue({ ...kept, requestPending: true, rollbackPending: true });
    render(<UpdateSettings />);

    await user.click(await screen.findByTestId('update-rollback-open'));
    const warning = screen.getByTestId('update-rollback-warning');
    expect(warning).toHaveTextContent('everything saved since then is discarded');
    expect(warning).toHaveTextContent('the alert webhook included');
    expect(warning).toHaveTextContent('the run history');
    expect(warning).toHaveTextContent('Automatic updates skip 1.4.0');
    expect(warning).toHaveTextContent('Start a simulation you stopped for this again');
    expect(warning).toHaveTextContent('because it leaked, replace it again');
    expect(screen.getByTestId('update-rollback-confirm')).toBeDisabled();
    await user.type(screen.getByTestId('step-up-password'), `${password}{Enter}`);

    await waitFor(() => expect(api.rollBackUpdate).toHaveBeenCalledWith(password, '1.3.0'));
    expect(api.installUpdate).not.toHaveBeenCalled();
    expect(await screen.findByTestId('update-rollback-requested')).toBeVisible();
    expect(screen.queryByTestId('update-rollback-open')).toBeNull();
  });

  it('shows the version kept now when another update ran since the page was loaded', async () => {
    const user = userEvent.setup();
    api.fetchUpdateState.mockResolvedValueOnce(kept).mockResolvedValue({
      ...off,
      rollback: { version: '1.4.0', replacedBy: '1.5.0', at: '2026-12-14T03:10:00Z' },
    });
    api.rollBackUpdate.mockRejectedValue(
      new ApiError('NIAC would go back to 1.4.0 now, not the confirmed version.', 409, 'conflict'),
    );
    render(<UpdateSettings />);

    await user.click(await screen.findByTestId('update-rollback-open'));
    await user.type(screen.getByTestId('step-up-password'), `${password}{Enter}`);

    expect(await screen.findByTestId('update-error')).toHaveTextContent('go back to 1.4.0 now');
    expect(screen.queryByTestId('update-rollback-dialog')).toBeNull();
    await waitFor(() =>
      expect(screen.getByTestId('update-rollback-open')).toHaveTextContent('1.4.0'),
    );
  });

  it('offers the rollback only to an administrator, with no simulation or request', async () => {
    api.fetchUpdateState.mockResolvedValue({ ...kept, runActive: true });
    const running = render(<UpdateSettings />);
    expect(await screen.findByTestId('update-rollback-open')).toBeDisabled();
    expect(screen.getByTestId('update-rollback-run-active')).toBeVisible();
    running.unmount();

    api.fetchUpdateState.mockResolvedValue({ ...kept, requestPending: true });
    const pending = render(<UpdateSettings />);
    expect(await screen.findByTestId('update-rollback-open')).toBeDisabled();
    pending.unmount();

    scope.isAdmin = false;
    api.fetchUpdateState.mockResolvedValue(kept);
    const viewer = render(<UpdateSettings />);
    expect(await screen.findByTestId('update-rollback')).toBeVisible();
    expect(screen.queryByTestId('update-rollback-open')).toBeNull();
    viewer.unmount();

    api.fetchUpdateState.mockResolvedValue(off);
    render(<UpdateSettings />);
    await screen.findByTestId('update-mode');
    expect(screen.queryByTestId('update-rollback')).toBeNull();
  });

  it('does not take a pending rollback for an install', async () => {
    api.fetchUpdateState.mockResolvedValue({
      ...available,
      rollback: kept.rollback,
      requestPending: true,
      rollbackPending: true,
    });
    render(<UpdateSettings />);
    expect(await screen.findByTestId('update-rollback-requested')).toBeVisible();
    expect(screen.queryByTestId('update-requested')).toBeNull();
    expect(screen.getByTestId('update-install-open')).toBeDisabled();
  });

  it('offers no install or settings change to anyone but an administrator', async () => {
    scope.isAdmin = false;
    api.fetchUpdateState.mockResolvedValue(available);
    render(<UpdateSettings />);

    expect(await screen.findByTestId('update-notice')).toBeVisible();
    expect(screen.queryByTestId('update-install-open')).toBeNull();
    expect(screen.getByTestId('update-install-admin-only')).toBeVisible();
    for (const mode of ['off', 'check', 'automatic']) {
      expect(screen.getByTestId(`update-mode-${mode}`)).toBeDisabled();
    }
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

  it('tells anyone else that a check and an update failed, and who can see why', async () => {
    scope.isAdmin = false;
    api.fetchUpdateState.mockResolvedValue({
      ...available,
      settings: { mode: 'check', source: 'own' },
      availability: {
        checkedAt: '2026-12-14T10:00:00Z',
        running: '1.4.0',
        available: false,
        failed: true,
      },
      lastAttempt: {
        at: '2026-12-13T03:10:00Z',
        outcome: 'rolled_back',
        from: '1.4.0',
        to: '1.5.0',
        detailsHidden: true,
      },
    });
    render(<UpdateSettings />);
    expect(await screen.findByTestId('update-check-error')).toHaveTextContent(
      /^The last check failed\. An administrator can see the details\.$/,
    );
    expect(screen.queryByTestId('update-up-to-date')).toBeNull();
    expect(screen.getByTestId('update-source')).toHaveTextContent(
      'Releases come from a mirror or folder set on the NIAC host.',
    );
    expect(screen.getByTestId('update-last-attempt')).toHaveTextContent(
      /1\.4\.0 was restored.*\. An administrator can see the details\.$/,
    );
  });

  it('says that an update was cut off, and how to finish it', async () => {
    const lastAttempt = {
      at: '2026-12-13T03:10:00Z',
      outcome: 'unsettled' as const,
      from: '1.4.0',
      to: '1.5.0',
    };
    api.fetchUpdateState.mockResolvedValue({ ...available, lastAttempt, cutShort: true });
    const { unmount } = render(<UpdateSettings />);
    const notice = await screen.findByTestId('update-cut-short');
    expect(notice).toHaveTextContent('The update to 1.5.0 did not finish');
    expect(notice).toHaveTextContent('sudo niac update');
    unmount();

    api.fetchUpdateState.mockResolvedValue({ ...available, lastAttempt });
    render(<UpdateSettings />);
    await screen.findByTestId('update-last-attempt');
    expect(screen.queryByTestId('update-cut-short')).toBeNull();
  });

  it('shows an attempt that failed before it knew the release', async () => {
    api.fetchUpdateState.mockResolvedValue({
      ...available,
      lastAttempt: {
        at: '2026-12-13T03:10:00Z',
        outcome: 'failed',
        from: '1.4.0',
        cause: 'failed',
        error: 'the release source did not answer',
      },
    });
    render(<UpdateSettings />);
    expect(await screen.findByTestId('update-last-attempt')).toHaveTextContent(
      /the release source did not answer$/,
    );
  });

  it.each([
    [
      'why it waits',
      { error: 'planted-tool holds the lock' },
      / anything\. planted-tool holds the lock$/,
    ],
    [
      'who can see why',
      { detailsHidden: true },
      / anything\. An administrator can see the details\.$/,
    ],
  ])('says that an update waits, and %s', async (_, reason, end) => {
    api.fetchUpdateState.mockResolvedValue({
      ...available,
      waiting: true,
      lastAttempt: {
        at: '2026-12-13T03:10:00Z',
        outcome: 'unsettled',
        from: '1.4.0',
        to: '1.5.0',
        ...reason,
      },
    });
    render(<UpdateSettings />);
    const note = await screen.findByTestId('update-last-attempt');
    expect(note).toHaveTextContent(/^The update to 1\.5\.0 is waiting and goes on by itself\./);
    expect(note).toHaveTextContent(end);
    expect(note).not.toHaveTextContent('under way');
    expect(screen.queryByTestId('update-cut-short')).toBeNull();
  });

  it.each([
    ['reverted', /Rolled back from 1\.5\.0 to 1\.4\.0/],
    ['rollback_refused', /Roll back was refused/],
    ['held', /skipped the release an administrator rolled back/],
    ['unsettled', /An update to 1\.4\.0 is under way/],
  ] as const)('reports a %s attempt', async (outcome, text) => {
    api.fetchUpdateState.mockResolvedValue({
      ...available,
      lastAttempt: { at: '2026-12-13T03:10:00Z', outcome, from: '1.5.0', to: '1.4.0' },
    });
    render(<UpdateSettings />);
    expect(await screen.findByTestId('update-last-attempt')).toHaveTextContent(text);
  });

  const down = {
    missing: { state: 'missing', name: 'niac-update.path' },
    off: { state: 'off', name: 'niac-update.path', fix: 'sudo enable-it', shell: 'posix' },
    failed: {
      state: 'failed',
      name: 'NiAC Update',
      fix: 'schtasks /Run',
      log: 'schtasks /Query',
      shell: 'powershell-admin',
    },
  } as const;

  it.each([
    ['missing', /is missing \(niac-update\.path\)\. Install the newest NIAC package again/],
    ['off', /is switched off \(niac-update\.path\).*In a terminal.*sudo enable-it/],
    ['failed', /To see why:.*administrator.*schtasks \/Query.*start it again:.*schtasks \/Run/],
  ] as const)('says that the updater is %s, and what helps', async (which, text) => {
    api.fetchUpdateState.mockResolvedValue({ ...available, updater: down[which] });
    render(<UpdateSettings />);
    expect(await screen.findByTestId('updater-down')).toHaveTextContent(text);
    // It is asked anew at the next press, so nobody has to reload the page.
    expect(screen.getByTestId('update-install-open')).toBeEnabled();
  });

  it.each(['install', 'rollback'] as const)(
    'gives a refused %s one message, the notice',
    async (action) => {
      const user = userEvent.setup();
      const ready = { ...available, rollback: kept.rollback };
      api.fetchUpdateState
        .mockResolvedValueOnce(ready)
        .mockResolvedValue({ ...ready, updater: down.off });
      const call = action === 'install' ? api.installUpdate : api.rollBackUpdate;
      call.mockRejectedValue(new ApiError('The updater is switched off', 409, 'conflict'));
      render(<UpdateSettings />);
      await user.click(await screen.findByTestId(`update-${action}-open`));
      await user.type(screen.getByLabelText(/password/i), password);
      await user.click(screen.getByTestId(`update-${action}-confirm`));

      expect(await screen.findByTestId('updater-down')).toBeVisible();
      expect(screen.queryByTestId(`update-${action}-dialog`)).toBeNull();
      expect(screen.queryByText('The updater is switched off')).toBeNull();
    },
  );

  it('shows the refusal, and why the state behind it is not known', async () => {
    const user = userEvent.setup();
    api.fetchUpdateState
      .mockResolvedValueOnce(available)
      .mockRejectedValue(new ApiError('No connection to NIAC', 503, 'unavailable'));
    api.installUpdate.mockRejectedValue(new ApiError('Another update runs', 409, 'conflict'));
    render(<UpdateSettings />);
    await user.click(await screen.findByTestId('update-install-open'));
    await user.type(screen.getByLabelText(/password/i), password);
    await user.click(screen.getByTestId('update-install-confirm'));

    expect(await screen.findByText('Another update runs')).toBeVisible();
    expect(screen.getByText('No connection to NIAC')).toBeInTheDocument();
  });

  it('does not bother anyone who has nothing to install, or may not', async () => {
    api.fetchUpdateState.mockResolvedValue({ ...off, updater: down.off });
    const { unmount } = render(<UpdateSettings />);
    await screen.findByTestId('update-mode');
    expect(screen.queryByTestId('updater-down')).toBeNull();
    unmount();

    scope.isAdmin = false;
    api.fetchUpdateState.mockResolvedValue({ ...available, updater: { state: 'unavailable' } });
    render(<UpdateSettings />);
    expect(await screen.findByTestId('updater-down')).toHaveTextContent(
      /Updates cannot be installed.*An administrator can see the reason here\.$/,
    );
  });

  const undone = {
    version: '1.5.0',
    at: '2026-12-14T03:10:00Z',
    cause: 'failed',
    held: true,
  } as const;
  const automatic: UpdateState = {
    ...available,
    settings: { mode: 'automatic', source: 'github' },
    undone,
  };

  it.each([
    ['start_limit', /there are many files.*Install it by hand/],
    ['start_silent', /stopped getting on while it updated its files/],
    ['cut_short', /cut off before 1\.5\.0 was running/],
    ['no_room', /1\.5\.0 changed no data/],
    ['failed', /did not start as it should/],
  ] as const)('says why an update was undone: %s', async (cause, text) => {
    api.fetchUpdateState.mockResolvedValue({ ...automatic, undone: { ...undone, cause } });
    api.fetchUndoneLog.mockResolvedValue([]);
    render(<UpdateSettings />);
    expect(await screen.findByTestId('undone-update-cause')).toHaveTextContent(text);
  });

  it.each([
    ['lasts until a newer release', {}, 'automatic', /until a newer release is out/],
    [
      'lasts until there is room',
      { cause: 'no_room', room: 1_500_000_000 },
      'automatic',
      /again once .* has 1\.4 GB free/,
    ],
    ['has a date', { until: '2026-12-21T03:10:00Z' }, 'automatic', /alone until .*2026/],
    ['is over', { held: false }, 'automatic', /next automatic update tries 1\.5\.0 again/],
    ['does not matter in Check', {}, 'check', /does not try 1\.5\.0 again by itself/],
  ] as const)('says what comes next when the hold %s', async (_name, over, mode, text) => {
    api.fetchUpdateState.mockResolvedValue({
      ...automatic,
      settings: { mode, source: 'github' },
      undone: { ...undone, ...over },
    });
    api.fetchUndoneLog.mockResolvedValue([]);
    render(<UpdateSettings />);
    expect(await screen.findByTestId('undone-update-next')).toHaveTextContent(text);
  });

  it('shows an administrator the log as text, and says the failure once', async () => {
    api.fetchUpdateState.mockResolvedValue({
      ...automatic,
      lastAttempt: { at: '2026-12-15T03:10:00Z', outcome: 'held', from: '1.4.0', to: '1.5.0' },
    });
    api.fetchUndoneLog.mockResolvedValue(['reading the networks', '<b>out of memory</b>']);
    render(<UpdateSettings />);

    const log = await screen.findByTestId('undone-update-log');
    expect(log).toHaveTextContent('reading the networks <b>out of memory</b>');
    expect(log.querySelector('b')).toBeNull();
    expect(screen.queryByTestId('update-last-attempt')).toBeNull();
    expect(screen.getByTestId('update-install-open')).toBeEnabled();
  });

  it.each([
    [4711, /\(process 4711\).*Stop that copy/],
    [undefined, /running on this computer, so its data.*Stop that copy/],
  ])(
    'names another copy that had the data, also beside an undone update: %s',
    async (process, text) => {
      api.fetchUpdateState.mockResolvedValue({
        ...automatic,
        lastAttempt: {
          at: '2026-12-15T03:10:00Z',
          outcome: 'failed',
          from: '1.4.0',
          to: '1.5.0',
          error: 'raw error',
          cause: 'in_use',
          process,
        },
      });
      api.fetchUndoneLog.mockResolvedValue([]);
      render(<UpdateSettings />);
      const attempt = await screen.findByTestId('update-last-attempt');
      expect(attempt).toHaveTextContent(text);
      expect(attempt).not.toHaveTextContent('raw error');
    },
  );

  it('gives anyone else the reason and does not ask for the log', async () => {
    scope.isAdmin = false;
    api.fetchUpdateState.mockResolvedValue(automatic);
    render(<UpdateSettings />);
    expect(await screen.findByTestId('undone-update-cause')).toBeInTheDocument();
    expect(api.fetchUndoneLog).not.toHaveBeenCalled();
  });

  it('says only what happened while updates are off', async () => {
    api.fetchUpdateState.mockResolvedValue({ ...off, undone: { ...undone, held: false } });
    api.fetchUndoneLog.mockResolvedValue([]);
    render(<UpdateSettings />);
    expect(await screen.findByTestId('undone-update-cause')).toBeInTheDocument();
    expect(screen.queryByTestId('undone-update-next')).toBeNull();
  });
});
