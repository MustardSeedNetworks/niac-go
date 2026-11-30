import { describe, expect, it } from 'vitest';
import { goldenPacket } from '../test/capturePackets';
import {
  endpoints,
  filterFor,
  fullTree,
  nodeAt,
  nodeKeys,
  pathForByte,
  subtreeKeys,
  transportPayloadHex,
  visibleRows,
} from './dissection';
import { packetFields } from './filter/evaluator';

const snmp = goldenPacket('SNMP');

describe('fullTree', () => {
  it('puts the Frame line first, as Wireshark does', () => {
    const [frame] = fullTree(snmp);
    expect(frame?.label).toBe('Frame 5: 83 bytes on wire (664 bits), 83 bytes captured (664 bits)');
    expect(frame?.children?.map((c) => c.field)).toEqual([
      'frame.time',
      'frame.time_relative',
      'frame.number',
      'frame.len',
      'frame.cap_len',
      'frame.protocols',
    ]);
    expect(frame?.children?.at(-1)?.value).toBe('eth:ip:udp:snmp');
  });
});

describe('hex highlight mapping', () => {
  const tree = fullTree(snmp);

  it.each([
    // offset, the line a click on that byte selects
    [0, 'Destination: 02:00:00:00:00:0a'],
    [13, 'Type: IPv4 (0x0800)'],
    [30, 'Destination Address: 192.0.2.10'],
    [37, 'Destination Port: 161'],
    [50, 'community: public'],
    [75, 'Object Name: 1.3.6.1.2.1.1.1.0 (iso.3.6.1.2.1.1.1.0)'],
  ])('byte %i selects "%s"', (offset, label) => {
    const path = pathForByte(tree, offset);
    expect(path && nodeAt(tree, path)?.label).toBe(label);
  });

  it('highlights exactly the bytes of the selected field', () => {
    const path = pathForByte(tree, 36);
    const node = path ? nodeAt(tree, path) : undefined;
    expect([node?.start, node?.end]).toEqual([36, 38]);
  });
});

describe('tree expansion', () => {
  const tree = fullTree(snmp);
  const keys = nodeKeys(tree);

  it('shows only layer lines until a layer is opened', () => {
    expect(visibleRows(tree, keys, new Set()).map((r) => r.node.field)).toEqual([
      'frame',
      'eth',
      'ip',
      'udp',
      'snmp',
    ]);
  });

  it('keys a subtree by field chain, so it stays open on the next packet of its kind', () => {
    const response = fullTree(goldenPacket('SNMP', 1));
    const open = new Set(subtreeKeys(tree, keys, '4'));
    const rows = visibleRows(response, nodeKeys(response), open);
    expect(rows.map((r) => r.node.label)).toContain('community: public');
  });
});

describe('columns and filters from the tree', () => {
  it('addresses a frame with no IP layer by MAC', () => {
    expect(endpoints(packetFields(goldenPacket('LLDP')))).toEqual({
      source: '02:00:00:00:00:02',
      destination: '01:80:c2:00:00:0e',
    });
  });

  it.each([
    [{ label: 'udp', field: 'udp', start: 0, end: 0 }, 'udp'],
    [{ label: 'p', field: 'udp.dstport', value: '161', start: 0, end: 0 }, 'udp.dstport == 161'],
    [
      { label: 'm', field: 'eth.src', value: '02:00:00:00:00:01', start: 0, end: 0 },
      'eth.src == 02:00:00:00:00:01',
    ],
    [
      { label: 'o', field: 'snmp.name', value: '1.3.6.1.2.1.1.1.0', start: 0, end: 0 },
      'snmp.name == 1.3.6.1.2.1.1.1.0',
    ],
    [
      { label: 'v6', field: 'ipv6.src', value: '2001:db8::1', start: 0, end: 0 },
      'ipv6.src == 2001:db8::1',
    ],
    [
      { label: 's', field: 'snmp.community', value: 'public', start: 0, end: 0 },
      'snmp.community == "public"',
    ],
    [{ label: 'x', field: '_ws.malformed', start: 0, end: 0 }, null],
  ])('Apply as Filter on %o writes %s', (node, filter) => {
    expect(filterFor(node)).toBe(filter);
  });

  it('follows the transport payload, not the frame', () => {
    expect(transportPayloadHex(snmp)).toBe(snmp.rawData.slice(42 * 2));
    expect(transportPayloadHex(goldenPacket('ARP'))).toBeNull();
  });
});
