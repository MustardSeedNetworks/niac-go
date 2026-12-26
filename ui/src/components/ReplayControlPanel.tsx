import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { StatusPill } from '@mustardseednetworks/ui-shared/StatusPill';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { ReplayRateMode } from '../api/api-response-types';
import { fetchReplayStatus, startReplay, stopReplay } from '../api/client';
import { fetchLibraryPcaps } from '../api/library-client';
import { useApiResource } from '../hooks/useApiResource';
import { ActionButton } from '../ui/ActionButton';
import { SmallText } from '../ui/Typography';
import { formatBytes, formatTime, formatUptime, getErrorMessage } from '../utils/format';

const PERCENT_MAX = 100;

/**
 * Live packets/bytes-sent progress bar for an in-flight replay. Renders
 * "unknown total" copy instead of a fake 0% bar when the backend hasn't
 * reported a packet total yet (percentComplete omitted from the JSON).
 */
function ReplayProgress({
  packetsSent,
  bytesSent,
  packetsTotal,
  percentComplete,
}: {
  packetsSent: number;
  bytesSent: number;
  packetsTotal: number;
  percentComplete?: number;
}) {
  const { t } = useTranslation('pages');
  const hasTotal = packetsTotal > 0 && percentComplete !== undefined;
  const percent = hasTotal ? Math.min(PERCENT_MAX, Math.max(0, percentComplete)) : 0;
  const progress = hasTotal
    ? t('traffic.page.replayProgressLabel', {
        sent: packetsSent,
        total: packetsTotal,
        percent: percent.toFixed(0),
      })
    : t('traffic.page.replayProgressUnknown');

  return (
    <div className="mt-tight" data-testid="replay-progress">
      <div
        className="w-full h-2 bg-surface-raised border border-surface-border rounded-full overflow-hidden"
        role="progressbar"
        aria-valuenow={hasTotal ? percent : undefined}
        aria-valuemin={0}
        aria-valuemax={PERCENT_MAX}
        aria-label={progress}
      >
        <div
          className="h-full bg-status-info transition-[width] duration-300"
          style={{ width: hasTotal ? `${percent}%` : '100%' }}
        />
      </div>
      <SmallText className="text-text-muted">
        {progress}
        {' • '}
        {t('traffic.page.replayProgressBytes', { bytes: formatBytes(bytesSent) })}
      </SmallText>
    </div>
  );
}

