import { BellRing, PlugZap } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toActionError } from '../api/actionError';
import { fetchInterfaces, startSimulation, stopSimulation } from '../api/client';
import type {
  LibraryNetwork,
  NetworkInterface,
  SimulationRequest,
  SimulationStatus,
} from '../api/types';
import { ConfigPicker } from '../components/simulation/ConfigPicker';
import { PreflightStep } from '../components/wizard/PreflightStep';
import { iconSizes } from '../constants/sizes';
import { useAppContext } from '../contexts/AppContext';
import { useScope } from '../contexts/ScopeContext';
import { useActionFailure } from '../hooks/useActionFailure';
import { useSimulationStatus } from '../hooks/useSimulationStatus';
import type { ActionErrorValue } from '../shared/ActionError';
import { Card } from '../shared/Card';
import { ConfirmDialog } from '../shared/ConfirmDialog';
import { useUIStore } from '../stores/ui-store';
import { ActionButton } from '../ui/ActionButton';
import { ActionFailure } from '../ui/ActionFailure';
import { useDialogLabels } from '../ui/dialogLabels';
import { H2, SmallText } from '../ui/Typography';
import { fileToText } from '../utils/file';
import { AdvancedSection } from './runtime/AdvancedSection';
import { AttachedClientsCard } from './runtime/AttachedClientsCard';
import { ConcurrentSessionsPanel } from './runtime/ConcurrentSessionsPanel';
import { InterfacePicker } from './runtime/InterfacePicker';
import { RunHistoryCard } from './runtime/RunHistoryCard';
import { RunningSimulationCard } from './runtime/RunningSimulationCard';
import { RuntimeRollup } from './runtime/RuntimeRollup';
import { SavedSessionRecoveryCard } from './runtime/SavedSessionRecoveryCard';
import { SelectedNetworkPreview } from './runtime/SelectedNetworkPreview';

/**
 * Simulation Control Page (formerly RuntimeControlPage)
 *
 * Simplified interface for starting/stopping simulations.
 * Configuration is managed via Settings drawer.
 *
 * Features:
 * - Status display when simulation is running
 * - Start/Stop controls using settings from UI store
 * - Quick override with file upload
 * - Link to Settings for configuration management
 */
