import type { CapturePacket, DissectionNode } from '../api/packet-types';

/** Number of captured bytes in the packet's hex. */
export function capturedLength(packet: CapturePacket): number {
  return Math.floor(packet.rawData.replace(/\s/g, '').length / 2);
}

/**
 * The daemon dissects the wire; the Frame line is about the capture itself
 * (number, arrival, lengths), which only the surface that numbered the packet
 * knows, so it is added here, as Wireshark puts it first.
 */
export function frameNode(packet: CapturePacket): DissectionNode {
  const captured = capturedLength(packet);
  const protocols = packet.tree
    .map((node) => node.field)
    .filter((field): field is string => Boolean(field) && field !== '_ws.malformed')
    .join(':');
  const derived = (label: string, field: string, value: string): DissectionNode => ({
    label,
    field,
    value,
    start: 0,
    end: 0,
  });
  return {
    label: `Frame ${packet.number}: ${packet.length} bytes on wire (${packet.length * 8} bits), ${captured} bytes captured (${captured * 8} bits)`,
    field: 'frame',
    start: 0,
    end: captured,
    children: [
      ...(packet.relativeTime === undefined
        ? []
        : [
            derived(`Arrival Time: ${packet.timestamp}`, 'frame.time', packet.timestamp),
            derived(
              `[Time since reference or first frame: ${packet.relativeTime.toFixed(6)} seconds]`,
              'frame.time_relative',
              String(packet.relativeTime),
            ),
          ]),
      derived(`Frame Number: ${packet.number}`, 'frame.number', String(packet.number)),
      derived(
        `Frame Length: ${packet.length} bytes (${packet.length * 8} bits)`,
        'frame.len',
        String(packet.length),
      ),
      derived(
        `Capture Length: ${captured} bytes (${captured * 8} bits)`,
        'frame.cap_len',
        String(captured),
      ),
      derived(`[Protocols in frame: ${protocols}]`, 'frame.protocols', protocols),
    ],
  };
}

/**
 * The fabric decision as the pcapng export writes it into the packet comment
 * (internal/capturering), so the live tree and the saved file read alike.
 */
function fabricComment(packet: CapturePacket): string | null {
  const trace = packet.fabric;
  if (!trace) return null;
  const parts = [`ingress=${trace.ingressNetwork}`];
  if (trace.physicalVlan) parts.push(`physical_vlan=${trace.physicalVlan}`);
  const pairs: [string, string | undefined][] = [
    ['route', trace.routeDecision],
    ['hop', trace.hop],
    ['egress', trace.egressNetwork],
    ['rejection', trace.egressRejectionReason],
  ];
  for (const [key, value] of pairs) if (value) parts.push(`${key}=${value}`);
  return parts.join(' ');
}

/**
 * The tree the details pane shows: packet comments and the Frame line, as
 * Wireshark puts them first, then the daemon's layers.
 */
export function fullTree(packet: CapturePacket): DissectionNode[] {
  const comment = fabricComment(packet);
  const comments: DissectionNode[] = comment
    ? [
        {
          label: 'Packet comments',
          start: 0,
          end: 0,
          children: [{ label: comment, field: 'frame.comment', value: comment, start: 0, end: 0 }],
        },
      ]
    : [];
  return [...comments, frameNode(packet), ...packet.tree];
}

/**
 * A node's address in the tree: child indexes joined by '.', e.g. "2.0.1".
 * Stable for one packet, which is all selection and expansion need.
 */
export type NodePath = string;

export function nodeAt(tree: DissectionNode[], path: NodePath): DissectionNode | undefined {
  let level: DissectionNode[] | undefined = tree;
  let node: DissectionNode | undefined;
  for (const part of path.split('.')) {
    node = level?.[Number(part)];
    level = node?.children;
  }
  return node;
}

/** Visit every node depth-first with its path. */
export function walkTree(
  tree: DissectionNode[],
  visit: (node: DissectionNode, path: NodePath, depth: number) => void,
  prefix = '',
  depth = 0,
): void {
  tree.forEach((node, index) => {
    const path = prefix ? `${prefix}.${index}` : String(index);
    visit(node, path, depth);
    if (node.children) walkTree(node.children, visit, path, depth + 1);
  });
}

/**
 * The deepest node covering a byte: clicking a byte in the hex pane selects
 * the field it belongs to, as Wireshark does. The Frame line covers every
 * byte, so it is only the answer when nothing narrower is.
 */
export function pathForByte(tree: DissectionNode[], offset: number): NodePath | null {
  let bestPath: NodePath | null = null;
  let bestDepth = -1;
  let bestWidth = Number.POSITIVE_INFINITY;
  walkTree(tree, (node, path, depth) => {
    if (node.start === node.end || offset < node.start || offset >= node.end) return;
    const width = node.end - node.start;
    if (depth > bestDepth || (depth === bestDepth && width < bestWidth)) {
      bestPath = path;
      bestDepth = depth;
      bestWidth = width;
    }
  });
  return bestPath;
}

/** Every ancestor path of `path`, outermost first, excluding `path` itself. */
export function ancestorPaths(path: NodePath): NodePath[] {
  const parts = path.split('.');
  return parts.slice(0, -1).map((_, index) => parts.slice(0, index + 1).join('.'));
}