export function ReplayControlPanel() {
  const { t } = useTranslation('pages');
  // Hydrates from /api/v1/library/pcaps. The daemon's
  // validatePcapFilePath falls back to ~/.niac/library/pcaps/ when
  // the file isn't in the config-dir allow-list, so passing
  // bare library names like "sample.pcap" to startReplay works
  // without any further translation in the UI.
  const { data: pcapFiles } = useApiResource(fetchLibraryPcaps, ['library', 'pcaps']);
  const { data: replayStatus, refetch: refetchStatus } = useApiResource(
    fetchReplayStatus,
    ['replay'],
    {
      intervalMs: 2000,
    },
  );

  const [selectedFile, setSelectedFile] = useState('');
  const [loopMs, setLoopMs] = useState(0);
  const [scale, setScale] = useState(1.0);
  const [rateMode, setRateMode] = useState<ReplayRateMode>('');
  const [pps, setPps] = useState(0);
  const [mbpsCap, setMbpsCap] = useState(0);
  const [loopCount, setLoopCount] = useState(0);
  const [bpfFilter, setBpfFilter] = useState('');
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [message, setMessage] = useState<{
    type: 'success' | 'error';
    text: string;
  } | null>(null);

  const handleStart = async () => {
    if (!selectedFile) {
      setMessage({ type: 'error', text: t('traffic.page.replayNoFileError') });
      return;
    }

    setIsSubmitting(true);
    setMessage(null);

    try {
      await startReplay({
        file: selectedFile,
        loopMs: loopMs,
        scale: scale,
        rateMode: rateMode || undefined,
        pps: rateMode === 'pps' ? pps : undefined,
        mbpsCap: rateMode === 'mbps' ? mbpsCap : undefined,
        loopCount: loopCount || undefined,
        bpfFilter: bpfFilter.trim() || undefined,
      });
      setMessage({ type: 'success', text: t('traffic.page.replayStartSuccess') });
      refetchStatus();
    } catch (err: unknown) {
      setMessage({
        type: 'error',
        text: getErrorMessage(err) || t('traffic.page.replayStartError'),
      });
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleStop = async () => {
    setIsSubmitting(true);
    try {
      await stopReplay();
      setMessage({ type: 'success', text: t('traffic.page.replayStopSuccess') });
      refetchStatus();
    } catch (err: unknown) {
      setMessage({
        type: 'error',
        text: getErrorMessage(err) || t('traffic.page.replayStopError'),
      });
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <div className="stack-lg">
      {/* Status Card */}
      {replayStatus?.running && (
        <Card>
          <div>
            <div className="flex-between">
              <div>
                <div className="flex items-center gap-compact mb-tight">
                  <StatusPill tone="success" label={t('traffic.page.replayStatusRunning')} />
                  <span className="font-medium">{replayStatus.file}</span>
                </div>
                <SmallText className="text-text-muted">
                  {t('traffic.page.replayStarted', {
                    time: replayStatus.startedAt
                      ? formatTime(replayStatus.startedAt)
                      : t('traffic.page.replayStartedUnknown'),
                  })}
                  {replayStatus.loopMs > 0 &&
                    ` • ${t('traffic.page.replayLoopingEvery', { ms: replayStatus.loopMs })}`}
                  {replayStatus.scale !== 1.0 &&
                    ` • ${t('traffic.page.replayScaleTag', { scale: replayStatus.scale })}`}
                  {replayStatus.rateMode &&
                    replayStatus.rateMode !== 'timing' &&
                    ` • ${t('traffic.page.replayRateTag', { mode: replayStatus.rateMode })}`}
                  {(replayStatus.loopCount ?? 0) > 0 &&
                    ` • ${t('traffic.page.replayLoopTag', { value: replayStatus.loopCount })}`}
                  {replayStatus.bpfFilter &&
                    ` • ${t('traffic.page.replayFilterTag', { filter: replayStatus.bpfFilter })}`}
                  {(replayStatus.passes ?? 0) > 1 &&
                    ` • ${t('traffic.page.replayIterationTag', { n: replayStatus.passes })}`}
                  {(replayStatus.packetsFiltered ?? 0) > 0 &&
                    ` • ${t('traffic.page.replayFilteredTag', { n: replayStatus.packetsFiltered })}`}
                </SmallText>
                {replayStatus.nextPacketMs !== undefined && (
                  <SmallText>
                    {t('traffic.page.replayPause', {
                      time: formatUptime(replayStatus.nextPacketMs / 1000),
                    })}
                  </SmallText>
                )}
                <ReplayProgress
                  packetsSent={replayStatus.packetsSent}
                  bytesSent={replayStatus.bytesSent}
                  packetsTotal={replayStatus.packetsTotal}
                  percentComplete={replayStatus.percentComplete}
                />
              </div>
              <ActionButton
                action="stop"
                variant="secondary"
                onClick={handleStop}
                data-testid="replay-stop"
                disabled={isSubmitting}
              >
                {t('traffic.page.replayStopButton')}
              </ActionButton>
            </div>
          </div>
        </Card>
      )}

      {/* Control Card */}
      <Card
        title={t('traffic.page.pcapReplayTitle')}
        subtitle={t('traffic.page.pcapReplayDescription')}
      >
        <div className="stack-lg">
          <div className="grid grid-cols-1 md:grid-cols-2 gap-comfortable">
            {/* File Selector */}
            <FormField
              label={t('traffic.page.replayFileLabel')}
              id="replay-file"
              className="col-span-full"
            >
              <Select
                id="replay-file"
                data-testid="replay-file"
                value={selectedFile}
                onChange={(e) => setSelectedFile(e.target.value)}
                disabled={replayStatus?.running}
              >
                <option value="">{t('traffic.page.replayFileSelectPrompt')}</option>
                {pcapFiles?.map((file) => (
                  <option key={file.name} value={file.name}>
                    {t('traffic.page.replayFileOption', {
                      name: file.name,
                      size: (file.sizeBytes / 1024).toFixed(1),
                    })}
                  </option>
                ))}
              </Select>
            </FormField>

            {/* Loop Interval */}
            <FormField label={t('traffic.page.replayLoopIntervalLabel')} id="replay-loop">
              <Input
                id="replay-loop"
                data-testid="replay-loop-interval"
                type="number"
                min="0"
                step="1000"
                value={loopMs}
                onChange={(e) => setLoopMs(Number.parseInt(e.target.value, 10) || 0)}
                placeholder={t('traffic.page.replayLoopIntervalPlaceholder')}
                disabled={replayStatus?.running}
              />
              <SmallText className="text-text-muted">
                {t('traffic.page.replayLoopIntervalHelp')}
              </SmallText>
            </FormField>

            {/* Time Scale */}
            <FormField label={t('traffic.page.replayTimeScaleLabel')} id="replay-scale">
              <Input
                id="replay-scale"
                type="number"
                min="0.1"
                max="10"
                step="0.1"
                value={scale}
                onChange={(e) => setScale(Number.parseFloat(e.target.value) || 1.0)}
                disabled={replayStatus?.running}
              />
              <SmallText className="text-text-muted">
                {t('traffic.page.replayTimeScaleHelp')}
              </SmallText>
            </FormField>

            {/* Rate Mode */}
            <FormField label={t('traffic.page.replayRateModeLabel')} id="replay-rate-mode">
              <Select
                id="replay-rate-mode"
                data-testid="replay-rate-mode"
                value={rateMode}
                onChange={(e) => setRateMode(e.target.value as ReplayRateMode)}
                disabled={replayStatus?.running}
              >
                <option value="">{t('traffic.page.replayRateModeTiming')}</option>
                <option value="topspeed">{t('traffic.page.replayRateModeTopspeed')}</option>
                <option value="pps">{t('traffic.page.replayRateModePps')}</option>
                <option value="mbps">{t('traffic.page.replayRateModeMbps')}</option>
              </Select>
              <SmallText className="text-text-muted">
                {t('traffic.page.replayRateModeHelp')}
              </SmallText>
            </FormField>

            {/* Rate parameter: pps or Mbps, shown for the matching mode */}
            {rateMode === 'pps' && (
              <FormField label={t('traffic.page.replayPpsLabel')} id="replay-pps">
                <Input
                  id="replay-pps"
                  data-testid="replay-pps"
                  type="number"
                  min="1"
                  step="100"
                  value={pps}
                  onChange={(e) => setPps(Number.parseFloat(e.target.value) || 0)}
                  disabled={replayStatus?.running}
                />
                <SmallText className="text-text-muted">{t('traffic.page.replayPpsHelp')}</SmallText>
              </FormField>
            )}
            {rateMode === 'mbps' && (
              <FormField label={t('traffic.page.replayMbpsLabel')} id="replay-mbps">
                <Input
                  id="replay-mbps"
                  type="number"
                  min="0.1"
                  step="1"
                  value={mbpsCap}
                  onChange={(e) => setMbpsCap(Number.parseFloat(e.target.value) || 0)}
                  disabled={replayStatus?.running}
                />
                <SmallText className="text-text-muted">
                  {t('traffic.page.replayMbpsHelp')}
                </SmallText>
              </FormField>
            )}

            {/* Loop Count */}
            <FormField label={t('traffic.page.replayLoopCountLabel')} id="replay-loop-count">
              <Input
                id="replay-loop-count"
                type="number"
                min="0"
                step="1"
                value={loopCount}
                onChange={(e) => setLoopCount(Number.parseInt(e.target.value, 10) || 0)}
                placeholder={t('traffic.page.replayLoopCountPlaceholder')}
                disabled={replayStatus?.running}
              />
              <SmallText className="text-text-muted">
                {t('traffic.page.replayLoopCountHelp')}
              </SmallText>
            </FormField>

            {/* BPF Filter */}
            <FormField
              label={t('traffic.page.replayBpfLabel')}
              id="replay-bpf"
              className="col-span-full"
            >
              <Input
                id="replay-bpf"
                type="text"
                value={bpfFilter}
                onChange={(e) => setBpfFilter(e.target.value)}
                placeholder={t('traffic.page.replayBpfPlaceholder')}
                disabled={replayStatus?.running}
              />
              <SmallText className="text-text-muted">{t('traffic.page.replayBpfHelp')}</SmallText>
            </FormField>
          </div>

          {(replayStatus?.packetsNotEthernet ?? 0) > 0 && (
            <Alert tone="warning">
              {t('traffic.page.replayNotEthernet', {
                count: replayStatus?.packetsNotEthernet,
                file: replayStatus?.file,
              })}
            </Alert>
          )}

          {replayStatus?.damagedAfter !== undefined && (
            <Alert tone="warning">
              {t('traffic.page.replayDamaged', {
                file: replayStatus.file,
                packet: replayStatus.damagedAfter,
              })}
            </Alert>
          )}

          {replayStatus?.error && (
            <Alert tone="error">
              {t('traffic.page.replayEndedEarly', {
                file: replayStatus.file,
                error: replayStatus.error,
              })}
            </Alert>
          )}

          {/* Message Display */}
          {message && <Alert tone={message.type}>{message.text}</Alert>}

          {/* Action Button */}
          {!replayStatus?.running && (
            <ActionButton
              action="start"
              variant="secondary"
              onClick={handleStart}
              data-testid="replay-start"
              disabled={isSubmitting}
              className="w-full"
            >
              {isSubmitting
                ? t('traffic.page.replayStarting')
                : t('traffic.page.replayStartButton')}
            </ActionButton>
          )}
        </div>
      </Card>
    </div>
  );
}