export function RuntimeControlPage() {
  const dialogLabels = useDialogLabels();
  const { t } = useTranslation('pages');
  const { isAdmin } = useScope();
  const { data: simStatus, loading: simLoading, refetch: refetchSimStatus } = useSimulationStatus();

  const { simulationSettings, setSimulationSettings } = useUIStore();
  const [interfaces, setInterfaces] = useState<NetworkInterface[]>([]);
  const [interfacesLoading, setInterfacesLoading] = useState(true);
  const [quickUploadFile, setQuickUploadFile] = useState<File | null>(null);
  const [preparedRequest, setPreparedRequest] = useState<{
    payload: SimulationRequest;
    sequence: number;
  } | null>(null);
  const [starting, setStarting] = useState(false);
  // Why the last Start was refused; shown beside Start until the operator
  // changes something it was about.
  const [startError, setStartError] = useState<unknown>(undefined);
  const [stopping, setStopping] = useState(false);
  const [showStopConfirm, setShowStopConfirm] = useState(false);
  const [stopTarget, setStopTarget] = useState<SimulationStatus | null>(null);
  // Success-only: every failure is shown inline beside its action.
  const [successMessage, setSuccessMessage] = useState<string | null>(null);
  // Why Review failed (nothing picked, the upload unreadable) and why Stop was
  // refused; each stays beside its button until what it was about changes.
  const prepareFailure = useActionFailure([
    simulationSettings.selectedInterface,
    simulationSettings.configName,
    quickUploadFile,
  ]);
  const { sessionId, setSessionId, selectedSession, sessions } = useAppContext();
  // Everything that describes "the running scenario" on this page describes
  // the one this browser selected. Falling back to the daemon's top-level
  // status keeps the two states it alone carries: no daemon (null) and a
  // daemon with nothing running.
  const shownSession = selectedSession ?? simStatus;
  const stopFailure = useActionFailure([shownSession?.sessionId]);
  // Non-null exactly when a scenario is running, which is what the card below
  // is gated on; naming it here keeps the gate and the thing it describes the
  // same value.
  const runningSession = shownSession?.running ? shownSession : null;
  const requestSequence = useRef(0);

  const invalidatePreparedRequest = useCallback(() => {
    setStartError(undefined);
  }, []);

  // Hydrate the interface dropdown with every host interface, so the user can
  // pick any of them inline instead of having to open the Settings drawer. When the list cannot be
  // read the picker would only say "no interfaces", so say why and offer a retry.
  const [interfacesError, setInterfacesError] = useState<ActionErrorValue | null>(null);
  const loadInterfaces = useCallback(async (isCancelled: () => boolean) => {
    setInterfacesLoading(true);
    setInterfacesError(null);
    try {
      const resp = await fetchInterfaces();
      if (!isCancelled()) setInterfaces(resp.interfaces);
    } catch (err) {
      if (!isCancelled()) setInterfacesError(toActionError(err));
    } finally {
      if (!isCancelled()) setInterfacesLoading(false);
    }
  }, []);

  useEffect(() => {
    let cancelled = false;
    void loadInterfaces(() => cancelled);
    return () => {
      cancelled = true;
    };
  }, [loadInterfaces]);

  const handleInterfaceChange = useCallback(
    (e: React.ChangeEvent<HTMLSelectElement>) => {
      setSimulationSettings({ selectedInterface: e.target.value });
      invalidatePreparedRequest();
    },
    [invalidatePreparedRequest, setSimulationSettings],
  );

  const handleSelectUserConfig = useCallback(
    (config: LibraryNetwork) => {
      setSimulationSettings({
        configSource: 'userConfig',
        configName: config.name,
      });
      setQuickUploadFile(null);
      invalidatePreparedRequest();
    },
    [invalidatePreparedRequest, setSimulationSettings],
  );

  const handleUpload = useCallback(
    (file: File | null) => {
      setQuickUploadFile(file);
      invalidatePreparedRequest();
      if (file) {
        // Picking an upload clears any previously-selected built-in scenario / config so
        // the start handler doesn't get confused about which source wins.
        setSimulationSettings({
          configSource: 'upload',
          configName: '',
        });
        setSuccessMessage(null);
      }
    },
    [invalidatePreparedRequest, setSimulationSettings],
  );

  const isDaemonMode = simStatus !== null;

  // Picking an interface and a configuration is the whole preparation: the
  // start request follows from them, so Start sits beside the pickers with
  // nothing to click in between. A saved library network is started by name,
  // whatever its source. The daemon loads it in place, so a content pack's
  // `include_path: ../walks` still reaches the library's walks; the same text
  // posted inline resolves against the configs directory instead and the walk
  // is "not found". A pack's multi-megabyte document also never crosses the
  // browser.
  const { selectedInterface, configName, configSource } = simulationSettings;
  const failPrepare = useRef(prepareFailure.fail);
  failPrepare.current = prepareFailure.fail;
  useEffect(() => {
    const sequence = requestSequence.current + 1;
    requestSequence.current = sequence;
    if (!selectedInterface || (!configName && !quickUploadFile)) {
      setPreparedRequest(null);
      return;
    }
    const prepare = async () => {
      const configData = quickUploadFile ? await fileToText(quickUploadFile) : undefined;
      const scenarioName =
        !quickUploadFile && configSource === 'userConfig' ? configName : undefined;
      if (requestSequence.current !== sequence) return;
      setPreparedRequest({
        payload: { interface: selectedInterface, configData, scenarioName },
        sequence,
      });
    };
    prepare().catch((err: unknown) => {
      if (requestSequence.current !== sequence) return;
      setPreparedRequest(null);
      failPrepare.current(err);
    });
  }, [selectedInterface, configName, configSource, quickUploadFile]);

  const handleStart = useCallback(
    async (request: SimulationRequest) => {
      setStarting(true);
      setSuccessMessage(null);
      setStartError(undefined);
      try {
        await startSimulation(request);
        setSuccessMessage(t('runtime.startSuccess'));
        refetchSimStatus();
        setQuickUploadFile(null);
        invalidatePreparedRequest();
      } catch (err) {
        setStartError(err);
      } finally {
        setStarting(false);
      }
    },
    [invalidatePreparedRequest, refetchSimStatus, t],
  );

  const handleStopClick = useCallback(
    (target?: SimulationStatus) => {
      setStopTarget(target ?? simStatus);
      setShowStopConfirm(true);
    },
    [simStatus],
  );

  // Selecting a scenario is this browser's choice, the same one the header
  // switcher makes: nothing is sent to the daemon, so switching here does not
  // repoint the scenario another tab is reading.
  const handleSelect = useCallback(
    (target: SimulationStatus) => {
      if (!target.sessionId) return;
      setSessionId(target.sessionId);
    },
    [setSessionId],
  );

  const handleStopConfirmed = useCallback(async () => {
    setShowStopConfirm(false);
    setStopping(true);
    setSuccessMessage(null);
    stopFailure.clear();

    try {
      await stopSimulation(stopTarget?.sessionId ?? simStatus?.sessionId);
      setSuccessMessage(t('runtime.stopSuccess'));
      refetchSimStatus();
    } catch (err) {
      stopFailure.fail(err);
    } finally {
      setStopping(false);
      setStopTarget(null);
    }
  }, [
    refetchSimStatus,
    stopFailure.clear,
    stopFailure.fail,
    simStatus?.sessionId,
    stopTarget?.sessionId,
    t,
  ]);

  return (
    <div className="stack-xl">
      <RuntimeRollup simStatus={shownSession} loading={simLoading} />

      {simStatus?.recovery && (
        <SavedSessionRecoveryCard recovery={simStatus.recovery} onForgotten={refetchSimStatus} />
      )}

      {/* Daemon Mode Warning */}
      {!isDaemonMode && (
        <Card>
          <div className="stack">
            <div className="flex items-start gap-default">
              <BellRing className={`mt-tight ${iconSizes.lg} text-status-warning`} />
              <div>
                <p className="font-semibold text-status-warning-strong">
                  {t('runtime.daemonModeWarning')}
                </p>
                <SmallText className="text-status-warning-strong">
                  {t('runtime.daemonModeInstructions')}
                </SmallText>
                <code className="mt-inline block rounded bg-scrim/40 pad-sm font-mono text-sm text-status-warning">
                  niac daemon
                </code>
              </div>
            </div>
          </div>
        </Card>
      )}

      {/* Start Simulation Card */}
      {isDaemonMode && !simStatus?.running && (
        <Card>
          <div className="stack-lg">
            {/* The action bar: what is picked and Start, kept in view while
                the configuration list and its device preview scroll under it,
                so Start is never below a 300-device pack. top-16 clears the
                fixed phone header (the shell pads its content by the same). */}
            <div
              className="sticky top-16 z-20 -mx-default stack border-b border-surface-border bg-bg-elevated px-default pb-default pt-tight lg:top-0"
              data-testid="runtime-start-bar"
            >
              <div className="flex flex-wrap items-end gap-default">
                <div className="flex items-center gap-default">
                  <PlugZap className={`${iconSizes.xl} text-brand-accent`} />
                  <H2>{t('runtime.startSimulationTitle')}</H2>
                </div>
                <div className="ml-auto flex flex-wrap items-end gap-default">
                  <InterfacePicker
                    interfaces={interfaces}
                    loading={interfacesLoading}
                    value={simulationSettings.selectedInterface}
                    onChange={handleInterfaceChange}
                    canApprove={isAdmin}
                  />
                </div>
              </div>

              {/* Picked-config status pill */}
              <div className="flex-between rounded border border-surface-border bg-bg-surface/40 px-3 py-row text-xs">
                <span className="text-text-muted">{t('runtime.configurationLabel')}</span>
                {simulationSettings.configName || quickUploadFile ? (
                  <SmallText className="text-status-success">
                    {quickUploadFile
                      ? `${quickUploadFile.name} ${t('runtime.configUploadSuffix')}`
                      : `${simulationSettings.configName} (${t('runtime.configSourceConfig')})`}
                  </SmallText>
                ) : (
                  <SmallText className="italic text-text-muted">
                    {t('runtime.pickConfigHint')}
                  </SmallText>
                )}
              </div>

              <ActionFailure
                error={interfacesError}
                onRetry={() => void loadInterfaces(() => false)}
                data-testid="runtime-interfaces-error"
              />
              <ActionFailure error={prepareFailure.error} data-testid="runtime-prepare-error" />

              {preparedRequest ? (
                <PreflightStep
                  key={preparedRequest.sequence}
                  layout="bar"
                  request={preparedRequest.payload}
                  onStart={(request) => void handleStart(request)}
                  starting={starting}
                  startError={startError}
                  onBindingChange={() => setStartError(undefined)}
                />
              ) : (
                <div className="flex flex-wrap items-center gap-default">
                  <ActionButton
                    variant="primary"
                    action="start"
                    disabled
                    data-testid="wizard-preflight-start"
                    title={
                      !simulationSettings.selectedInterface
                        ? t('runtime.startTitlePickInterface')
                        : t('runtime.startTitlePickConfig')
                    }
                  >
                    {t('newSimWizard.preflight.startLabel')}
                  </ActionButton>
                  <SmallText className="text-text-muted" data-testid="runtime-start-needs">
                    {!simulationSettings.selectedInterface
                      ? t('runtime.startTitlePickInterface')
                      : t('runtime.startTitlePickConfig')}
                  </SmallText>
                </div>
              )}

              {successMessage && (
                <SmallText className="text-status-success" role="status" aria-live="polite">
                  {successMessage}
                </SmallText>
              )}
            </div>

            <ConfigPicker
              selection={{
                source: quickUploadFile ? 'upload' : (simulationSettings.configSource ?? null),
                name: quickUploadFile ? quickUploadFile.name : simulationSettings.configName,
              }}
              onSelectUserConfig={handleSelectUserConfig}
              onUpload={handleUpload}
              uploadFile={quickUploadFile}
            />

            {(simulationSettings.configSource || quickUploadFile) && (
              <SelectedNetworkPreview
                source={quickUploadFile ? 'upload' : (simulationSettings.configSource ?? null)}
                name={quickUploadFile ? quickUploadFile.name : simulationSettings.configName}
                uploadFile={quickUploadFile}
                defaultExpanded={false}
              />
            )}
          </div>
        </Card>
      )}

      {isDaemonMode && runningSession && (
        <>
          {sessions.length > 1 && (
            <ConcurrentSessionsPanel
              sessions={sessions}
              selectedSessionId={sessionId}
              stoppingSessionId={stopping ? (stopTarget?.sessionId ?? null) : null}
              onSelect={handleSelect}
              onStop={handleStopClick}
            />
          )}
          <ActionFailure
            error={stopFailure.error}
            onRetry={() => handleStopClick(runningSession)}
            data-testid="runtime-stop-error"
          />
          <RunningSimulationCard
            simStatus={runningSession}
            stopping={stopping}
            onStop={() => handleStopClick(runningSession)}
            message={successMessage}
          />
          {sessionId && (
            <AttachedClientsCard sessionId={sessionId} fabric={runningSession.fabric} />
          )}
        </>
      )}

      <RunHistoryCard />

      <AdvancedSection />

      <ConfirmDialog
        {...dialogLabels}
        open={showStopConfirm}
        onConfirm={handleStopConfirmed}
        onCancel={() => {
          setShowStopConfirm(false);
          setStopTarget(null);
        }}
        title={t('runtime.stopConfirmTitle')}
        message={t('runtime.stopConfirmMessage', {
          count: (stopTarget ?? simStatus)?.deviceCount ?? 0,
          iface: (stopTarget ?? simStatus)?.interface ?? '',
        })}
        confirmLabel={t('runtime.stopConfirmLabel')}
      />
    </div>
  );
}
