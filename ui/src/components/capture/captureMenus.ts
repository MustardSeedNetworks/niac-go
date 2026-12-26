import type { TFunction } from 'i18next';
import type { CapturePacket, DissectionNode } from '../../api/packet-types';
import { getStreamFilter } from '../../utils/conversations';
import { endpoints, filterFor } from '../../utils/dissection';
import { packetFields } from '../../utils/filter/evaluator';
import type { MenuGroup } from './ContextMenu';

export interface MenuActions {
  /** Write a filter into the bar; `apply` also runs it (Apply vs Prepare). */
  setFilter: (text: string, apply: boolean) => void;
  copy: (text: string) => void;
  followStream: () => void;
}

/**
 * The packet list's right-click menu: Wireshark's Conversation Filter, Follow
 * and Copy entries.
 */
export function packetMenu(
  t: TFunction<'pages'>,
  packet: CapturePacket,
  actions: MenuActions,
): MenuGroup[] {
  const fields = packetFields(packet);
  const first = (field: string) => fields.get(field)?.[0];
  const pair = (field: string, a?: string, b?: string) =>
    a && b ? `${field} == ${a} && ${field} == ${b}` : null;
  const transport = fields.has('tcp') ? 'tcp' : fields.has('udp') ? 'udp' : null;
  const stream = getStreamFilter(packet);
  const conversation = (label: string, filter: string | null) => ({
    label,
    disabled: !filter,
    onSelect: () => filter && actions.setFilter(filter, true),
  });
  const { source, destination } = endpoints(fields);
  const summary = [
    packet.number,
    packet.relativeTime?.toFixed(6) ?? '',
    source,
    destination,
    packet.protocol,
    packet.length,
    packet.info,
  ].join('\t');
  return [
    {
      heading: t('capture.menu.conversationFilter'),
      items: [
        conversation('Ethernet', pair('eth.addr', first('eth.src'), first('eth.dst'))),
        conversation('IPv4', pair('ip.addr', first('ip.src'), first('ip.dst'))),
        conversation('IPv6', pair('ipv6.addr', first('ipv6.src'), first('ipv6.dst'))),
        conversation('TCP', transport === 'tcp' ? stream : null),
        conversation('UDP', transport === 'udp' ? stream : null),
      ],
    },
    {
      heading: t('capture.menu.follow'),
      items: [
        {
          label: t('capture.menu.tcpStream'),
          disabled: transport !== 'tcp',
          onSelect: actions.followStream,
        },
        {
          label: t('capture.menu.udpStream'),
          disabled: transport !== 'udp',
          onSelect: actions.followStream,
        },
      ],
    },
    {
      heading: t('capture.menu.copy'),
      items: [
        { label: t('capture.menu.copySummary'), onSelect: () => actions.copy(summary) },
        {
          label: t('capture.menu.copyHexStream'),
          onSelect: () => actions.copy(packet.rawData.replace(/\s/g, '')),
        },
      ],
    },
  ];
}

/**
 * Combine a field filter with what is already in the bar, as Wireshark's
 * Apply/Prepare as Filter submenu does.
 */
export function combineFilter(
  base: string,
  expression: string,
  mode: 'selected' | 'not' | 'and' | 'or' | 'andNot' | 'orNot',
): string {
  const negated = `!(${expression})`;
  const join = (op: '&&' | '||', expr: string) => (base ? `(${base}) ${op} (${expr})` : expr);
  switch (mode) {
    case 'selected':
      return expression;
    case 'not':
      return negated;
    case 'and':
      return join('&&', expression);
    case 'or':
      return join('||', expression);
    case 'andNot':
      return join('&&', negated);
    case 'orNot':
      return join('||', negated);
  }
}

export interface TreeMenuActions extends Omit<MenuActions, 'followStream'> {
  expandSubtree: (open: boolean) => void;
  expandAll: () => void;
  collapseAll: () => void;
}

/** The packet details right-click menu: Apply/Prepare as Filter, Copy, expansion. */
export function treeMenu(
  t: TFunction<'pages'>,
  node: DissectionNode | undefined,
  base: string,
  actions: TreeMenuActions,
): MenuGroup[] {
  const filter = node ? filterFor(node) : null;
  const combos = (apply: boolean): MenuGroup => {
    const item = (label: string, mode: Parameters<typeof combineFilter>[2]) => ({
      label,
      disabled: !filter,
      onSelect: () => filter && actions.setFilter(combineFilter(base, filter, mode), apply),
    });
    return {
      heading: apply ? t('capture.menu.applyAsFilter') : t('capture.menu.prepareAsFilter'),
      items: [
        item(t('capture.menu.selected'), 'selected'),
        item(t('capture.menu.notSelected'), 'not'),
        item(t('capture.menu.andSelected'), 'and'),
        item(t('capture.menu.orSelected'), 'or'),
        item(t('capture.menu.andNotSelected'), 'andNot'),
        item(t('capture.menu.orNotSelected'), 'orNot'),
      ],
    };
  };
  const copyItem = (label: string, text: string | null | undefined) => ({
    label,
    disabled: !text,
    onSelect: () => text && actions.copy(text),
  });
  return [
    combos(true),
    combos(false),
    {
      heading: t('capture.menu.copy'),
      items: [
        copyItem(t('capture.menu.copyDescription'), node?.label),
        copyItem(t('capture.menu.copyFieldName'), node?.field),
        copyItem(t('capture.menu.copyValue'), node?.value),
        copyItem(t('capture.menu.copyAsFilter'), filter),
      ],
    },
    {
      items: [
        {
          label: t('capture.menu.expandSubtrees'),
          disabled: !node,
          onSelect: () => actions.expandSubtree(true),
        },
        {
          label: t('capture.menu.collapseSubtrees'),
          disabled: !node,
          onSelect: () => actions.expandSubtree(false),
        },
        { label: t('capture.menu.expandAll'), onSelect: actions.expandAll },
        { label: t('capture.menu.collapseAll'), onSelect: actions.collapseAll },
      ],
    },
  ];
}
