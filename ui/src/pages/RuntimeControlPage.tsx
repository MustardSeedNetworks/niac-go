import { BellRing } from 'lucide-react';
import { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { LibraryNetwork, SimulationStatus } from '../api/types';
import { ConfigPicker } from '../components/simulation/ConfigPicker';
import { StartPanel } from '../components/simulation/StartPanel';
import { iconSizes } from '../constants/sizes';
import { useAppContext } from '../contexts/AppContext';
import { useSimulationStatus } from '../hooks/useSimulationStatus';
import { useStopSimulation } from '../hooks/useStopSimulation';
import { Card } from '../shared/Card';
import { ConfirmDialog } from '../shared/ConfirmDialog';
import { useUIStore } from '../stores/ui-store';
import { ActionFailure } from '../ui/ActionFailure';
import { useDialogLabels } from '../ui/dialogLabels';
import { SmallText } from '../ui/Typography';
import { AdvancedSection } from './runtime/AdvancedSection';
import { AttachedClientsCard } from './runtime/AttachedClientsCard';
import { ConcurrentSessionsPanel } from './runtime/ConcurrentSessionsPanel';
import { RunHistoryCard } from './runtime/RunHistoryCard';
import { RunningActions } from './runtime/RunningActions';
import { RunningSimulationCard } from './runtime/RunningSimulationCard';
import { RuntimeRollup } from './runtime/RuntimeRollup';
import { SavedSessionRecoveryCard } from './runtime/SavedSessionRecoveryCard';
import { SelectedNetworkPreview } from './runtime/SelectedNetworkPreview';

/**
 * Simulation Control Page (formerly RuntimeControlPage)
 *
 * Idle: the Start panel, with the full scenario list folded under it.
 * Running: the running scenario, its tester traffic and Stop.
 */
export function RuntimeControlPage() {
  const dialogLabels = useDialogLabels();
  const { t } = useTranslation('pages');
  const { data: simStatus, loading: simLoading, refetch: refetchSimStatus } = useSimulationStatus();

  const { simulationSettings, setSimulationSettings } = useUIStore();
  const [quickUploadFile, setQuickUploadFile] = useState<File | null>(null);
  // The full scenario list, folded under the Start panel; open while a local
  // file is picked so the file stays in view.
  const [browsing, setBrowsing] = useState(false);
  // Success-only: every failure is shown inline beside its action.
  const [successMessage, setSuccessMessage] = useState<string | null>(null);
  const { sessionId, setSessionId, selectedSession, sessions } = useAppContext();
  // Everything that describes "the running scenario" on this page describes
  // the one this browser selected. Falling back to the daemon's top-level
  // status keeps the two states it alone carries: no daemon (null) and a
  // daemon with nothing running.
  const shownSession = selectedSession ?? simStatus;
  const stop = useStopSimulation(
    useCallback(() => setSuccessMessage(t('runtime.stopSuccess')), [t]),
  );
  // Non-null exactly when a scenario is running, which is what the card below
  // is gated on; naming it here keeps the gate and the thing it describes the
  // same value.
  const runningSession = shownSession?.running ? shownSession : null;

  // Picking from the full list puts the scenario in the Start panel and folds
  // the list away again, so Start is back in view.
  const handleSelectUserConfig = useCallback(
    (config: LibraryNetwork) => {
      setSimulationSettings({ configSource: 'userConfig', configName: config.name });
      setQuickUploadFile(null);
      setBrowsing(false);
    },
    [setSimulationSettings],
  );

  const handleUpload = useCallback((file: File | null) => {
    setQuickUploadFile(file);
    setSuccessMessage(null);
  }, []);

  const isDaemonMode = simStatus !== null;

  const handleStopClick = useCallback(
    (target: SimulationStatus) => {
      setSuccessMessage(null);
      stop.request(target);
    },
    [stop.request],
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

  return (
    <div className="stack-xl">
      <RuntimeRollup
        simStatus={shownSession}
        loading={simLoading}
        actions={
          runningSession ? (
            <RunningActions
              startedAt={runningSession.startedAt}
              stopping={stop.stopping}
              onStop={() => handleStopClick(runningSession)}
            />
          ) : undefined
        }
      />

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

      {/* Start panel: port, scenario, connection and Start together, first
          on the page. The full scenario list (favourites, duplicates, a local
          file) is folded under it. */}
      {isDaemonMode && !simStatus?.running && (
        <>
          <StartPanel
            variant="page"
            upload={quickUploadFile}
            onClearUpload={() => setQuickUploadFile(null)}
            onStarted={() => {
              setSuccessMessage(t('runtime.startSuccess'));
              setQuickUploadFile(null);
            }}
          />
          <Card>
            <details
              open={browsing || quickUploadFile !== null}
              onToggle={(event) => setBrowsing(event.currentTarget.open)}
              data-testid="runtime-browse-scenarios"
            >
              <summary className="cursor-pointer font-medium text-text-primary">
                {t('runtime.browseScenarios')}
              </summary>
              <div className="stack-lg mt-heading">
                <ConfigPicker
                  selection={{
                    source: quickUploadFile ? 'upload' : (simulationSettings.configSource ?? null),
                    name: quickUploadFile ? quickUploadFile.name : simulationSettings.configName,
                  }}
                  onSelectUserConfig={handleSelectUserConfig}
                  onUpload={handleUpload}
                  uploadFile={quickUploadFile}
                />
                {(simulationSettings.configName || quickUploadFile) && (
                  <SelectedNetworkPreview
                    source={quickUploadFile ? 'upload' : (simulationSettings.configSource ?? null)}
                    name={quickUploadFile ? quickUploadFile.name : simulationSettings.configName}
                    uploadFile={quickUploadFile}
                    defaultExpanded={false}
                  />
                )}
              </div>
            </details>
          </Card>
        </>
      )}

      {isDaemonMode && runningSession && (
        <>
          {sessions.length > 1 && (
            <ConcurrentSessionsPanel
              sessions={sessions}
              selectedSessionId={sessionId}
              stoppingSessionId={stop.stoppingId}
              onSelect={handleSelect}
              onStop={handleStopClick}
            />
          )}
          <ActionFailure
            error={stop.failure.error}
            onRetry={() => handleStopClick(runningSession)}
            data-testid="runtime-stop-error"
          />
          {/* Where the tester landed leads: it is what the operator came to see. */}
          {sessionId && (
            <AttachedClientsCard sessionId={sessionId} fabric={runningSession.fabric} />
          )}
          <RunningSimulationCard simStatus={runningSession} message={successMessage} />
        </>
      )}

      <RunHistoryCard />

      <AdvancedSection />

      <ConfirmDialog
        {...dialogLabels}
        open={stop.pending !== null}
        onConfirm={() => void stop.confirm()}
        onCancel={stop.cancel}
        title={t('runtime.stopConfirmTitle')}
        message={t('runtime.stopConfirmMessage', {
          count: stop.pending?.deviceCount ?? 0,
          iface: stop.pending?.interface ?? '',
        })}
        confirmLabel={t('runtime.stopConfirmLabel')}
      />
    </div>
  );
}
