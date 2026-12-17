import { Card } from '@mustardseednetworks/ui-shared/Card';
import { StatusPill } from '@mustardseednetworks/ui-shared/StatusPill';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { useTranslation } from 'react-i18next';
import type { SimulationStatus } from '../../api/types';
import type { TFunction } from '../../i18n';
import { HostWarnings } from '../../ui/HostWarnings';
import { SmallText } from '../../ui/Typography';
import { WhatsHappeningNow } from './WhatsHappeningNow';

export interface RunningSimulationCardProps {
  simStatus: Pick<
    SimulationStatus,
    'interface' | 'configName' | 'uptimeSeconds' | 'startedAt' | 'fabric' | 'warnings'
  >;
  /** Success-only status text; failures are surfaced as toasts. */
  message: string | null;
}

/**
 * RunningSimulationCard — what the running scenario is doing, with its
 * networks and routes folded away. Its actions (Stop, Devices, Download)
 * sit on the status band above it, in RunningActions.
 */
export function RunningSimulationCard({ simStatus, message }: RunningSimulationCardProps) {
  const { t } = useTranslation('pages');
  return (
    <Card
      title={t('runtime.running.title')}
      headerAction={<StatusPill tone="success" label={t('runtime.running.active')} />}
      data-testid="running-simulation-card"
    >
      <div className="stack-lg">
        {message && <SmallText className="text-status-success">{message}</SmallText>}

        <HostWarnings warnings={simStatus.warnings} data-testid="running-host-warnings" />

        <WhatsHappeningNow session={simStatus} />

        {simStatus.fabric && (
          <details className="border-t border-hairline pt-3" data-testid="running-fabric-details">
            <summary className="cursor-pointer text-sm font-medium text-text-secondary">
              {t('runtime.fabric.detailsSummary', {
                networks: simStatus.fabric.topology.networks?.length ?? 0,
                routes: simStatus.fabric.topology.routes?.length ?? 0,
              })}
            </summary>
            <div className="stack mt-heading">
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
                <Tooltip text={t('runtime.fabric.dropsHelp')}>
                  <span data-testid="fabric-drops">
                    {t('runtime.fabric.drops')}: {simStatus.fabric.drops}
                  </span>
                </Tooltip>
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
          </details>
        )}
      </div>
    </Card>
  );
}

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
    case 'host_interface_lease':
      return t('runtime.fabric.dropReason.host_interface_lease');
    default:
      return reason;
  }
}
