import type { ScenarioDraft } from '../api/library-client';
import { DraftBehaviorComposer } from '../components/wizard/DraftBehaviorComposer';
import { useBehaviorEdits } from '../components/wizard/useBehaviorEdits';

/** The timeline form as the wizard holds it. */
export function BehaviorForm({
  draft,
  onDraftUpdate = () => undefined,
}: {
  draft: ScenarioDraft;
  onDraftUpdate?: (draft: ScenarioDraft) => void;
}) {
  return <DraftBehaviorComposer draft={draft} behaviors={useBehaviorEdits(draft, onDraftUpdate)} />;
}
