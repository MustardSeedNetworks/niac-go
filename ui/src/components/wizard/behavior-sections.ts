import type { DraftBehaviorPhase, DraftBehaviorTimeline } from '../../api/behavior-timeline-types';

// A timeline as the composer holds it: the authored timeline plus a React key
// for it and for each of its phases. A name or an index cannot be the key: a
// name changes on every keystroke, remounting the section under the cursor, and
// an index moves when a section above is removed. The ids never reach the
// daemon, which decodes the request strictly; save sends only `timeline`.
export interface BehaviorSection {
  id: string;
  phaseIds: string[];
  timeline: DraftBehaviorTimeline;
}

export const keyedSections = (timelines: DraftBehaviorTimeline[]): BehaviorSection[] =>
  timelines.map((timeline) => ({
    id: crypto.randomUUID(),
    phaseIds: timeline.phases.map(() => crypto.randomUUID()),
    timeline,
  }));

// The new phase's id comes from the caller, outside any state updater, so the
// updater stays pure when React runs it twice.
export const withPhase = (
  section: BehaviorSection,
  phase: DraftBehaviorPhase,
  phaseId: string,
): BehaviorSection => ({
  id: section.id,
  phaseIds: [...section.phaseIds, phaseId],
  timeline: { ...section.timeline, phases: [...section.timeline.phases, phase] },
});

export const withoutPhase = (section: BehaviorSection, index: number): BehaviorSection => ({
  id: section.id,
  phaseIds: section.phaseIds.filter((_, item) => item !== index),
  timeline: {
    ...section.timeline,
    phases: section.timeline.phases.filter((_, item) => item !== index),
  },
});

// The ids that rows had before, for rows that come back from the daemon: by name
// first, because rows above may have been added or removed, then by place.
function keptIds(names: string[], before: { id: string; name: string }[]): string[] {
  const left = new Map(before.map((row, index) => [index, row]));
  const take = (match: (row: { name: string }, index: number) => boolean) => {
    const found = [...left].find(([index, row]) => match(row, index));
    if (found) left.delete(found[0]);
    return found?.[1].id;
  };
  const byName = names.map((name) => take((row) => row.name === name));
  return byName.map(
    (id, place) => id ?? take((_, index) => index === place) ?? crypto.randomUUID(),
  );
}

/** Timelines the daemon answered, under the keys their fields already have. */
export function rekeyed(
  timelines: DraftBehaviorTimeline[],
  before: BehaviorSection[],
): BehaviorSection[] {
  const ids = keptIds(
    timelines.map((timeline) => timeline.name),
    before.map(({ id, timeline }) => ({ id, name: timeline.name })),
  );
  return keyedSections(timelines).map((section, index) => {
    const id = ids[index] ?? section.id;
    const known = before.find((candidate) => candidate.id === id);
    if (!known) return section;
    return {
      id,
      phaseIds: keptIds(
        section.timeline.phases.map((phase) => phase.name),
        known.timeline.phases.map((phase, place) => ({
          id: known.phaseIds[place] ?? crypto.randomUUID(),
          name: phase.name,
        })),
      ),
      timeline: section.timeline,
    };
  });
}
