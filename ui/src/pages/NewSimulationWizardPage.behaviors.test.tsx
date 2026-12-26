import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { stringify } from 'yaml';
import type { DraftBehaviorTimeline } from '../api/behavior-timeline-types';
import { ApiError } from '../api/errors';
import type { ScenarioDraft } from '../api/library-client';
import '../i18n';
import { AppProvider } from '../contexts/AppContext';
import { MemoryDataRouter } from '../test/MemoryDataRouter';
import { NewSimulationWizardPage } from './NewSimulationWizardPage';

const replaceBehaviors =
  vi.fn<
    (name: string, revision: string, timelines: DraftBehaviorTimeline[]) => Promise<ScenarioDraft>
  >();

vi.mock('../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
  useScope: () => ({ isAdmin: true }),
}));
vi.mock('../api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/client')>()),
  fetchSimulationStatus: vi.fn().mockResolvedValue({ running: false, deviceCount: 0 }),
  fetchStats: vi.fn(),
  fetchDevices: vi.fn().mockResolvedValue([]),
  fetchHistory: vi.fn(),
  fetchNeighbors: vi.fn(),
  fetchVersion: vi.fn(),
  fetchErrorTypes: vi.fn(),
  fetchInterfaces: vi.fn(),
  fetchUsableInterfaces: vi.fn().mockResolvedValue({
    interfaces: [
      {
        name: 'lo0',
        description: '',
        addresses: [],
        approved: [],
        present: true,
        up: true,
        link: true,
      },
    ],
  }),
}));
vi.mock('../api/library-client', () => ({
  fetchLibraryNetworks: vi.fn().mockResolvedValue([]),
  createScenarioDraft: () => Promise.resolve(draftOf('revision-1', ['Rounds'])),
  deleteScenarioDraft: vi.fn().mockResolvedValue(undefined),
  replaceScenarioDraftBehaviors: (
    name: string,
    revision: string,
    timelines: DraftBehaviorTimeline[],
  ) => replaceBehaviors(name, revision, timelines),
}));
vi.mock('../components/config/YamlEditor', () => ({ YamlEditor: () => null }));
vi.mock('../components/wizard/DraftTopologyComposer', () => ({
  DraftTopologyComposer: () => <div data-testid="topology-composer" />,
}));
vi.mock('../components/wizard/ScenarioPackPicker', () => ({ ScenarioPackPicker: () => null }));

function draftOf(revision: string, names: string[], repeatCount = 1): ScenarioDraft {
  const content = stringify({
    devices: [{ name: 'ap', type: 'ap', snmp_agent: { community: 'demo' } }],
    behavior_timelines: names.map((name) => ({
      name,
      repeat_count: repeatCount,
      phases: [{ name: 'Restart', duration_ms: 1000, actions: [{ device: 'ap', type: 'reboot' }] }],
    })),
  });
  return {
    name: 'scenario-1',
    content,
    format: 'yaml',
    revision,
    modifiedAt: '2026-12-26T12:00:00Z',
    sizeBytes: content.length,
  };
}

const wrapper = ({ children }: { children: ReactNode }) => (
  <MemoryDataRouter>
    <Link to="/devices">Leave wizard</Link>
    <AppProvider>{children}</AppProvider>
  </MemoryDataRouter>
);

const repetitions = () => screen.getByLabelText('Repetitions');

async function editRepetitions(value: string) {
  const user = userEvent.setup();
  render(<NewSimulationWizardPage />, { wrapper });
  const interfaces = await screen.findByTestId('wizard-interface-select');
  await waitFor(() => expect(interfaces).toBeEnabled());
  await user.selectOptions(interfaces, 'lo0');
  await user.click(screen.getByTestId('wizard-start-empty'));
  await user.click(screen.getByTestId('wizard-next-button'));
  await user.click(await screen.findByTestId('wizard-view-behaviors'));
  await user.clear(repetitions());
  if (value) await user.type(repetitions(), value);
  return user;
}

const savedRepetitions = () => replaceBehaviors.mock.lastCall?.[2][0]?.repeatCount;

beforeEach(() => {
  replaceBehaviors.mockReset().mockImplementation((_name, _revision, timelines) =>
    Promise.resolve(
      draftOf(
        'revision-2',
        timelines.map((timeline) => timeline.name),
        timelines[0]?.repeatCount,
      ),
    ),
  );
});

describe('behaviors edited in the wizard', () => {
  it.each([
    ['Next', 'wizard-next-button'],
    ['Back', 'wizard-back-button'],
    ['another view', 'wizard-view-visual'],
  ])('are saved by %s', async (_, button) => {
    const user = await editRepetitions('3');
    await user.click(screen.getByTestId(button));

    await waitFor(() => expect(replaceBehaviors).toHaveBeenCalledOnce());
    expect(savedRepetitions()).toBe(3);
    await waitFor(() => expect(screen.queryByTestId('behavior-composer')).not.toBeInTheDocument());
  });

  it('keep the step open and say why when they are not complete', async () => {
    const user = await editRepetitions('');
    await user.click(screen.getByTestId('wizard-next-button'));

    expect(await screen.findByTestId('behavior-save-error')).toHaveTextContent(
      'A timeline is not complete, so nothing was saved.',
    );
    expect(repetitions()).toBeVisible();
    expect(replaceBehaviors).not.toHaveBeenCalled();
  });

  it('keep the step open and say why when the daemon refuses them', async () => {
    replaceBehaviors.mockRejectedValue(new ApiError('Someone else changed the draft', 409));
    const user = await editRepetitions('3');
    await user.click(screen.getByTestId('wizard-next-button'));

    expect(await screen.findByTestId('behavior-save-error')).toHaveTextContent(
      'Someone else changed the draft',
    );
    expect(repetitions()).toHaveValue(3);
  });

  it('are not left behind without a question', async () => {
    const user = await editRepetitions('3');
    await user.click(screen.getByRole('link', { name: 'Leave wizard' }));

    expect(await screen.findByRole('dialog', { name: 'Unsaved changes' })).toBeInTheDocument();
    await user.click(screen.getByTestId('unsaved-cancel'));
    expect(repetitions()).toHaveValue(3);
  });

  it('can all be removed', async () => {
    const user = await editRepetitions('3');
    await user.click(screen.getByRole('button', { name: 'Remove timeline' }));
    await user.click(screen.getByTestId('save-behaviors'));

    await waitFor(() => expect(replaceBehaviors).toHaveBeenCalledOnce());
    expect(replaceBehaviors.mock.lastCall?.[2]).toEqual([]);
  });

  it('keep their fields when the answer has another timeline above them', async () => {
    let answer: (draft: ScenarioDraft) => void = () => undefined;
    replaceBehaviors.mockReturnValue(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    const user = await editRepetitions('3');
    await user.click(screen.getByTestId('save-behaviors'));
    const field = repetitions();
    field.focus();
    await act(async () => answer(draftOf('revision-2', ['Night', 'Rounds'], 3)));

    expect(screen.getAllByLabelText('Repetitions')).toHaveLength(2);
    expect(field).toHaveFocus();
  });
});
