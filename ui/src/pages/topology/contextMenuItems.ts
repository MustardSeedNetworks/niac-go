import { groupId, type LinkEdge } from '@mustardseednetworks/topology-map';
import type { useNavigate } from 'react-router';
import type { TopologyNode } from '../../api/types';
import type { TFunction } from '../../i18n';
import type { ContextMenuItem } from './ContextMenu';

/**
 * Discriminated union of context-menu targets. Render-time exhaustive
 * checks catch missing handlers in contextMenuItems() below.
 */
export type ContextMenuTarget =
  | { kind: 'node'; nodeId: string }
  | { kind: 'edge'; edgeId: string }
  | { kind: 'pane' };

/**
 * ContextMenuCtx is the bag of callbacks + state a menu item handler
 * needs to actually do its work — held by TopologyPage and passed in
 * each time the menu opens so we don't have to plumb ten props
 * through ContextMenu itself.
 */
export interface ContextMenuCtx {
  t: TFunction<'pages'>;
  edges: LinkEdge[];
  hideDevice: (name: string) => void;
  navigate: ReturnType<typeof useNavigate>;
  setFocusedNodeId: (next: ((curr: string | null) => string | null) | string | null) => void;
  setSelectedDevice: (device: TopologyNode | null) => void;
  devices: TopologyNode[] | null;
  handleResetLayout: () => void;
  handleExport: () => void;
  copyToClipboard: (text: string) => void;
  /** Groups the operator expanded; a parent of one offers to collapse it. */
  expandedGroups: ReadonlySet<string>;
  collapseGroup: (id: string) => void;
}

/**
 * contextMenuItems builds the action list for a given menu target.
 * Factored out of the render path so the JSX stays tight and so each
 * menu's items are produced in one place rather than scattered inline.
 *
 * Item presence is data-driven — e.g. "Edit YAML" only appears when
 * the daemon knows the device (the menu was opened on a node whose
 * name is in the devices list), and the VLAN action only appears
 * when the edge carries vlan data.
 *
 * Lives in its own file so TopologyPage.tsx stays under the 800-line
 * file-size red-flag threshold.
 */
export function contextMenuItems(menu: ContextMenuTarget, ctx: ContextMenuCtx): ContextMenuItem[] {
  switch (menu.kind) {
    case 'node':
      return nodeMenuItems(menu.nodeId, ctx);
    case 'edge':
      return edgeMenuItems(menu.edgeId, ctx);
    default:
      return paneMenuItems(ctx);
  }
}

function nodeMenuItems(nodeId: string, ctx: ContextMenuCtx): ContextMenuItem[] {
  const device = ctx.devices?.find((d) => d.name === nodeId);
  const group = groupId(nodeId);
  const collapse: ContextMenuItem[] = ctx.expandedGroups.has(group)
    ? [
        {
          key: 'collapse-group',
          label: ctx.t('topology.contextMenu.collapseGroup'),
          onSelect: () => ctx.collapseGroup(group),
        },
      ]
    : [];
  return [
    {
      key: 'view',
      label: ctx.t('topology.contextMenu.viewDetails'),
      onSelect: () => {
        if (device) ctx.setSelectedDevice(device);
      },
      disabled: !device,
    },
    {
      key: 'edit',
      label: ctx.t('topology.contextMenu.editYaml'),
      hint: ctx.t('topology.contextMenu.editYamlHint'),
      onSelect: () => ctx.navigate(`/device-config/${nodeId}`),
    },
    {
      key: 'focus',
      label: ctx.t('topology.contextMenu.focusNeighborhood'),
      onSelect: () =>
        ctx.setFocusedNodeId((curr: string | null) => (curr === nodeId ? null : nodeId)),
    },
    ...collapse,
    {
      key: 'copy-name',
      label: ctx.t('topology.contextMenu.copyName'),
      onSelect: () => ctx.copyToClipboard(nodeId),
      separatorBefore: true,
    },
    {
      key: 'hide',
      label: ctx.t('topology.contextMenu.hideFromView'),
      hint: ctx.t('topology.contextMenu.hideFromViewHint'),
      destructive: true,
      onSelect: () => ctx.hideDevice(nodeId),
      separatorBefore: true,
    },
  ];
}

function edgeMenuItems(edgeId: string, ctx: ContextMenuCtx): ContextMenuItem[] {
  const edge = ctx.edges.find((e) => e.id === edgeId);
  const ifacePair =
    edge?.data?.sourceInterface || edge?.data?.targetInterface
      ? `${edge?.source}:${edge?.data?.sourceInterface ?? '?'} ↔ ${edge?.target}:${edge?.data?.targetInterface ?? '?'}`
      : `${edge?.source} ↔ ${edge?.target}`;
  const items: ContextMenuItem[] = [
    {
      key: 'copy-pair',
      label: ctx.t('topology.contextMenu.copyInterfacePair'),
      onSelect: () => ctx.copyToClipboard(ifacePair),
    },
  ];
  // Only show VLAN actions when the edge actually carries VLAN data —
  // keeps the menu short for access links / discovered edges that
  // have nothing VLAN-shaped to filter on.
  if (edge?.data?.vlans && edge.data.vlans.length > 0) {
    const vlanList = edge.data.vlans.join(',');
    items.push({
      key: 'copy-vlans',
      label: ctx.t('topology.contextMenu.copyVlanList', { count: edge.data.vlans.length }),
      onSelect: () => ctx.copyToClipboard(vlanList),
    });
  }
  return items;
}

function paneMenuItems(ctx: ContextMenuCtx): ContextMenuItem[] {
  return [
    {
      key: 'export',
      label: ctx.t('topology.actionsMenu.exportJson'),
      onSelect: ctx.handleExport,
    },
    {
      key: 'reset',
      label: ctx.t('topology.contextMenu.resetLayout'),
      hint: ctx.t('topology.contextMenu.resetLayoutHint'),
      destructive: true,
      onSelect: ctx.handleResetLayout,
      separatorBefore: true,
    },
  ];
}
