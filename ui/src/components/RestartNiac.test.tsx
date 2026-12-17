import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/errors';
import '../i18n';
import { RestartNiac } from './RestartNiac';
import { RestartProgress } from './RestartProgress';

const restartNiac = vi.fn();
const probeVersion = vi.fn<(signal: AbortSignal) => Promise<Response>>();
/** What /__version answers: a daemon's startedAt, or nothing (null) mid-restart. */
const answers = (...startedAts: (string | null)[]) => {
  for (const startedAt of startedAts) {
    probeVersion.mockImplementationOnce(() =>
      startedAt === null
        ? Promise.reject(new TypeError('Load failed'))
        : Promise.resolve(Response.json({ startedAt })),
    );
  }
};
const scope = vi.hoisted(() => ({ isAdmin: true }));
vi.mock('../api/restart', () => ({
  restartNiac: (password: string) => restartNiac(password),
  probeVersion: (signal: AbortSignal) => probeVersion(signal),
}));
vi.mock('../contexts/ScopeContext', () => ({ useScope: () => scope }));

const password = 'correct horse battery staple 42';

describe('RestartNiac', () => {
  beforeEach(() => {
    restartNiac.mockReset();
    scope.isAdmin = true;
  });

  it('says restarting signs everyone out and confirms with the password', async () => {
    const user = userEvent.setup();
    restartNiac.mockResolvedValue(undefined);
    render(<RestartNiac />);

    await user.click(screen.getByTestId('restart-niac-open'));
    expect(screen.getByTestId('restart-niac-warning')).toHaveTextContent(
      'Restarting signs everyone out, including you.',
    );
    expect(screen.getByTestId('restart-niac-confirm')).toBeDisabled();
    await user.type(screen.getByTestId('step-up-password'), `${password}{Enter}`);
    await waitFor(() => expect(restartNiac).toHaveBeenCalledWith(password));
  });

  it('keeps the dialog open with a wrong password on the field and the field cleared', async () => {
    const user = userEvent.setup();
    restartNiac.mockRejectedValue(
      new ApiError(
        'That password is not correct.',
        403,
        'permission_denied',
        [],
        undefined,
        'Re-enter it.',
        'password',
      ),
    );
    render(<RestartNiac />);
    await user.click(screen.getByTestId('restart-niac-open'));
    await user.type(screen.getByTestId('step-up-password'), password);
    await user.click(screen.getByTestId('restart-niac-confirm'));

    await waitFor(() => expect(screen.getByTestId('step-up-password')).toHaveValue(''));
    expect(screen.getByTestId('step-up-password')).toHaveAccessibleDescription(
      /That password is not correct\./,
    );
    expect(screen.queryByTestId('restart-niac-error')).toBeNull();
  });

  it('offers no restart to anyone but an administrator', () => {
    scope.isAdmin = false;
    render(<RestartNiac />);
    expect(screen.queryByTestId('restart-niac-open')).toBeNull();
    expect(screen.getByTestId('restart-niac-admin-only')).toBeVisible();
  });
});

describe('RestartProgress', () => {
  beforeEach(() => probeVersion.mockReset());

  it('waits through the restart and goes to sign-in once a new daemon answers', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      // The old daemon, still draining; then nothing answers; then the new one.
      answers('2026-12-09T12:00:00Z', null, '2026-12-09T12:00:09Z');
      const onBack = vi.fn();
      render(<RestartProgress since="2026-12-09T12:00:00Z" onBack={onBack} />);

      expect(screen.getByTestId('restart-progress-status')).toHaveTextContent('NIAC is restarting');
      await act(async () => {
        await vi.advanceTimersByTimeAsync(3000);
      });
      expect(onBack).toHaveBeenCalledTimes(1);
      expect(probeVersion).toHaveBeenCalledTimes(3);
    } finally {
      vi.useRealTimers();
    }
  });

  it('says what to check when NIAC does not come back', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      probeVersion.mockImplementation(() => Promise.resolve(new Response(null, { status: 503 })));
      render(<RestartProgress since="2026-12-09T12:00:00Z" onBack={vi.fn()} />);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(121_000);
      });
      expect(screen.getByTestId('restart-progress-slow')).toHaveTextContent(
        'NIAC has not come back after 2 minutes.',
      );
      expect(screen.getByTestId('restart-progress-keep-waiting')).toBeVisible();
    } finally {
      vi.useRealTimers();
    }
  });
});
