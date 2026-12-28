/** The stop of a running session whose scenario may be saved nowhere. */
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../api/errors';
import '../../i18n';
import { useEndSession } from '../../hooks/useEndSession';
import { EndSessionDialog } from './EndSessionDialog';

const fetchSimulationUnsaved = vi.fn<(sessionId?: string) => Promise<{ unsaved: boolean }>>();
const saveSessionScenario = vi.fn<(name: string, sessionId?: string) => Promise<void>>();
const end = vi.fn<(sessionId: string | undefined, discard: boolean) => Promise<void>>();
const onEnded = vi.fn();

vi.mock('../../api/client', () => ({
  fetchSimulationUnsaved: (sessionId?: string) => fetchSimulationUnsaved(sessionId),
}));
vi.mock('../../api/library-client', () => ({
  saveSessionScenario: (name: string, sessionId?: string) => saveSessionScenario(name, sessionId),
}));

const refused = new ApiError('not saved', 409, 'conflict', [], undefined, undefined, undefined, {
  code: 'stop_unsaved',
  values: { session: 'lab' },
});
const idOf = (id: string) => id;

function Harness() {
  const session = useEndSession({ idOf, end, refusal: 'stop_unsaved', onEnded });
  return (
    <>
      <button type="button" onClick={() => void session.request('lab')}>
        open
      </button>
      <EndSessionDialog
        kind="stop"
        pending={session.pending}
        title="Plain question"
        message="plain"
        confirmLabel="Plain stop"
        ending={session.ending}
        saveFailure={session.saveFailure}
        onConfirm={session.confirm}
        onCancel={session.cancel}
      />
      <p data-testid="failure">{session.failure.error?.message}</p>
    </>
  );
}

async function openDialog(unsaved: boolean) {
  const user = userEvent.setup();
  fetchSimulationUnsaved.mockResolvedValue({ unsaved });
  render(<Harness />);
  await user.click(screen.getByText('open'));
  await screen.findByRole('dialog');
  return user;
}

describe('EndSessionDialog', () => {
  beforeEach(() => {
    fetchSimulationUnsaved.mockReset();
    saveSessionScenario.mockReset().mockResolvedValue();
    end.mockReset().mockResolvedValue();
    onEnded.mockReset();
  });

  it('asks the plain question for a saved scenario', async () => {
    const user = await openDialog(false);
    expect(screen.queryByTestId('unsaved-scenario-dialog')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Plain stop' }));
    await waitFor(() => expect(onEnded).toHaveBeenCalledOnce());
    expect(end).toHaveBeenCalledExactlyOnceWith('lab', false);
  });

  it('saves first and then stops, without giving anything up', async () => {
    const user = await openDialog(true);
    expect(screen.getByTestId('unsaved-scenario-save')).toBeDisabled();
    end.mockImplementation(() => {
      expect(saveSessionScenario).toHaveBeenCalledExactlyOnceWith('kept', 'lab');
      return Promise.resolve();
    });
    await user.type(screen.getByLabelText('Scenario name'), ' kept ');
    await user.click(screen.getByRole('button', { name: 'Save and stop' }));
    await waitFor(() => expect(onEnded).toHaveBeenCalledOnce());
    expect(end).toHaveBeenCalledExactlyOnceWith('lab', false);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('does not stop when saving fails, and says why', async () => {
    const user = await openDialog(true);
    saveSessionScenario.mockRejectedValue(new ApiError('that name is taken', 409, 'conflict'));
    await user.type(screen.getByLabelText('Scenario name'), 'kept');
    await user.click(screen.getByRole('button', { name: 'Save and stop' }));
    expect(await screen.findByTestId('unsaved-scenario-error')).toHaveTextContent(
      'that name is taken',
    );
    expect(end).not.toHaveBeenCalled();
    expect(screen.getByTestId('unsaved-scenario-save')).toBeEnabled();
  });

  it('gives the scenario up only on that button', async () => {
    const user = await openDialog(true);
    await user.click(screen.getByRole('button', { name: 'Stop without saving' }));
    await waitFor(() => expect(onEnded).toHaveBeenCalledOnce());
    expect(end).toHaveBeenCalledExactlyOnceWith('lab', true);
    expect(saveSessionScenario).not.toHaveBeenCalled();
  });

  it('cancel changes nothing', async () => {
    const user = await openDialog(true);
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(end).not.toHaveBeenCalled();
    expect(saveSessionScenario).not.toHaveBeenCalled();
  });

  it('offers to save when the scenario became unsaved after the question', async () => {
    const user = await openDialog(false);
    end.mockRejectedValueOnce(refused);
    await user.click(screen.getByRole('button', { name: 'Plain stop' }));
    expect(await screen.findByTestId('unsaved-scenario-dialog')).not.toHaveTextContent(
      'changed after it was saved',
    );
    expect(end).toHaveBeenCalledExactlyOnceWith('lab', false);
    expect(onEnded).not.toHaveBeenCalled();
    expect(screen.getByTestId('failure')).toBeEmptyDOMElement();
  });

  it('says so when the scenario changed between saving and stopping', async () => {
    const user = await openDialog(true);
    end.mockRejectedValueOnce(refused);
    await user.type(screen.getByLabelText('Scenario name'), 'kept');
    await user.click(screen.getByRole('button', { name: 'Save and stop' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('changed after it was saved');
    expect(end).toHaveBeenCalledExactlyOnceWith('lab', false);
    expect(onEnded).not.toHaveBeenCalled();
  });

  it('closes and shows any other refusal', async () => {
    const user = await openDialog(true);
    end.mockRejectedValue(new ApiError('disk is gone', 500, 'internal'));
    await user.click(screen.getByRole('button', { name: 'Stop without saving' }));
    await waitFor(() => expect(screen.getByTestId('failure')).toHaveTextContent('disk is gone'));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('still asks when the check itself fails', async () => {
    const user = userEvent.setup();
    fetchSimulationUnsaved.mockRejectedValue(new Error('gone'));
    render(<Harness />);
    await user.click(screen.getByText('open'));
    await user.click(await screen.findByRole('button', { name: 'Plain stop' }));
    await waitFor(() => expect(end).toHaveBeenCalledExactlyOnceWith('lab', false));
  });
});
