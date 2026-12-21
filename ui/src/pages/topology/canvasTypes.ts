import type { EdgeTypes, NodeTypes } from '@xyflow/react';
import { DeviceNode } from './DeviceNode';
import { GroupNode } from './GroupNode';
import { TrunkEdge } from './TrunkEdge';

/**
 * The canvas's node and edge components by type: a device, or a parent's
 * leaves collapsed into one group. Not in the barrel, so a module that imports
 * one topology helper does not pull every canvas component with it.
 */
export const nodeTypes: NodeTypes = {
  device: DeviceNode,
  deviceGroup: GroupNode,
};

export const edgeTypes: EdgeTypes = {
  trunk: TrunkEdge,
};
