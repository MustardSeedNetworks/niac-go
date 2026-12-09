import { Activity, Download, FileCog } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router';
import { fetchConfig } from '../../api/client';
import type { SimulationStatus } from '../../api/types';
import { StatBlock } from '../../components/StatBlock';
import { iconSizes } from '../../constants/sizes';
import { useActionFailure } from '../../hooks/useActionFailure';
import type { TFunction } from '../../i18n';
import { Button } from '../../shared/Button';
import { Card } from '../../shared/Card';
import { StatusPill } from '../../shared/StatusPill';
import { ActionButton } from '../../ui/ActionButton';
import { ActionFailure } from '../../ui/ActionFailure';
import { SmallText } from '../../ui/Typography';
import { formatTime, formatUptime } from '../../utils/format';

export interface RunningSimulationCardProps {
  simStatus: Pick<
    SimulationStatus,
    | 'interface'
    | 'configName'
    | 'configPath'
    | 'deviceCount'
    | 'uptimeSeconds'
    | 'startedAt'
    | 'fabric'
  >;
  stopping: boolean;
  onStop: () => void;
  /** Success-only status text; failures are surfaced as toasts. */
  message: string | null;
}

/**
 * RunningSimulationCard — the "simulation is live" card. Lives
 * alongside RuntimeControlPage in pages/runtime/ so the page-level
 * file reads as a clean Start/Stop flow without 100+ lines of
 * Stat-block markup.
 */
