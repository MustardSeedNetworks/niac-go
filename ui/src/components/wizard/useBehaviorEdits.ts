import { useCallback, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { replaceScenarioDraftBehaviors, type ScenarioDraft } from '../../api/library-client';
import { useActionFailure } from '../../hooks/useActionFailure';
import { useEdits } from '../../hooks/useEdits';
import { type BehaviorSection, keyedSections, rekeyed } from './behavior-sections';
import { parseDraftBehaviorTimelines } from './behavior-timeline';
import { behaviorsReady } from './behavior-validation';
import { parseDraftTopology } from './draft-topology';

export interface BehaviorEdits {
  sections: BehaviorSection[];
  change: (update: (sections: BehaviorSection[]) => BehaviorSection[]) => void;
  dirty: boolean;
  saving: boolean;
  /** Why the last save did not happen; kept until the timelines are edited. */
  failure: ReturnType<typeof useActionFailure>;
  /** Resolves false when edits stay unsaved. */
  save: () => Promise<boolean>;
  discard: () => void;
}

const sameSections = (a: BehaviorSection[], b: BehaviorSection[]) =>
  a === b ||
  JSON.stringify(a.map((section) => section.timeline)) ===
    JSON.stringify(b.map((section) => section.timeline));

/**
 * The timelines of a draft while somebody edits them. The wizard holds them, so
 * that its own buttons save them and nothing is lost when their view closes.
 */
export function useBehaviorEdits(
  draft: ScenarioDraft | null,
  onSaved: (draft: ScenarioDraft) => void,
): BehaviorEdits {
  const { t } = useTranslation('pages');
  const content = draft?.content ?? '';
  const edits = useEdits(
    useMemo(() => keyedSections(parseDraftBehaviorTimelines(content)), [content]),
    sameSections,
  );
  const { value: sections, dirty, saved } = edits;
  const timelines = useMemo(() => sections.map((section) => section.timeline), [sections]);
  const failure = useActionFailure([timelines]);
  const [saving, setSaving] = useState(false);

  const save = useCallback(async () => {
    if (!draft || !dirty) return true;
    if (!behaviorsReady(parseDraftTopology(draft.content), timelines)) {
      failure.setError({ message: t('newSimWizard.behaviors.incomplete') });
      return false;
    }
    setSaving(true);
    failure.clear();
    try {
      const updated = await replaceScenarioDraftBehaviors(draft.name, draft.revision, timelines);
      saved(sections, rekeyed(parseDraftBehaviorTimelines(updated.content), sections));
      onSaved(updated);
      return true;
    } catch (error) {
      failure.fail(error);
      return false;
    } finally {
      setSaving(false);
    }
  }, [
    draft,
    dirty,
    timelines,
    sections,
    saved,
    onSaved,
    t,
    failure.setError,
    failure.clear,
    failure.fail,
  ]);

  return {
    sections,
    change: edits.change,
    dirty,
    saving,
    failure,
    save,
    discard: edits.discard,
  };
}
