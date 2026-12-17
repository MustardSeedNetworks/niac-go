import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CollapsibleSection } from '@mustardseednetworks/ui-shared/CollapsibleSection';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { cx } from '@mustardseednetworks/ui-shared/cx';
import { EmptyState } from '@mustardseednetworks/ui-shared/EmptyState';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { ArrowDownToLine, FileBox, FileDown, Pause, Play, Radio, Trash2 } from 'lucide-react';
import { useCallback, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useSearchParams } from 'react-router';
import { stopStandaloneCapture } from '../api/client';
import { BpfFilterBar } from '../components/BpfFilterBar';
import { CaptureWorkspace } from '../components/capture/CaptureWorkspace';
import { iconSizes } from '../constants/sizes';
import { useAppContext } from '../contexts/AppContext';
import { useActionFailure } from '../hooks/useActionFailure';
import { isPacketStreamEvent, usePacketStream } from '../hooks/useEventSource';
import { useCaptureResource } from '../hooks/usePageResources';
import { useResourceError } from '../hooks/useResourceError';
import { ActionButton } from '../ui/ActionButton';
import { ActionFailure } from '../ui/ActionFailure';
import { useDialogLabels } from '../ui/dialogLabels';
import { PcapAnalyzerPage } from './PcapAnalyzerPage';
import { packetFromStreamEvent } from './packets/packet-from-stream';
import { StandaloneCaptureStarter } from './packets/StandaloneCaptureStarter';
import { exportDissectionsJson, useCaptureExport } from './packets/useCaptureExport';
import { MAX_PACKETS, usePacketBuffer } from './packets/usePacketBuffer';

/**
 * Packets: the live capture of the running simulation (or a standalone
 * sniff), laid out as Wireshark's main window, and the PCAP files tab for
 * captures read from disk.
 */
