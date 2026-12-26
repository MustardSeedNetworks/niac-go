// This isolated component fixture represents an authenticated operator.
vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
}));

import { act, fireEvent, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ScenarioDraft } from '../../api/library-client';
import '../../i18n';
import { renderWithToasts } from '@mustardseednetworks/ui-shared/test/renderWithToasts';
import { DraftBehaviorComposer } from './DraftBehaviorComposer';

const replaceScenarioDraftBehaviors = vi.hoisted(() => vi.fn());

vi.mock('../../api/library-client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api/library-client')>();
  return { ...actual, replaceScenarioDraftBehaviors };
});

const draft: ScenarioDraft = {
  name: 'campus-draft',
  content: `
devices:
  - name: access-1
    type: switch
    interfaces:
      - name: Gi1/0/1
        type: ethernet
        speed: 1000000000
`,
  format: 'yaml',
  revision: 'revision-1',
  modifiedAt: '2026-07-29T12:00:00Z',
  sizeBytes: 150,
};

/** Keeps the draft as the wizard does. */
function DraftHolder({ first }: { first: ScenarioDraft }) {
  const [current, setCurrent] = useState(first);
  return (
    <DraftBehaviorComposer draft={current} onDraftUpdate={setCurrent} onBusyChange={vi.fn()} />
  );
}

describe('DraftBehaviorComposer', () => {
  beforeEach(() => replaceScenarioDraftBehaviors.mockReset());

  it('builds and saves a deterministic traffic timeline', async () => {
    const user = userEvent.setup();
    const updated = { ...draft, revision: 'revision-2' };
    const onDraftUpdate = vi.fn();
    const onBusyChange = vi.fn();
    replaceScenarioDraftBehaviors.mockResolvedValue(updated);

    renderWithToasts(
      <DraftBehaviorComposer
        draft={draft}
        onDraftUpdate={onDraftUpdate}
        onBusyChange={onBusyChange}
      />,
    );

    await user.click(screen.getByRole('button', { name: 'Add timeline' }));
    await user.click(screen.getByTestId('save-behaviors'));

    await waitFor(() => expect(replaceScenarioDraftBehaviors).toHaveBeenCalledTimes(1));
    expect(replaceScenarioDraftBehaviors).toHaveBeenCalledWith('campus-draft', 'revision-1', [
      {
        name: 'Business day',
        startOffsetMs: 0,
        repeatCount: 1,
        phases: [
          {
            name: 'Busy period',
            startOffsetMs: 0,
            durationMs: 30000,
            reset: true,
            traffic: [{ device: 'access-1', interface: 'Gi1/0/1', utilization: 75 }],
            faults: [],
            actions: [],
            roams: [],
          },
        ],
      },
    ]);
    expect(onBusyChange.mock.calls).toEqual([[true], [false]]);
    expect(onDraftUpdate).toHaveBeenCalledWith(updated);
  });

  // #3320: sections were keyed on their own names, so the first keystroke
  // remounted the section and the rest of the name went nowhere.
  it('keeps focus while timeline and phase names are typed, and saves no ids', async () => {
    const user = userEvent.setup();
    replaceScenarioDraftBehaviors.mockResolvedValue(draft);
    renderWithToasts(
      <DraftBehaviorComposer draft={draft} onDraftUpdate={vi.fn()} onBusyChange={vi.fn()} />,
    );
    await user.click(screen.getByRole('button', { name: 'Add timeline' }));
    await user.click(screen.getByRole('button', { name: 'Add phase' }));
    const timelineName = screen.getByLabelText('Timeline name');
    await user.clear(timelineName);
    await user.type(timelineName, 'Night shift');
    expect(timelineName).toHaveFocus();
    const [firstPhase, secondPhase] = screen.getAllByLabelText('Phase name');
    if (!firstPhase || !secondPhase) throw new Error('expected two phases');
    await user.clear(secondPhase);
    await user.type(secondPhase, 'Backup window');
    expect(secondPhase).toHaveFocus();

    // Removing the first phase must leave the second phase's field (and its
    // typed name) in place rather than shifting another phase's state into it.
    const [removeFirstPhase] = screen.getAllByRole('button', { name: 'Remove phase' });
    if (!removeFirstPhase) throw new Error('expected a remove button');
    await user.click(removeFirstPhase);
    expect(screen.getAllByLabelText('Phase name')).toEqual([secondPhase]);
    // The added phase is empty; give it something to do so it can be saved.
    await user.click(screen.getByRole('button', { name: 'Add traffic' }));

    await user.click(screen.getByTestId('save-behaviors'));
    await waitFor(() => expect(replaceScenarioDraftBehaviors).toHaveBeenCalledTimes(1));
    const [, , timelines] = replaceScenarioDraftBehaviors.mock.calls[0] ?? [];
    expect(timelines).toEqual([
      expect.objectContaining({
        name: 'Night shift',
        phases: [expect.objectContaining({ name: 'Backup window' })],
      }),
    ]);
    expect(timelines[0]).not.toHaveProperty('id');
    expect(timelines[0]).not.toHaveProperty('phaseIds');
  });

  it('keeps what is typed while a save is on its way', async () => {
    const user = userEvent.setup();
    let answer: (draft: ScenarioDraft) => void = () => undefined;
    replaceScenarioDraftBehaviors.mockReturnValueOnce(
      new Promise<ScenarioDraft>((resolve) => {
        answer = resolve;
      }),
    );
    const saved = (repeatCount: number): ScenarioDraft => ({
      ...draft,
      revision: `revision-${repeatCount}`,
      content: `${draft.content}behavior_timelines:
  - name: Rounds
    repeat_count: ${repeatCount}
    phases:
      - name: Walk
        duration_ms: 30000
        traffic:
          - {device: access-1, interface: Gi1/0/1, utilization: 75}
`,
    });
    renderWithToasts(<DraftHolder first={saved(1)} />);
    const repetitions = screen.getByLabelText('Repetitions');
    expect(screen.queryByText('Unsaved Changes')).not.toBeInTheDocument();
    fireEvent.change(repetitions, { target: { value: '2' } });
    await user.click(screen.getByTestId('save-behaviors'));
    fireEvent.change(repetitions, { target: { value: '3' } });
    await act(async () => answer(saved(2)));

    expect(screen.getByLabelText('Repetitions')).toHaveValue(3);
    expect(screen.getByText('Unsaved Changes')).toBeInTheDocument();
    replaceScenarioDraftBehaviors.mockResolvedValueOnce(saved(3));
    await user.click(screen.getByTestId('save-behaviors'));
    await waitFor(() => expect(replaceScenarioDraftBehaviors).toHaveBeenCalledTimes(2));
    expect(replaceScenarioDraftBehaviors.mock.calls[1]).toEqual([
      'campus-draft',
      'revision-2',
      [expect.objectContaining({ repeatCount: 3 })],
    ]);
    await waitFor(() => expect(screen.queryByText('Unsaved Changes')).not.toBeInTheDocument());
  });
});

