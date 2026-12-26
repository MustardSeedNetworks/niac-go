import { Card } from '@mustardseednetworks/ui-shared/Card';
import { SegmentedControl } from '@mustardseednetworks/ui-shared/SegmentedControl';
import { FileCog, Save } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { ScenarioDraft } from '../../api/library-client';
import { iconSizes } from '../../constants/sizes';
import { ActionButton } from '../../ui/ActionButton';
import { SmallText } from '../../ui/Typography';
import { YamlEditor } from '../config/YamlEditor';
import { DraftBehaviorComposer } from './DraftBehaviorComposer';
import { DraftTopologyComposer } from './DraftTopologyComposer';
import { parseDraftTopology } from './draft-topology';
import type { BehaviorEdits } from './useBehaviorEdits';

interface DevicesStepProps {
  draftName: string;
  draft: ScenarioDraft;
  content: string;
  dirty: boolean;
  saving: boolean;
  onChange: (content: string) => void;
  onSave: () => Promise<boolean>;
  behaviors: BehaviorEdits;
  onDraftUpdate: (draft: ScenarioDraft) => void;
  onBusyChange: (busy: boolean) => void;
}

/** Step 2 edits the saved draft without touching the active runtime. */
const VIEWS = ['visual', 'behaviors', 'yaml'] as const;

export function DevicesStep({
  draftName,
  draft,
  content,
  dirty,
  saving,
  onChange,
  onSave,
  behaviors,
  onDraftUpdate,
  onBusyChange,
}: DevicesStepProps) {
  const { t } = useTranslation('pages');
  const visualSupported = useMemo(
    () => !parseDraftTopology(draft.content).configBacked,
    [draft.content],
  );
  const [view, setView] = useState<'visual' | 'behaviors' | 'yaml'>(() =>
    visualSupported ? 'visual' : 'yaml',
  );

  useEffect(() => {
    if (!visualSupported) setView('yaml');
  }, [visualSupported]);

  const switchView = async (next: 'visual' | 'behaviors' | 'yaml') => {
    if (next === view) return;
    if (next !== 'yaml' && !visualSupported) return;
    const unsaved = behaviors.dirty || (next !== 'yaml' && dirty);
    if (unsaved && !(await onSave())) return;
    setView(next);
  };

  return (
    <Card>
      <div className="stack">
        <div className="flex items-center gap-default">
          <FileCog className={`${iconSizes.lg} text-brand-accent`} />
          <div>
            <p className="font-medium text-text-primary">{draftName}</p>
            <SmallText className="text-text-muted">{t('newSimWizard.devices.help')}</SmallText>
          </div>
        </div>
        <SegmentedControl
          label={t('newSimWizard.devices.viewLabel')}
          value={view}
          onChange={(next) => {
            const chosen = VIEWS.find((v) => v === next);
            if (chosen) void switchView(chosen);
          }}
          options={VIEWS.map((tab) => ({
            value: tab,
            label: t(`newSimWizard.devices.${tab}Label`),
            disabled: tab !== 'yaml' && !visualSupported,
            'data-testid': `wizard-view-${tab}`,
          }))}
        />
        {!visualSupported && (
          <SmallText className="text-status-warning">
            {t('newSimWizard.topology.configBackedYamlOnly')}
          </SmallText>
        )}
        {view === 'visual' && visualSupported ? (
          <DraftTopologyComposer
            draft={draft}
            onDraftUpdate={onDraftUpdate}
            onBusyChange={onBusyChange}
          />
        ) : view === 'behaviors' && visualSupported ? (
          <DraftBehaviorComposer draft={draft} behaviors={behaviors} />
        ) : (
          <>
            <YamlEditor
              ariaLabel={t('newSimWizard.devices.yamlEditorAria')}
              value={content}
              onChange={onChange}
              readOnly={saving}
              height="24rem"
              className="mt-heading"
            />
            <div>
              <ActionButton
                variant="primary"
                action="edit"
                icon={<Save className={iconSizes.md} />}
                disabled={!dirty || saving}
                loading={saving}
                onClick={() => void onSave()}
              >
                {saving
                  ? t('newSimWizard.devices.savingLabel')
                  : t('newSimWizard.devices.saveLabel')}
              </ActionButton>
            </div>
          </>
        )}
      </div>
    </Card>
  );
}
