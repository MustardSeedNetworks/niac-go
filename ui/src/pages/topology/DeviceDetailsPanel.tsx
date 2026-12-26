import { getTopologyDeviceColor } from '@mustardseednetworks/topology-map';
import { getTopologyDeviceIcon } from '@mustardseednetworks/topology-map/react';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';

/**
 * Device Details Panel Component
 *
 * Displays detailed information about a selected device
 * in the topology visualization.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import { CategoryChip } from '@mustardseednetworks/ui-shared/CategoryChip';
import { X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { TopologyNode } from '../../api/types';
import { iconSizes } from '../../constants/sizes';
import { useAppContext } from '../../contexts/AppContext';
import { sessionPool } from '../runtime/sessionPool';
import { DeviceAttachmentPool } from './DeviceAttachmentPool';

interface DeviceDetailsPanelProps {
  device: TopologyNode | null;
  onClose: () => void;
  onEdit?: (device: TopologyNode) => void;
}

/**
 * DeviceDetailsPanel shows device name, type, IPs, protocols,
 * and provides actions to edit or close.
 */
export function DeviceDetailsPanel({ device, onClose, onEdit }: DeviceDetailsPanelProps) {
  const { t } = useTranslation('pages');
  const { t: tCommon } = useTranslation('common');
  const { sessionId, selectedSession } = useAppContext();
  if (!device) {
    return null;
  }

  const deviceType = device.type ?? 'unknown';
  const Icon = getTopologyDeviceIcon(deviceType);
  const color = getTopologyDeviceColor(deviceType);
  const pool = sessionPool(selectedSession?.fabric);
  const onPool = pool?.ports?.some((port) => port.device === device.name) ?? false;

  return (
    <div className="absolute top-4 right-4 w-80 max-h-[calc(100%-2rem)] overflow-y-auto bg-surface-raised/95 backdrop-blur-sm border border-surface-border rounded-xl pad shadow-2xl z-50">
      <div className="flex items-start justify-between mb-content">
        <div className="flex items-center gap-default">
          <div
            className="pad-xs rounded-lg"
            style={{
              backgroundColor: `color-mix(in srgb, ${color} 20%, transparent)`,
            }}
          >
            <Icon className="w-6 h-6" />
          </div>
          <div>
            <h3 className="heading-4">{device.name}</h3>
            <p className="text-sm text-text-muted capitalize">{device.type}</p>
          </div>
        </div>
        <Tooltip text={t('topology.deviceDetails.closeTitle')}>
          <Button
            variant="ghost"
            size="sm"
            iconOnly
            onClick={onClose}
            aria-label={t('topology.deviceDetails.closeAriaLabel')}
            icon={<X className={iconSizes.md} />}
          />
        </Tooltip>
      </div>

      {device.ips && device.ips.length > 0 && (
        <div className="mb-heading">
          <div className="text-xs text-text-muted uppercase tracking-wide mb-tight">
            {t('devices.ipAddressesHeader')}
          </div>
          <div className="stack-xs">
            {device.ips.map((ip) => (
              <code key={ip} className="block text-sm text-status-info font-mono">
                {ip}
              </code>
            ))}
          </div>
        </div>
      )}

      {device.protocols && device.protocols.length > 0 && (
        <div className="mb-content">
          <div className="text-xs text-text-muted uppercase tracking-wide mb-tight">
            {t('packets.stats.protocols')}
          </div>
          <div className="flex flex-wrap gap-tight">
            {device.protocols.map((proto) => (
              <CategoryChip key={proto} label={proto} />
            ))}
          </div>
        </div>
      )}

      {sessionId && pool && onPool && (
        <DeviceAttachmentPool sessionId={sessionId} pool={pool} device={device.name} />
      )}

      <div className="flex gap-compact">
        <Button variant="primary" size="sm" onClick={() => onEdit?.(device)} className="flex-1">
          {t('deviceEditor.editLabel')}
        </Button>
        <Button variant="secondary" size="sm" onClick={onClose}>
          {tCommon('buttons.close')}
        </Button>
      </div>
    </div>
  );
}