/**
 * Guards #1491.
 *
 * The gate asked whether the *first* device has an interface, not whether any
 * device does. The Start-empty seed puts `new-device` — a host with no
 * interfaces — at position 0, so on CT304 the step stayed disabled after two
 * switches with four interfaces each had been added and one of those interfaces
 * was already carrying a link the wizard itself created.
 *
 * The same two values seed the default phase's traffic entry, so the timeline
 * must also target the device that actually has the interface.
 */
const draftWithInterfacelessFirstDevice: ScenarioDraft = {
  ...draft,
  content: `
devices:
  - name: new-device
    type: host
    mac: "02:00:00:00:00:01"
  - name: UITEST-SW-A
    type: switch
    interfaces:
      - name: Ethernet1/1
        type: ethernet
        speed: 1000000000
`,
};

describe('DraftBehaviorComposer with an interfaceless first device', () => {
  beforeEach(() => replaceScenarioDraftBehaviors.mockReset());

  it('enables the step using a later device that has interfaces', async () => {
    renderWithToasts(
      <DraftBehaviorComposer
        draft={draftWithInterfacelessFirstDevice}
        onDraftUpdate={vi.fn()}
        onBusyChange={vi.fn()}
      />,
    );

    expect(screen.getByRole('button', { name: 'Add timeline' })).toBeEnabled();
  });

  it('seeds the default phase with the device that has the interface', async () => {
    const user = userEvent.setup();
    replaceScenarioDraftBehaviors.mockResolvedValue({
      ...draftWithInterfacelessFirstDevice,
      revision: 'revision-2',
    });

    renderWithToasts(
      <DraftBehaviorComposer
        draft={draftWithInterfacelessFirstDevice}
        onDraftUpdate={vi.fn()}
        onBusyChange={vi.fn()}
      />,
    );

    await user.click(screen.getByRole('button', { name: 'Add timeline' }));
    await user.click(screen.getByTestId('save-behaviors'));

    await waitFor(() => expect(replaceScenarioDraftBehaviors).toHaveBeenCalledTimes(1));
    const timelines = replaceScenarioDraftBehaviors.mock.calls[0]?.[2];
    expect(timelines?.[0]?.phases[0]?.traffic).toEqual([
      { device: 'UITEST-SW-A', interface: 'Ethernet1/1', utilization: 75 },
    ]);
  });

  it('allows a device-only timeline when no device has an interface', async () => {
    renderWithToasts(
      <DraftBehaviorComposer
        draft={{ ...draft, content: 'devices:\n  - name: new-device\n    type: host\n' }}
        onDraftUpdate={vi.fn()}
        onBusyChange={vi.fn()}
      />,
    );

    const user = userEvent.setup();
    expect(screen.getByRole('button', { name: 'Add timeline' })).toBeEnabled();
    await user.click(screen.getByRole('button', { name: 'Add timeline' }));
    await user.click(screen.getByRole('button', { name: 'Add device fault' }));
    expect(screen.getByRole('button', { name: 'Add traffic' })).toBeDisabled();
    expect(screen.getByTestId('save-behaviors')).toBeEnabled();
  });
});
