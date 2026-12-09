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