export function RunningSimulationCard({
  simStatus,
  stopping,
  onStop,
  message,
}: RunningSimulationCardProps) {
  const { t } = useTranslation('pages');
  const { t: tCommon } = useTranslation('common');
  const navigate = useNavigate();
  const downloadFailure = useActionFailure([simStatus.startedAt]);

  const handleDownload = async () => {
    downloadFailure.clear();
    try {
      const doc = await fetchConfig();
      const blob = new Blob([doc.content], { type: 'application/x-yaml' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = doc.filename || 'niac-config.yaml';
      link.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      downloadFailure.fail(err);
    }
  };

  return (
    <Card
      title={t('runtime.running.title')}
      headerAction={<StatusPill tone="success" label={t('runtime.running.active')} />}
      data-testid="running-simulation-card"
    >
      <div className="stack-lg">
        <div className="grid gap-comfortable md:grid-cols-2 lg:grid-cols-3">
          <StatBlock
            label={tCommon('labels.interface')}
            value={simStatus.interface || '—'}
            helper={t('runtime.running.interfaceHelper')}
          />
          <StatBlock
            label={tCommon('labels.config')}
            value={simStatus.configName || '—'}
            helper={simStatus.configPath || t('runtime.running.configHelper')}
          />
          <StatBlock
            label={tCommon('labels.devices')}
            value={simStatus.deviceCount.toString()}
            helper={t('runtime.running.devicesHelper')}
          />
          <StatBlock
            label={t('runtime.running.uptimeLabel')}
            value={formatUptime(simStatus.uptimeSeconds)}
            helper={t('runtime.running.uptimeHelper')}
          />
          <StatBlock
            label={t('runtime.running.startedLabel')}
            value={simStatus.startedAt ? formatTime(simStatus.startedAt) : '—'}
            helper={t('runtime.running.startedHelper')}
          />
        </div>

        {simStatus.fabric && (
          <div className="stack border-t border-hairline pt-4">
            <div className="flex flex-wrap gap-default text-sm text-text-secondary">
              <span>
                {t('runtime.fabric.attachment')}: {simStatus.fabric.topology.binding.attachment}
              </span>
              <span>
                {t('runtime.fabric.physicalVlan')}:{' '}
                {simStatus.fabric.topology.binding.physicalVlan ?? t('runtime.fabric.untagged')}
              </span>
              <span>
                {t('runtime.fabric.forwarded')}: {simStatus.fabric.forwarded}
              </span>
              <span>
                {t('runtime.fabric.drops')}: {simStatus.fabric.drops}
              </span>
              <span>
                {t('runtime.fabric.received')}: {simStatus.fabric.received}
              </span>
              <span>
                {t('runtime.fabric.transmitted')}: {simStatus.fabric.transmitted}
              </span>
            </div>
            {simStatus.fabric.dropReasons && (
              <p className="text-sm text-text-secondary" data-testid="fabric-drop-reasons">
                {t('runtime.fabric.dropReasons')}:{' '}
                {Object.entries(simStatus.fabric.dropReasons)
                  .sort(([, a], [, b]) => b - a)
                  .map(([reason, count]) => `${dropReasonLabel(t, reason)} ${count}`)
                  .join(' · ')}
              </p>
            )}
            <div className="grid gap-default lg:grid-cols-2">
              <div>
                <SmallText className="text-text-muted uppercase">
                  {t('runtime.fabric.virtualNetworks')}
                </SmallText>
                <ul className="mt-tight text-sm text-text-primary">
                  {(simStatus.fabric.topology.networks ?? []).map((network) => (
                    <li key={network.name}>
                      {network.name} · {network.prefix} · {t('runtime.fabric.virtualVlan')}:{' '}
                      {network.virtualVlan ?? t('runtime.fabric.none')}
                    </li>
                  ))}
                </ul>
              </div>
              <div>
                <SmallText className="text-text-muted uppercase">
                  {t('runtime.fabric.routes')}
                </SmallText>
                <ul className="mt-tight text-sm text-text-primary">
                  {(simStatus.fabric.topology.routes ?? []).map((route) => (
                    <li key={`${route.device}-${route.destination}-${route.via}`}>
                      {route.device}: {route.destination} → {route.via}
                    </li>
                  ))}
                </ul>
              </div>
            </div>
          </div>
        )}

        {message && <SmallText className="text-status-success">{message}</SmallText>}

        <div className="flex flex-wrap gap-default">
          {/* While a simulation runs, stopping it is the page's primary
              action — it was drawn as an outline beside two ghosts, so the
              running card had no primary at all. Red because it ends the
              run; it is confirmed before it fires. */}
          <ActionButton
            action="stop"
            variant="destructive"
            disabled={stopping}
            onClick={onStop}
            data-testid="runtime-stop"
            icon={<Activity className={iconSizes.md} />}
          >
            {stopping ? t('runtime.running.stoppingLabel') : t('runtime.running.stopButton')}
          </ActionButton>
          <Button
            variant="ghost"
            icon={<FileCog className={iconSizes.md} />}
            onClick={() => navigate('/devices')}
          >
            {t('runtime.running.viewDevices')}
          </Button>
          <ActionButton
            variant="ghost"
            icon={<Download className={iconSizes.md} />}
            onClick={handleDownload}
            data-testid="runtime-download-yaml"
            title={t('runtime.running.downloadYamlTitle')}
          >
            {t('runtime.running.downloadYaml')}
          </ActionButton>
        </div>
        <ActionFailure error={downloadFailure.error} data-testid="runtime-download-error" />
      </div>
    </Card>
  );
}

/**
 * The words for one fabric drop reason. Each key is written out so the
 * catalog extractor keeps it; a reason this build does not know shows as-is.
 */
function dropReasonLabel(t: TFunction<'pages'>, reason: string): string {
  switch (reason) {
    case 'discovery_not_on_attachment':
      return t('runtime.fabric.dropReason.discovery_not_on_attachment');
    case 'egress_rejected':
      return t('runtime.fabric.dropReason.egress_rejected');
    case 'send_queue_full':
      return t('runtime.fabric.dropReason.send_queue_full');
    case 'receive_queue_full':
      return t('runtime.fabric.dropReason.receive_queue_full');
    case 'physical_vlan_rejected':
      return t('runtime.fabric.dropReason.physical_vlan_rejected');
    case 'stack_stopped':
      return t('runtime.fabric.dropReason.stack_stopped');
    case 'ttl_expired':
      return t('runtime.fabric.dropReason.ttl_expired');
    case 'invalid_ipv4_checksum':
      return t('runtime.fabric.dropReason.invalid_ipv4_checksum');
    case 'attachment_source_rejected':
      return t('runtime.fabric.dropReason.attachment_source_rejected');
    case 'no_route':
      return t('runtime.fabric.dropReason.no_route');
    default:
      return reason;
  }
}
