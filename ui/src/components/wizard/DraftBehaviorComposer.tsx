import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Checkbox } from '@mustardseednetworks/ui-shared/Checkbox';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { StatusPill } from '@mustardseednetworks/ui-shared/StatusPill';
import { Activity, Plus, Save, Trash2 } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  type DraftBehaviorPhase,
  type DraftBehaviorTimeline,
  replaceScenarioDraftBehaviors,
  type ScenarioDraft,
} from '../../api/library-client';
import { iconSizes } from '../../constants/sizes';
import { useActionFailure } from '../../hooks/useActionFailure';
import { ActionButton } from '../../ui/ActionButton';
import { ActionFailure } from '../../ui/ActionFailure';
import { SmallText } from '../../ui/Typography';
import { BehaviorPhaseActions } from './BehaviorPhaseActions';
import { validBehaviorRoams } from './behavior-roams';
import { type BehaviorSection, keyedSections, withoutPhase, withPhase } from './behavior-sections';
import { parseDraftBehaviorTimelines } from './behavior-timeline';
import { validBehaviorTimelines } from './behavior-validation';
import { parseDraftTopology } from './draft-topology';

interface DraftBehaviorComposerProps {
  draft: ScenarioDraft;
  onDraftUpdate: (draft: ScenarioDraft) => void;
  onBusyChange: (busy: boolean) => void;
}

function milliseconds(seconds: string) {
  return Math.round(Number(seconds) * 1000);
}

function seconds(value: number) {
  return String(value / 1000);
}

