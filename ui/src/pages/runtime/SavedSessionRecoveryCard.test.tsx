import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../api/errors';
import type { SimulationRecovery } from '../../api/types';
import '../../i18n';
import { renderWithToasts } from '@mustardseednetworks/ui-shared/test/renderWithToasts';
import { SavedSessionRecoveryCard } from './SavedSessionRecoveryCard';

const forgetSavedSession =
  vi.fn<(sessionId: string, discard: boolean) => Promise<{ status: string }>>();
const fetchSimulationUnsaved = vi.fn<(sessionId: string) => Promise<{ unsaved: boolean }>>();
const saveSessionScenario = vi.fn<(name: string, sessionId: string) => Promise<void>>();
vi.mock('../../api/client', () => ({
  forgetSavedSession: (sessionId: string, discard: boolean) =>
    forgetSavedSession(sessionId, discard),
  fetchSimulationUnsaved: (sessionId: string) => fetchSimulationUnsaved(sessionId),
}));
vi.mock('../../api/library-client', () => ({
  saveSessionScenario: (name: string, sessionId: string) => saveSessionScenario(name, sessionId),
}));

let permission: { disabled: boolean; title?: string } = { disabled: false };
vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => permission,
}));

const failed: SimulationRecovery = {
  state: 'failed',
  message: 'Recovery failed: session "modern": interface does not exist: en16.',
  attemptedAt: '2026-11-27T13:36:07Z',
  failed: [
    { sessionId: 'modern', interface: 'en16', reason: 'interface does not exist: en16' },
    { sessionId: 'clinic', interface: 'en17', reason: 'interface does not exist: en17' },
  ],
};

describe('SavedSessionRecoveryCard', () => {
  beforeEach(() => {
    forgetSavedSession.mockReset();
    fetchSimulationUnsaved.mockReset().mockResolvedValue({ unsaved: false });
    saveSessionScenario.mockReset().mockResolvedValue();
    permission = { disabled: false };
  });

  it.each([
    ['recovered', { ...failed, state: 'recovered' as const }],
    ['failed without per-session detail', { ...failed, failed: [] }],
    ['failed with the field absent', { state: 'failed' as const, message: 'x', attemptedAt: 'x' }],
  ])('renders nothing for %s', (_label, recovery) => {
    renderWithToasts(<SavedSessionRecoveryCard recovery={recovery} onForgotten={vi.fn()} />);
    expect(screen.queryByTestId('saved-session-recovery-card')).not.toBeInTheDocument();
  });

  it('names every failed session with its reason', () => {
    renderWithToasts(<SavedSessionRecoveryCard recovery={failed} onForgotten={vi.fn()} />);
    expect(screen.getByTestId('saved-session-modern')).toHaveTextContent('modern on en16');
    expect(screen.getByTestId('saved-session-modern')).toHaveTextContent(
      'interface does not exist: en16',
    );
    expect(screen.getByTestId('saved-session-clinic')).toHaveTextContent('clinic on en17');
  });

  it('forgets only after the confirmation, then reloads the status', async () => {
    const user = userEvent.setup();
    const onForgotten = vi.fn();
    forgetSavedSession.mockResolvedValue({ status: 'forgotten' });
    renderWithToasts(<SavedSessionRecoveryCard recovery={failed} onForgotten={onForgotten} />);

    await user.click(screen.getByTestId('forget-saved-session-modern'));
    expect(forgetSavedSession).not.toHaveBeenCalled();
    await user.click(await screen.findByRole('button', { name: 'Forget' }));

    await waitFor(() =>
      expect(forgetSavedSession).toHaveBeenCalledExactlyOnceWith('modern', false),
    );
    await waitFor(() => expect(onForgotten).toHaveBeenCalledOnce());
  });

  it('offers to save a scenario that is saved nowhere, and forgets it after that', async () => {
    const user = userEvent.setup();
    const onForgotten = vi.fn();
    fetchSimulationUnsaved.mockResolvedValue({ unsaved: true });
    forgetSavedSession.mockResolvedValue({ status: 'forgotten' });
    renderWithToasts(<SavedSessionRecoveryCard recovery={failed} onForgotten={onForgotten} />);

    await user.click(screen.getByTestId('forget-saved-session-modern'));
    const dialog = await screen.findByRole('dialog', {
      name: 'Save this scenario before you forget it?',
    });
    await user.type(within(dialog).getByLabelText('Scenario name'), 'kept');
    await user.click(within(dialog).getByRole('button', { name: 'Save and forget' }));

    await waitFor(() => expect(onForgotten).toHaveBeenCalledOnce());
    expect(saveSessionScenario).toHaveBeenCalledExactlyOnceWith('kept', 'modern');
    expect(forgetSavedSession).toHaveBeenCalledExactlyOnceWith('modern', false);
  });

  it('cancel leaves the session alone', async () => {
    const user = userEvent.setup();
    renderWithToasts(<SavedSessionRecoveryCard recovery={failed} onForgotten={vi.fn()} />);

    await user.click(screen.getByTestId('forget-saved-session-modern'));
    await user.click(await screen.findByRole('button', { name: /^cancel$/i }));

    expect(forgetSavedSession).not.toHaveBeenCalled();
  });

  it('shows why the daemon refused beside the list, keeps it, and does not reload', async () => {
    const user = userEvent.setup();
    const onForgotten = vi.fn();
    forgetSavedSession.mockRejectedValue(
      new ApiError(
        'admin scope required',
        403,
        'permission_denied',
        [],
        'REQ-7',
        'Sign in with an admin token.',
      ),
    );
    renderWithToasts(<SavedSessionRecoveryCard recovery={failed} onForgotten={onForgotten} />);

    await user.click(screen.getByTestId('forget-saved-session-modern'));
    await user.click(await screen.findByRole('button', { name: 'Forget' }));

    const shown = await screen.findByTestId('forget-saved-session-error');
    expect(shown).toHaveTextContent('admin scope required');
    expect(within(shown).getByTestId('action-error-hint')).toHaveTextContent(
      'Sign in with an admin token.',
    );
    expect(within(shown).getByTestId('action-error-request-id')).toHaveTextContent('REQ-7');
    expect(onForgotten).not.toHaveBeenCalled();
  });

  it('does not offer the action below admin scope', async () => {
    const user = userEvent.setup();
    permission = { disabled: true, title: 'Requires an admin token' };
    renderWithToasts(<SavedSessionRecoveryCard recovery={failed} onForgotten={vi.fn()} />);

    await user.click(screen.getByTestId('forget-saved-session-modern'));

    expect(forgetSavedSession).not.toHaveBeenCalled();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
});