export function PacketInspectorPage() {
  const dialogLabels = useDialogLabels();
  const { t } = useTranslation('pages');
  const { t: tCommon } = useTranslation('common');
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const view = searchParams.get('view') === 'files' ? 'files' : 'live';
  // Scoped to the scenario this browser picked in the header, not to whichever
  // one the daemon reports at the top level: switching scenario has to move
  // the stream, the export and the interface readout with it.
  const { selectedSession, sessionId } = useAppContext();
  // A failed poll read as "not capturing" — so a running capture appeared to stop.
  const {
    data: captureStatus,
    error: captureError,
    refetch: refetchCapture,
  } = useCaptureResource();
  useResourceError(captureError, t('packets.captureStatusFailed'));
  const simRunning = sessionId !== null;
  const captureRunning = captureStatus?.running === true;
  const streamActive = simRunning || captureRunning;
  const activeInterface = simRunning
    ? selectedSession?.interface
    : captureRunning
      ? captureStatus?.interface
      : undefined;

  const buffer = usePacketBuffer();
  const [autoScroll, setAutoScroll] = useState(true);
  const [showStopCaptureConfirm, setShowStopCaptureConfirm] = useState(false);
  const [stoppingCapture, setStoppingCapture] = useState(false);
  // Why the daemon refused to stop the capture; kept until the capture changes.
  const stopFailure = useActionFailure([captureStatus?.interface]);

  // Stopping the standalone capture ends the only source of live frames on
  // this page and cannot be undone without restarting on the interface, so
  // it asks first.
  const handleStopCaptureConfirmed = useCallback(async () => {
    setStoppingCapture(true);
    stopFailure.clear();
    try {
      await stopStandaloneCapture();
      refetchCapture();
      setShowStopCaptureConfirm(false);
    } catch (err) {
      stopFailure.fail(err);
      setShowStopCaptureConfirm(false);
    } finally {
      setStoppingCapture(false);
    }
  }, [refetchCapture, stopFailure.clear, stopFailure.fail]);

  // Gated the same way the packet stream is: a session listed but no longer
  // running has no ring, and the export would 404 into a toast.
  const exportSessionId = simRunning ? (sessionId ?? undefined) : undefined;
  const { exportPcap: handleExportPcap, exportFailure } = useCaptureExport(exportSessionId);

  const { appendPacket } = buffer;
  const { connected, reconnect } = usePacketStream({
    // Kept open on the PCAP files tab too, so switching tabs loses no frames.
    enabled: streamActive,
    sessionId: exportSessionId,
    onMessage: useCallback(
      (data: unknown) => {
        if (isPacketStreamEvent(data))
          appendPacket(packetFromStreamEvent(data.data, data.timestamp));
      },
      [appendPacket],
    ),
  });

  const tab = (id: 'live' | 'files', label: string, icon: React.ReactNode) => (
    <button
      type="button"
      role="tab"
      aria-selected={view === id}
      onClick={() => setSearchParams(id === 'files' ? { view: 'files' } : {}, { replace: true })}
      className={cx(
        'flex items-center gap-1.5 rounded px-3 py-compact-md text-xs font-medium transition-colors',
        view === id
          ? 'bg-brand-primary/20 text-brand-primary-strong'
          : 'text-text-muted hover:bg-surface-hover hover:text-text-primary',
      )}
    >
      {icon}
      {label}
    </button>
  );

  const toolbar = (
    <>
      <Button
        variant="primary"
        size="sm"
        onClick={buffer.togglePause}
        icon={
          buffer.paused ? <Play className={iconSizes.md} /> : <Pause className={iconSizes.md} />
        }
      >
        {buffer.paused ? tCommon('buttons.resume') : tCommon('buttons.pause')}
      </Button>
      <Button
        variant="ghost"
        size="sm"
        onClick={buffer.clearPackets}
        icon={<Trash2 className={iconSizes.md} />}
        disabled={buffer.retained.length === 0}
      >
        {tCommon('buttons.clear')}
      </Button>
      <Tooltip text={t('capture.toolbar.autoScroll')}>
        <Button
          variant="ghost"
          size="sm"
          iconOnly
          icon={
            <ArrowDownToLine className={cx(iconSizes.md, autoScroll && 'text-brand-primary')} />
          }
          aria-label={t('capture.toolbar.autoScroll')}
          aria-pressed={autoScroll}
          onClick={() => setAutoScroll(!autoScroll)}
        />
      </Tooltip>
      <ActionButton
        variant="ghost"
        size="sm"
        onClick={handleExportPcap}
        icon={<FileDown className={iconSizes.md} />}
        disabled={!exportSessionId}
        title={t('packets.inspector.exportPcapButtonTitle')}
      >
        {t('capture.toolbar.savePcapng')}
      </ActionButton>
      {captureRunning && !simRunning && (
        <ActionButton
          action="stop"
          variant="destructive"
          size="sm"
          onClick={() => setShowStopCaptureConfirm(true)}
        >
          {t('packets.inspector.stopCaptureButton')}
        </ActionButton>
      )}
      {!connected && (
        <Button variant="secondary" size="sm" onClick={reconnect}>
          {t('packets.inspector.reconnectButton')}
        </Button>
      )}
    </>
  );

  const status = (
    <>
      <span data-testid="capture-interface">
        {captureRunning && !simRunning
          ? t('capture.status.standalone', { iface: activeInterface ?? '—' })
          : t('capture.status.live', { iface: activeInterface ?? '—' })}
        {' · '}
        {connected
          ? t('packets.inspector.connectedStatus')
          : t('packets.inspector.connectingStatus')}
      </span>
      {buffer.paused && (
        <span
          className="font-semibold text-status-warning-strong"
          data-testid="packet-buffer-pending"
        >
          {t('capture.status.paused', { count: buffer.pending })}
        </span>
      )}
      {buffer.evicted > 0 && (
        <span data-testid="packet-buffer-evictions">
          {t('packets.inspector.evictedCount', { count: buffer.evicted, limit: MAX_PACKETS })}
        </span>
      )}
    </>
  );

  return (
    <div className="stack-lg">
      <div
        className="inline-flex rounded-lg border border-surface-border bg-bg-base/40 p-0.5"
        role="tablist"
        aria-label={t('packets.inspector.viewTabsAriaLabel')}
      >
        {tab('live', t('packets.inspector.liveCaptureTab'), <Radio className="h-3.5 w-3.5" />)}
        {tab('files', t('packets.inspector.pcapFilesTab'), <FileBox className="h-3.5 w-3.5" />)}
      </div>

      {view === 'files' && <PcapAnalyzerPage />}

      {view === 'live' && !streamActive && (
        <>
          <EmptyState
            title={t('capture.empty.noSimulationTitle')}
            hint={t('capture.empty.noSimulationHint')}
            action={
              <Button variant="secondary" size="sm" onClick={() => navigate('/runtime')}>
                {t('capture.empty.openSimulation')}
              </Button>
            }
          />
          <StandaloneCaptureStarter
            onStarted={refetchCapture}
            navigateToSim={() => navigate('/runtime')}
          />
        </>
      )}

      {view === 'live' && streamActive && (
        <>
          <ActionFailure error={stopFailure.error} data-testid="capture-stop-error" />
          <ActionFailure error={exportFailure} data-testid="capture-export-error" />
          <CaptureWorkspace
            packets={buffer.visible}
            toolbar={toolbar}
            status={status}
            autoScroll={autoScroll}
            exportDisplayed={exportDissectionsJson}
            empty={
              <EmptyState
                title={
                  buffer.paused
                    ? t('capture.empty.pausedTitle')
                    : t('capture.empty.waitingTitle', { iface: activeInterface ?? '—' })
                }
                hint={
                  buffer.paused ? t('capture.empty.pausedHint') : t('capture.empty.waitingHint')
                }
              />
            }
          />
          <CollapsibleSection title={t('capture.captureFilter')}>
            <BpfFilterBar />
          </CollapsibleSection>
        </>
      )}

      <ConfirmDialog
        {...dialogLabels}
        open={showStopCaptureConfirm}
        onConfirm={handleStopCaptureConfirmed}
        onCancel={() => setShowStopCaptureConfirm(false)}
        title={t('packets.inspector.stopCaptureConfirmTitle')}
        message={t('packets.inspector.stopCaptureConfirmMessage')}
        confirmLabel={t('packets.inspector.stopCaptureButton')}
        cancelLabel={tCommon('buttons.cancel')}
        confirming={stoppingCapture}
      />
    </div>
  );
}
