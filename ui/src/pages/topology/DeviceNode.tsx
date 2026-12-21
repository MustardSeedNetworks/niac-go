import type { DeviceNodeData } from '@mustardseednetworks/topology-map';
import { DeviceSymbolNode } from '@mustardseednetworks/topology-map/react';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { memo, useContext } from 'react';
import { useTranslation } from 'react-i18next';
import { TopologyCanvasContext } from './canvasContext';

interface DeviceNodeProps {
  id: string;
  data: DeviceNodeData;
  selected?: boolean;
}

/**
 * DeviceNode is the canvas node: the shared device symbol, described in NIAC's
 * words. The symbol and its name are all the canvas draws (#2056), so the IPs
 * and protocols live on the tooltip and the accessible name, one hover away.
 */
export const DeviceNode = memo(function DeviceNode({ id, data, selected }: DeviceNodeProps) {
  const { t } = useTranslation('pages');
  const { visibleNames } = useContext(TopologyCanvasContext);

  const tooltipLines: string[] = [
    t('topology.deviceNode.tooltipSummary', { label: data.label, type: data.type }),
  ];
  if (data.ips && data.ips.length > 0) {
    tooltipLines.push(t('topology.deviceNode.tooltipIps', { ips: data.ips.join(', ') }));
  }
  if (data.protocols && data.protocols.length > 0) {
    tooltipLines.push(
      t('topology.deviceNode.tooltipProtocols', { protocols: data.protocols.join(', ') }),
    );
  }
  const tooltip = tooltipLines.join('\n');

  return (
    <Tooltip text={tooltip}>
      <DeviceSymbolNode
        data={data}
        selected={selected}
        description={tooltip}
        nameVisible={visibleNames?.has(id) ?? true}
      />
    </Tooltip>
  );
});
