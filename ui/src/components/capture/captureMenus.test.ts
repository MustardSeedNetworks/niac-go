import type { TFunction } from 'i18next';
import { describe, expect, it, vi } from 'vitest';
import { goldenPacket } from '../../test/capturePackets';
import { combineFilter, packetMenu, treeMenu } from './captureMenus';

const t = ((key: string) => key) as unknown as TFunction<'pages'>;

describe('Apply/Prepare as Filter combinations', () => {
  it.each([
    ['selected', '', 'udp.dstport == 161'],
    ['not', '', '!(udp.dstport == 161)'],
    ['and', '', 'udp.dstport == 161'],
    ['and', 'ip', '(ip) && (udp.dstport == 161)'],
    ['or', 'arp', '(arp) || (udp.dstport == 161)'],
    ['andNot', 'ip', '(ip) && (!(udp.dstport == 161))'],
    ['orNot', 'arp', '(arp) || (!(udp.dstport == 161))'],
  ] as const)('%s with "%s" in the bar', (mode, base, expected) => {
    expect(combineFilter(base, 'udp.dstport == 161', mode)).toBe(expected);
  });
});

describe('packet list menu', () => {
  it('offers the conversations the packet belongs to and nothing else', () => {
    const setFilter = vi.fn();
    const groups = packetMenu(t, goldenPacket('SNMP'), {
      setFilter,
      copy: vi.fn(),
      followStream: vi.fn(),
    });
    const conversation = groups[0]?.items ?? [];
    expect(conversation.map((i) => [i.label, Boolean(i.disabled)])).toEqual([
      ['Ethernet', false],
      ['IPv4', false],
      ['IPv6', true],
      ['TCP', true],
      ['UDP', false],
    ]);
    conversation[1]?.onSelect();
    expect(setFilter).toHaveBeenCalledWith('ip.addr == 192.0.2.1 && ip.addr == 192.0.2.10', true);
  });

  it('copies the summary as Wireshark does, tab-separated', () => {
    const copy = vi.fn();
    const groups = packetMenu(t, goldenPacket('ARP'), {
      setFilter: vi.fn(),
      copy,
      followStream: vi.fn(),
    });
    groups[2]?.items[0]?.onSelect();
    expect(copy).toHaveBeenCalledWith(
      '1\t0.000000\t02:00:00:00:00:01\tff:ff:ff:ff:ff:ff\tARP\t60\tWho has 192.0.2.10? Tell 192.0.2.1',
    );
  });
});

describe('details tree menu', () => {
  it('disables filter items on a line with no field', () => {
    const groups = treeMenu(t, { label: 'Queries', start: 0, end: 0 }, '', {
      setFilter: vi.fn(),
      copy: vi.fn(),
      expandSubtree: vi.fn(),
      expandAll: vi.fn(),
      collapseAll: vi.fn(),
    });
    expect(groups[0]?.items.every((i) => i.disabled)).toBe(true);
  });

  it('Prepare as Filter writes without applying', () => {
    const setFilter = vi.fn();
    const node = {
      label: 'community: public',
      field: 'snmp.community',
      value: 'public',
      start: 47,
      end: 55,
    };
    const groups = treeMenu(t, node, 'snmp', {
      setFilter,
      copy: vi.fn(),
      expandSubtree: vi.fn(),
      expandAll: vi.fn(),
      collapseAll: vi.fn(),
    });
    groups[1]?.items[2]?.onSelect();
    expect(setFilter).toHaveBeenCalledWith('(snmp) && (snmp.community == "public")', false);
  });
});