/**
 * The transport payload of a frame, for Follow Stream: the bytes after the
 * TCP or UDP header, which is what Wireshark reassembles. Null when the frame
 * has no transport layer.
 */
export function transportPayloadHex(packet: CapturePacket): string | null {
  const transport = packet.tree.find((node) => node.field === 'tcp' || node.field === 'udp');
  if (!transport) return null;
  return packet.rawData.replace(/\s/g, '').slice(transport.end * 2);
}

/**
 * Every field the packet carries, with all its values: the index the display
 * filter and colouring rules evaluate. A field can repeat (two IP layers, many
 * varbinds), so values are a list and a comparison matches if any value does.
 *
 * Wireshark exposes a few fields that are not lines of the tree; the ones the
 * default colouring rules need are derived here, from values already present.
 */
export function fieldIndex(packet: CapturePacket): Map<string, string[]> {
  const index = new Map<string, string[]>();
  const add = (field: string, value: string) => {
    const values = index.get(field);
    if (values) values.push(value);
    else index.set(field, [value]);
  };
  walkTree(fullTree(packet), (node) => {
    if (node.field) add(node.field, node.value ?? '');
  });
  for (const dst of index.get('eth.dst') ?? []) {
    // The group bit: the low bit of the first octet. Broadcast and multicast.
    const groupBit = String(Number.parseInt(dst.slice(0, 2), 16) & 1);
    add('eth.dst.ig', groupBit);
    add('eth.ig', groupBit);
  }
  const protocol = packet.protocol.toLowerCase();
  if (protocol && !index.has(protocol)) {
    // Protocols the daemon names by well-known port but does not dissect
    // (HTTP, DHCP, NTP …) still answer to their bare name, as in the
    // Protocol column.
    add(`_proto.${protocol}`, '');
  }
  return index;
}

/** Wireshark's Source/Destination columns: network address, else link address. */
export function endpoints(index: Map<string, string[]>): {
  source: string;
  destination: string;
} {
  const first = (...fields: string[]) => {
    for (const field of fields) {
      const value = index.get(field)?.[0];
      if (value) return value;
    }
    return '';
  };
  return {
    // A cooked (SLL) capture records only the sender's link address.
    source: first('ip.src', 'ipv6.src', 'eth.src', 'sll.src.eth'),
    destination: first('ip.dst', 'ipv6.dst', 'eth.dst'),
  };
}

/**
 * Values Wireshark writes bare in a filter: numbers, hex, MAC and IP
 * addresses, OIDs. Anything else is a string and is quoted.
 */
const BARE_VALUE =
  /^(-?\d+(\.\d+)*|0x[0-9a-f]+|([0-9a-f]{2}[:-]){5}[0-9a-f]{2}|[0-9a-f:]*:[0-9a-f:.]+)$/i;

/** Text written into the filter bar for a node, as "Apply as Filter" does. */
export function filterFor(node: DissectionNode): string | null {
  if (!node.field || node.field.startsWith('_ws.')) return null;
  if (node.value === undefined || node.value === '') return node.field;
  const value = BARE_VALUE.test(node.value) ? node.value : JSON.stringify(node.value);
  return `${node.field} == ${value}`;
}

/**
 * A node's identity across packets: the chain of field names (or labels, for
 * lines without one) from the root. Wireshark keeps a subtree open, and the
 * same field selected, as the operator moves between packets of one kind;
 * keying expansion on this rather than on a path is what lets ours do so.
 */
export function nodeKeys(tree: DissectionNode[]): Map<NodePath, string> {
  const keys = new Map<NodePath, string>();
  walkTree(tree, (node, path) => {
    const parent = path.includes('.') ? keys.get(path.slice(0, path.lastIndexOf('.'))) : '';
    keys.set(path, `${parent}/${node.field ?? node.label}`);
  });
  return keys;
}

export interface VisibleRow {
  node: DissectionNode;
  path: NodePath;
  key: string;
  depth: number;
  expandable: boolean;
  expanded: boolean;
}

/** The tree lines currently shown, in order, given which keys are expanded. */
export function visibleRows(
  tree: DissectionNode[],
  keys: Map<NodePath, string>,
  expanded: ReadonlySet<string>,
): VisibleRow[] {
  const rows: VisibleRow[] = [];
  const visit = (nodes: DissectionNode[], prefix: string, depth: number) => {
    nodes.forEach((node, index) => {
      const path = prefix ? `${prefix}.${index}` : String(index);
      const key = keys.get(path) ?? path;
      const expandable = Boolean(node.children?.length);
      const isOpen = expandable && expanded.has(key);
      rows.push({ node, path, key, depth, expandable, expanded: isOpen });
      if (isOpen && node.children) visit(node.children, path, depth + 1);
    });
  };
  visit(tree, '', 0);
  return rows;
}

/** Keys of `path` and every expandable node beneath it. */
export function subtreeKeys(
  tree: DissectionNode[],
  keys: Map<NodePath, string>,
  path: NodePath | null,
): string[] {
  const result: string[] = [];
  walkTree(tree, (node, nodePath) => {
    const inside = path === null || nodePath === path || nodePath.startsWith(`${path}.`);
    const key = keys.get(nodePath);
    if (inside && key && node.children?.length) result.push(key);
  });
  return result;
}