export function DraftBehaviorComposer({
  draft,
  onDraftUpdate,
  onBusyChange,
}: DraftBehaviorComposerProps) {
  const { t } = useTranslation('pages');
  const { t: tDevices } = useTranslation('devices');
  const topology = useMemo(() => parseDraftTopology(draft.content), [draft.content]);
  const dhcpDevices = topology.devices
    .filter((device) => device.protocols.includes('DHCP'))
    .map((device) => device.name);
  // Read once: only this form's own save changes the draft while it is open, and
  // reading that back would drop what was typed since.
  const [sections, setSections] = useState<BehaviorSection[]>(() =>
    keyedSections(parseDraftBehaviorTimelines(draft.content)),
  );
  const timelines = useMemo(() => sections.map((section) => section.timeline), [sections]);
  const [saved, setSaved] = useState(timelines);
  const dirty = JSON.stringify(timelines) !== JSON.stringify(saved);
  const [busy, setBusy] = useState(false);
  // Why the daemon refused the last save; kept until the timelines are edited.
  const failure = useActionFailure([timelines]);

  const deviceOptions = topology.devices.map((device) => ({
    value: device.name,
    label: device.name,
  }));
  // Prefer an interface-backed traffic seed; device faults also work on hosts
  // without authored interfaces.
  const seedDevice = topology.devices.find(
    (device) => (topology.interfaces[device.name] ?? []).length > 0,
  );
  const firstDevice = seedDevice?.name ?? topology.devices[0]?.name ?? '';
  const firstInterface = firstDevice ? (topology.interfaces[firstDevice]?.[0]?.name ?? '') : '';
  const interfaceOptions = (device: string) =>
    (topology.interfaces[device] ?? []).map((iface) => ({ value: iface.name, label: iface.name }));

  const updateTimeline = (
    index: number,
    update: (current: DraftBehaviorTimeline) => DraftBehaviorTimeline,
  ) =>
    setSections((current) =>
      current.map((section, item) =>
        item === index ? { ...section, timeline: update(section.timeline) } : section,
      ),
    );

  const updatePhase = (
    timelineIndex: number,
    phaseIndex: number,
    update: (current: DraftBehaviorPhase) => DraftBehaviorPhase,
  ) =>
    updateTimeline(timelineIndex, (timeline) => ({
      ...timeline,
      phases: timeline.phases.map((phase, item) => (item === phaseIndex ? update(phase) : phase)),
    }));

  const addPhase = (timelineIndex: number) => {
    const phaseId = crypto.randomUUID();
    setSections((current) =>
      current.map((section, item) =>
        item === timelineIndex
          ? withPhase(
              section,
              {
                name: t('newSimWizard.behaviors.defaultPhase'),
                startOffsetMs: section.timeline.phases.reduce(
                  (end, phase) => Math.max(end, phase.startOffsetMs + phase.durationMs),
                  0,
                ),
                durationMs: 30_000,
                reset: true,
                traffic: [],
                faults: [],
                actions: [],
                roams: [],
              },
              phaseId,
            )
          : section,
      ),
    );
  };

  const addTimeline = () => {
    const added = keyedSections([
      {
        name: t('newSimWizard.behaviors.defaultTimeline'),
        startOffsetMs: 0,
        repeatCount: 1,
        phases: [
          {
            name: t('newSimWizard.behaviors.defaultPhase'),
            startOffsetMs: 0,
            durationMs: 30_000,
            reset: true,
            traffic: firstInterface
              ? [{ device: firstDevice, interface: firstInterface, utilization: 75 }]
              : [],
            faults: [],
            actions: [],
            roams: [],
          },
        ],
      },
    ]);
    setSections((current) => [...current, ...added]);
  };

  const valid =
    validBehaviorTimelines(timelines) &&
    timelines.every((timeline) =>
      timeline.phases.every(
        (phase) =>
          phase.faults.every(
            (fault) => fault.type !== 'duplicate_dhcp_offer' || dhcpDevices.includes(fault.device),
          ) &&
          phase.actions.every((action) =>
            topology.deviceActions[action.device]?.includes(action.type),
          ) &&
          validBehaviorRoams(topology.wifi, phase.roams),
      ),
    );

  const save = async () => {
    setBusy(true);
    onBusyChange(true);
    failure.clear();
    try {
      const updated = await replaceScenarioDraftBehaviors(draft.name, draft.revision, timelines);
      setSaved(timelines);
      onDraftUpdate(updated);
    } catch (error) {
      failure.fail(error);
    } finally {
      setBusy(false);
      onBusyChange(false);
    }
  };

  return (
    <div className="stack" data-testid="behavior-composer">
      <ActionFailure error={failure.error} data-testid="behavior-save-error" />
      <div className="flex flex-wrap items-center justify-between gap-default">
        <SmallText className="text-text-muted">{t('newSimWizard.behaviors.help')}</SmallText>
        <ActionButton
          variant="secondary"
          icon={<Plus className={iconSizes.md} />}
          disabled={busy || !firstDevice}
          title={!firstDevice ? t('newSimWizard.behaviors.needsDevice') : undefined}
          onClick={addTimeline}
          data-testid="add-timeline"
        >
          {t('newSimWizard.behaviors.addTimeline')}
        </ActionButton>
      </div>

      {timelines.length === 0 && (
        <div className="rounded-lg border border-dashed border-surface-border p-6 text-center">
          <Activity className={`${iconSizes.xl} mx-auto text-brand-accent`} />
          <SmallText className="mt-tight text-text-muted">
            {t('newSimWizard.behaviors.empty')}
          </SmallText>
          {!firstDevice && (
            <SmallText className="mt-tight block text-text-muted">
              {t('newSimWizard.behaviors.needsDevice')}
            </SmallText>
          )}
        </div>
      )}

      {sections.map(({ id, phaseIds, timeline }, timelineIndex) => (
        <section
          key={id}
          className="stack rounded-lg border border-surface-border bg-surface-base/40 p-4"
        >
          <div className="grid gap-default md:grid-cols-[2fr_1fr_1fr_auto] md:items-end">
            <FormField label={t('newSimWizard.behaviors.timelineName')}>
              {(control) => (
                <Input
                  {...control}
                  value={timeline.name}
                  onChange={(event) =>
                    updateTimeline(timelineIndex, (current) => ({
                      ...current,
                      name: event.target.value,
                    }))
                  }
                />
              )}
            </FormField>
            <FormField label={t('newSimWizard.behaviors.startsAfter')}>
              {(control) => (
                <Input
                  {...control}
                  type="number"
                  min={0}
                  step="0.1"
                  value={seconds(timeline.startOffsetMs)}
                  onChange={(event) =>
                    updateTimeline(timelineIndex, (current) => ({
                      ...current,
                      startOffsetMs: milliseconds(event.target.value),
                    }))
                  }
                />
              )}
            </FormField>
            <FormField label={t('newSimWizard.behaviors.repetitions')}>
              {(control) => (
                <Input
                  {...control}
                  type="number"
                  min={1}
                  max={1000}
                  value={timeline.repeatCount}
                  onChange={(event) =>
                    updateTimeline(timelineIndex, (current) => ({
                      ...current,
                      repeatCount: Number(event.target.value),
                    }))
                  }
                />
              )}
            </FormField>
            <Button
              variant="destructive"
              aria-label={t('newSimWizard.behaviors.removeTimeline')}
              onClick={() =>
                setSections((current) => current.filter((_, item) => item !== timelineIndex))
              }
            >
              <Trash2 className={iconSizes.md} />
            </Button>
          </div>

          {timeline.phases.map((phase, phaseIndex) => (
            <div
              key={phaseIds[phaseIndex]}
              className="stack border-l-2 border-brand-primary/40 pl-4"
            >
              <div className="grid gap-default md:grid-cols-4">
                <FormField label={t('newSimWizard.behaviors.phaseName')}>
                  {(control) => (
                    <Input
                      {...control}
                      value={phase.name}
                      onChange={(event) =>
                        updatePhase(timelineIndex, phaseIndex, (current) => ({
                          ...current,
                          name: event.target.value,
                        }))
                      }
                    />
                  )}
                </FormField>
                <FormField label={t('newSimWizard.behaviors.phaseOffset')}>
                  {(control) => (
                    <Input
                      {...control}
                      type="number"
                      min={0}
                      step="0.1"
                      value={seconds(phase.startOffsetMs)}
                      onChange={(event) =>
                        updatePhase(timelineIndex, phaseIndex, (current) => ({
                          ...current,
                          startOffsetMs: milliseconds(event.target.value),
                        }))
                      }
                    />
                  )}
                </FormField>
                <FormField label={t('newSimWizard.behaviors.duration')}>
                  {(control) => (
                    <Input
                      {...control}
                      type="number"
                      min={0.1}
                      step="0.1"
                      value={seconds(phase.durationMs)}
                      onChange={(event) =>
                        updatePhase(timelineIndex, phaseIndex, (current) => ({
                          ...current,
                          durationMs: milliseconds(event.target.value),
                        }))
                      }
                    />
                  )}
                </FormField>
                <div className="flex items-end justify-between gap-default">
                  <Checkbox
                    label={t('newSimWizard.behaviors.reset')}
                    checked={phase.reset}
                    onChange={(reset) =>
                      updatePhase(timelineIndex, phaseIndex, (current) => ({
                        ...current,
                        reset,
                      }))
                    }
                  />
                  <Button
                    variant="destructive"
                    aria-label={t('newSimWizard.behaviors.removePhase')}
                    onClick={() =>
                      setSections((current) =>
                        current.map((section, item) =>
                          item === timelineIndex ? withoutPhase(section, phaseIndex) : section,
                        ),
                      )
                    }
                  >
                    <Trash2 className={iconSizes.md} />
                  </Button>
                </div>
              </div>

              <BehaviorPhaseActions
                dhcpDevices={dhcpDevices}
                phase={phase}
                deviceOptions={deviceOptions}
                deviceActions={topology.deviceActions}
                wifi={topology.wifi}
                interfaceOptions={interfaceOptions}
                firstDevice={firstDevice}
                firstInterface={firstInterface}
                onChange={(next) => updatePhase(timelineIndex, phaseIndex, () => next)}
              />
            </div>
          ))}

          <Button variant="secondary" size="sm" onClick={() => addPhase(timelineIndex)}>
            {t('newSimWizard.behaviors.addPhase')}
          </Button>
        </section>
      ))}

      <div className="flex items-center gap-default">
        <ActionButton
          variant="primary"
          action="edit"
          icon={<Save className={iconSizes.md} />}
          disabled={busy || !valid || timelines.length === 0}
          loading={busy}
          data-testid="save-behaviors"
          onClick={() => void save()}
        >
          {t('newSimWizard.behaviors.save')}
        </ActionButton>
        {dirty && (
          <StatusPill
            tone="warning"
            label={tDevices('editor.header.unsavedBadge')}
            data-testid="behaviors-unsaved"
          />
        )}
      </div>
    </div>
  );
}
