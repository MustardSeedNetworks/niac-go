import type { GroupNode as GroupNodeType } from '@mustardseednetworks/topology-map';
import { GroupSymbolNode } from '@mustardseednetworks/topology-map/react';
import type { NodeProps } from '@xyflow/react';
import { memo, useContext } from 'react';
import { useTranslation } from 'react-i18next';
import { TopologyCanvasContext } from './canvasContext';

/** GroupNode is a parent's collapsed leaves, labelled in NIAC's words. */
export const GroupNode = memo(function GroupNode({ id, data, selected }: NodeProps<GroupNodeType>) {
  const { t } = useTranslation('pages');
  const { visibleNames, expandGroup } = useContext(TopologyCanvasContext);
  const count = data.members.length;
  return (
    <GroupSymbolNode
      data={data}
      selected={selected}
      label={t('topology.groupNode.label', { count })}
      description={t('topology.groupNode.description', { count, parent: data.parent })}
      nameVisible={visibleNames?.has(id) ?? true}
      onExpand={() => expandGroup(id)}
    />
  );
});
