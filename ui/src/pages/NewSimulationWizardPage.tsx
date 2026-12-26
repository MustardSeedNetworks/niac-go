import { Button } from '@mustardseednetworks/ui-shared/Button';
import { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { startSimulation } from '../api/client';
import {
  createScenarioDraft,
  deleteScenarioDraft,
  fetchLibraryNetworkContent,
  replaceScenarioDraft,
  type ScenarioDraft,
} from '../api/library-client';
import { generateScenario } from '../api/scenario-client';
import type { LibraryNetwork, SimulationRequest } from '../api/types';
import { UnsavedChangesModal } from '../components/device-editor/UnsavedChangesModal';
import { useUnsavedChangesGuard } from '../components/device-editor/useUnsavedChangesGuard';
import { DevicesStep } from '../components/wizard/DevicesStep';
import { FinishStep } from '../components/wizard/FinishStep';
import { NetworksStep } from '../components/wizard/NetworksStep';
import { PreflightStep } from '../components/wizard/PreflightStep';
import { ProtocolsStep } from '../components/wizard/ProtocolsStep';
import { ReviewStep } from '../components/wizard/ReviewStep';
import { StartingPointStep } from '../components/wizard/StartingPointStep';
import { useBehaviorEdits } from '../components/wizard/useBehaviorEdits';
import { WizardStatusNotice } from '../components/wizard/WizardStatusNotice';
import { WizardStepper } from '../components/wizard/WizardStepper';
import {
  canStartAsIs,
  initialWizardState,
  isStartingPointStepComplete,
  WIZARD_STEPS,
  type WizardState,
} from '../components/wizard/wizard-types';
import { useActionFailure } from '../hooks/useActionFailure';
import { useSimulationStatus } from '../hooks/useSimulationStatus';
import { ActionButton } from '../ui/ActionButton';
import { ActionFailure } from '../ui/ActionFailure';
import { reportError } from '../utils/error-reporter';
import { fileToText } from '../utils/file';
import { newDraftName } from './wizard-draft-name';

// An empty start is genuinely empty. The placeholder host this used to seed
// was indistinguishable from a device the author had added, so it either
// shipped into the scenario or had to be found and deleted first.
const EMPTY_CONFIG_YAML = 'devices: []\n';

/**
 * Steps that edit the draft's content and so must save before navigating.
 *
 * This was `=== 'devices'` when Devices was the only editing step. Leaving it
 * that way would have let the Networks and Protocols steps change the draft
 * and silently drop it on Next or Back.
 */
const CONTENT_EDITING_STEPS = new Set(['devices', 'networks', 'protocols']);

const DEVICES_STEP = WIZARD_STEPS.indexOf('devices');
const PREFLIGHT_STEP = WIZARD_STEPS.indexOf('preflight');

function selectedSourceKey(state: WizardState) {
  if (state.source === 'userConfig' && state.userConfig) return `network:${state.userConfig.name}`;
  if (state.source === 'upload' && state.uploadFile) {
    return `upload:${state.uploadFile.name}:${state.uploadFile.size}:${state.uploadFile.lastModified}`;
  }
  if (state.source === 'generated') return `generated:${JSON.stringify(state.fleetRequest)}`;
  return state.source === 'empty' ? 'empty' : null;
}

/**
 * NewSimulationWizard sequences draft authoring and runtime activation:
 *
 *   1. Scenario — ConfigPicker (pick a library network / upload / empty)
 *   2. Devices   — edit and revision-save the isolated draft
 *   3. Protocols — inspect identities and configured services
 *   4. Review    — review the exact saved draft revision
 *   5. Connection — preflight and start only after authoring is complete
 *   6. Finish    — hand off to runtime monitoring
 */
export function NewSimulationWizardPage() {
  const permission = useActionPermission('edit');
  const { t } = useTranslation('pages');
  const { data: simStatus, loading, error } = useSimulationStatus();
  const [state, setState] = useState<WizardState>(initialWizardState);
  const [draft, setDraft] = useState<ScenarioDraft | null>(null);
  const [draftContent, setDraftContent] = useState('');
  const [draftDirty, setDraftDirty] = useState(false);
  const updateDraft = useCallback((updated: ScenarioDraft) => {
    setDraft(updated);
    setDraftContent(updated.content);
    setDraftDirty(false);
  }, []);
  const behaviors = useBehaviorEdits(draft, updateDraft);
  const discardBehaviors = behaviors.discard;
  const saving = state.saving || behaviors.saving;
  const guard = useUnsavedChangesGuard(draftDirty || behaviors.dirty);
  const [draftSourceKey, setDraftSourceKey] = useState<string | null>(null);
  const [startedSessionId, setStartedSessionId] = useState<string | null>(null);
  // Why the last Start was refused, kept beside Start until the binding changes.
  const [startError, setStartError] = useState<unknown>(undefined);
  // Why the draft could not be made from the chosen source, or saved: shown
  // above the wizard's buttons until the source or the content changes.
  const prepareFailure = useActionFailure([
    state.source,
    state.userConfig,
    state.uploadFile,
    state.fleetRequest,
  ]);
  const saveFailure = useActionFailure([draftContent]);

  /**
   * Best-effort removal of a draft the wizard is done with.
   *
   * A failure here is not the author's problem: the draft they are moving to
   * has already been created, or they have already cancelled. Surfacing it
   * would report an error for an action they did not take, so it is logged
   * and swallowed rather than raised.
   */
  const discardDraft = useCallback(async (target: ScenarioDraft) => {
    try {
      await deleteScenarioDraft(target.name, target.revision);
    } catch (err) {
      reportError(err, `discard-scenario-draft:${target.name}`);
    }
  }, []);

  const steps = WIZARD_STEPS.map((id) => ({
    id,
    label: t(`newSimWizard.steps.${id}`),
  }));

  const prepareConfig = useCallback(
    async (targetStep: number) => {
      if (permission.disabled) return;
      prepareFailure.clear();
      setState((s) => ({ ...s, starting: true }));
      try {
        const sourceKey = selectedSourceKey(state);
        if (draft && sourceKey === draftSourceKey) {
          setDraftContent(draft.content);
          setDraftDirty(false);
          setState((s) => ({ ...s, step: targetStep, starting: false }));
          return;
        }

        const draftName = newDraftName();
        let created: ScenarioDraft;

        if (state.source === 'userConfig' && state.userConfig) {
          const content = (await fetchLibraryNetworkContent(state.userConfig.name)).content;
          created = await createScenarioDraft(draftName, content);
        } else if (state.source === 'upload' && state.uploadFile) {
          created = await createScenarioDraft(draftName, await fileToText(state.uploadFile));
        } else if (state.source === 'empty') {
          created = await createScenarioDraft(draftName, EMPTY_CONFIG_YAML);
        } else if (state.source === 'generated') {
          const generated = await generateScenario(state.fleetRequest);
          created = await createScenarioDraft(draftName, generated.content);
        } else {
          throw new Error(t('newSimWizard.start.errorNoSource'));
        }

        // Changing the source mid-wizard used to leave the previous draft behind
        // in the library, one per change of mind.
        if (draft) await discardDraft(draft);

        updateDraft(created);
        discardBehaviors();
        setDraftSourceKey(sourceKey);
        setState((s) => ({ ...s, step: targetStep, starting: false }));
      } catch (err) {
        prepareFailure.fail(err);
        setState((s) => ({ ...s, starting: false }));
      }
    },
    [
      draft,
      draftSourceKey,
      discardDraft,
      discardBehaviors,
      updateDraft,
      state,
      prepareFailure.fail,
      prepareFailure.clear,
      t,
      permission.disabled,
    ],
  );

  const saveDraft = useCallback(async () => {
    if (permission.disabled) return !draftDirty && !behaviors.dirty;
    if (!draft || !draftDirty) return behaviors.save();
    saveFailure.clear();
    setState((s) => ({ ...s, saving: true }));
    try {
      const saved = await replaceScenarioDraft(draft.name, draft.revision, draftContent);
      updateDraft(saved);
      return true;
    } catch (err) {
      saveFailure.fail(err);
      return false;
    } finally {
      setState((s) => ({ ...s, saving: false }));
    }
  }, [
    draft,
    draftContent,
    draftDirty,
    behaviors.dirty,
    behaviors.save,
    updateDraft,
    saveFailure.fail,
    saveFailure.clear,
    permission.disabled,
  ]);

  const cancelWizard = useCallback(async () => {
    if (draft) await discardDraft(draft);
    setDraft(null);
    discardBehaviors();
    setDraftContent('');
    setDraftDirty(false);
    setDraftSourceKey(null);
    setStartedSessionId(null);
    setState(initialWizardState);
  }, [draft, discardDraft, discardBehaviors]);

  const goBack = useCallback(async () => {
    if (CONTENT_EDITING_STEPS.has(WIZARD_STEPS[state.step] ?? '') && !(await saveDraft())) return;
    setState((s) => ({ ...s, step: Math.max(0, s.step - 1) }));
  }, [saveDraft, state.step]);

  const startPreparedSimulation = useCallback(async (request: SimulationRequest) => {
    setState((s) => ({ ...s, starting: true }));
    setStartError(undefined);
    try {
      const started = await startSimulation(request);
      setStartedSessionId(started.sessionId ?? null);
      setState((s) => ({ ...s, step: WIZARD_STEPS.indexOf('finish'), starting: false }));
    } catch (err) {
      setStartError(err);
      setState((s) => ({ ...s, starting: false }));
    }
  }, []);

  const goNext = useCallback(async () => {
    if (state.step === 0) {
      await prepareConfig(DEVICES_STEP);
      return;
    }
    if (CONTENT_EDITING_STEPS.has(WIZARD_STEPS[state.step] ?? '') && !(await saveDraft())) return;
    setState((s) => ({ ...s, step: Math.min(WIZARD_STEPS.length - 1, s.step + 1) }));
  }, [state.step, prepareConfig, saveDraft]);

  // The draft is created exactly as Next creates it; only the content-editing
  // steps are skipped, and Back from Connection still lands on Review.
  const startAsIs = useCallback(() => prepareConfig(PREFLIGHT_STEP), [prepareConfig]);

  // Only offered once a draft exists: before that there is nothing to abandon
  // and the author can simply navigate away.
  const cancelButton = draft ? (
    <Button
      variant="secondary"
      data-testid="wizard-cancel-button"
      disabled={saving || state.starting}
      onClick={() => guard.requestAction(() => void cancelWizard())}
    >
      {t('newSimWizard.cancelLabel')}
    </Button>
  ) : null;

  const currentStep = WIZARD_STEPS[state.step];
  const canProceed =
    state.step === 0 ? isStartingPointStepComplete(state) && !state.starting : !saving;

  if (simStatus === null) {
    return <WizardStatusNotice loading={loading} error={error} />;
  }

  return (
    <div className="stack-xl">
      {error && <WizardStatusNotice loading={loading} error={error} />}
      <UnsavedChangesModal
        open={guard.pending}
        saving={saving}
        onCancel={guard.cancelNavigate}
        onDiscard={() => {
          setDraftDirty(false);
          discardBehaviors();
          guard.confirmNavigate();
        }}
        onSave={
          guard.pendingPath
            ? () => {
                void saveDraft().then((saved) => {
                  if (saved) guard.confirmNavigate();
                });
              }
            : undefined
        }
      />
      <WizardStepper steps={steps} currentIndex={state.step} />

      <div data-testid="wizard-step-panel">
        {state.step === 0 && (
          <StartingPointStep
            state={state}
            activeSimulation={simStatus}
            onSelectUserConfig={(userConfig: LibraryNetwork) =>
              setState((s) => ({
                ...s,
                source: 'userConfig',
                userConfig,
                uploadFile: null,
                fleetPackId: null,
                customizedFromPackId: null,
              }))
            }
            onUpload={(file: File | null) =>
              setState((s) => ({
                ...s,
                source: file ? 'upload' : s.source,
                uploadFile: file,
                userConfig: file ? null : s.userConfig,
                fleetPackId: file ? null : s.fleetPackId,
                customizedFromPackId: file ? null : s.customizedFromPackId,
              }))
            }
            onSelectEmpty={() =>
              setState((s) => ({
                ...s,
                source: 'empty',
                userConfig: null,
                uploadFile: null,
                fleetPackId: null,
                customizedFromPackId: null,
              }))
            }
            onSelectFleet={() =>
              setState((s) => ({
                ...s,
                source: 'generated',
                fleetPackId: null,
                customizedFromPackId: s.fleetPackId ?? s.customizedFromPackId,
                userConfig: null,
                uploadFile: null,
              }))
            }
            onSelectPack={(pack) =>
              setState((s) => ({
                ...s,
                source: 'generated',
                fleetPackId: pack.id,
                customizedFromPackId: null,
                fleetRequest: pack.request,
                userConfig: null,
                uploadFile: null,
              }))
            }
            // Tuning any generator field means this is no longer that pack.
            onFleetChange={(fleetRequest) =>
              setState((s) => ({
                ...s,
                fleetRequest,
                fleetPackId: null,
                customizedFromPackId: s.fleetPackId ?? s.customizedFromPackId,
              }))
            }
            onInterfaceChange={(iface: string) =>
              setState((s) => ({ ...s, selectedInterface: iface }))
            }
          />
        )}
        {currentStep === 'devices' && draft && (
          <DevicesStep
            draftName={draft.name}
            draft={draft}
            content={draftContent}
            dirty={draftDirty}
            saving={saving}
            onChange={(content) => {
              setDraftContent(content);
              setDraftDirty(content !== draft.content);
            }}
            onSave={saveDraft}
            behaviors={behaviors}
            onDraftUpdate={updateDraft}
            onBusyChange={(saving) => setState((s) => ({ ...s, saving }))}
          />
        )}
        {currentStep === 'networks' && draft && (
          <NetworksStep
            content={draftContent}
            onChange={(content) => {
              setDraftContent(content);
              setDraftDirty(content !== draft.content);
            }}
          />
        )}
        {currentStep === 'protocols' && draft && (
          <ProtocolsStep
            content={draftContent}
            onChange={(content) => {
              setDraftContent(content);
              setDraftDirty(content !== draft.content);
            }}
          />
        )}
        {currentStep === 'review' && draft && (
          <ReviewStep name={draft.name} content={draft.content} />
        )}
        {currentStep === 'preflight' && draft && (
          <PreflightStep
            request={{ interface: state.selectedInterface, configData: draft.content }}
            onStart={(request) => void startPreparedSimulation(request)}
            starting={state.starting}
            startError={startError}
            onBindingChange={() => setStartError(undefined)}
          />
        )}
        {currentStep === 'finish' && draft && (
          <FinishStep draftName={draft.name} sessionId={startedSessionId} />
        )}
      </div>

      <ActionFailure error={saveFailure.error} data-testid="wizard-save-error" />
      <ActionFailure error={prepareFailure.error} data-testid="wizard-prepare-error" />

      {currentStep === 'preflight' && (
        <div className="flex justify-start gap-default">
          <Button
            variant="secondary"
            data-testid="wizard-back-button"
            disabled={saving}
            onClick={() => void goBack()}
          >
            {t('newSimWizard.backLabel')}
          </Button>
          {cancelButton}
        </div>
      )}
      {currentStep !== 'preflight' && currentStep !== 'finish' && (
        <div className="flex justify-between gap-default">
          <div className="flex gap-default">
            <Button
              variant="secondary"
              data-testid="wizard-back-button"
              disabled={state.step === 0 || saving}
              onClick={() => void goBack()}
            >
              {t('newSimWizard.backLabel')}
            </Button>
            {cancelButton}
          </div>
          <div className="flex gap-default">
            {state.step === 0 && canStartAsIs(state) && (
              <ActionButton
                variant="primary"
                action="edit"
                data-testid="wizard-start-as-is-button"
                disabled={!canProceed}
                onClick={() => void startAsIs()}
              >
                {t('newSimWizard.start.startAsIs')}
              </ActionButton>
            )}
            <ActionButton
              variant={state.step === 0 && canStartAsIs(state) ? 'secondary' : 'primary'}
              data-testid="wizard-next-button"
              disabled={!canProceed}
              onClick={() => void goNext()}
              action={state.step === 0 ? 'edit' : undefined}
            >
              {state.step === 0 && state.starting
                ? t('newSimWizard.start.startingLabel')
                : currentStep === 'devices' && saving
                  ? t('newSimWizard.devices.savingLabel')
                  : t('newSimWizard.nextLabel')}
            </ActionButton>
          </div>
        </div>
      )}
    </div>
  );
}

export default NewSimulationWizardPage;

import { useActionPermission } from '../contexts/ScopeContext';
