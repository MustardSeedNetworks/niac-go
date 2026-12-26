import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import '../i18n';
import type { PcapPacket, PcapStats as Stats } from '../api/pcap-types';
import { PcapStats } from '../components/pcap/PcapStats';
import { extractConversations, getConversationDuration } from '../utils/conversations';
import { fullTree } from '../utils/dissection';
import { formatPacketTime } from '../utils/time-display';
import { toCapturePackets } from './PcapAnalyzerPage';

/** A pcapng Simple Packet Block carries no time; the daemon sends it empty. */
function packet(number: number, timestamp: string): PcapPacket {
  return {
    id: String(number),
    number,
    timestamp,
    sourceIp: '192.0.2.1',
    destIp: '192.0.2.2',
    protocol: 'UDP',
    length: 46,
    info: '',
    tree: [
      { label: 'Ethernet II', field: 'eth', start: 0, end: 14 },
      {
        label: 'Internet Protocol',
        field: 'ip',
        start: 14,
        end: 34,
        children: [
          { label: 'Source', field: 'ip.src', value: '192.0.2.1', start: 26, end: 30 },
          { label: 'Destination', field: 'ip.dst', value: '192.0.2.2', start: 30, end: 34 },
        ],
      },
      {
        label: 'User Datagram Protocol',
        field: 'udp',
        start: 34,
        end: 42,
        children: [
          { label: 'Source Port', field: 'udp.srcport', value: '40000', start: 34, end: 36 },
          { label: 'Destination Port', field: 'udp.dstport', value: '40001', start: 36, end: 38 },
        ],
      },
    ],
  };
}

const rows = toCapturePackets([
  packet(1, ''),
  packet(2, '2026-11-30T12:00:00.000000Z'),
  packet(3, '2026-11-30T12:00:02.000000Z'),
]);

describe('packets without a time', () => {
  it('shows a dash and counts from the first packet that has one', () => {
    const [untimed, first, last] = rows;
    if (!untimed || !first || !last) throw new Error('three rows');
    expect(formatPacketTime(untimed, 'relative', undefined, undefined)).toBe('—');
    expect(formatPacketTime(untimed, 'dateTime', undefined, undefined)).toBe('—');
    expect(formatPacketTime(first, 'previousCaptured', untimed, untimed)).toBe('0.000000');
    expect(formatPacketTime(last, 'relative', first, first)).toBe('2.000000');
    expect(fullTree(untimed)[0]?.children?.[0]?.field).toBe('frame.number');
  });

  it('leaves them out of the length of a conversation', () => {
    const [conversation] = extractConversations(rows);
    expect(conversation?.packets).toBe(3);
    expect(conversation && getConversationDuration(conversation)).toBe(2);
  });

  it('claims no duration for a capture without any time', () => {
    const stats: Stats = {
      totalPackets: 1,
      totalBytes: 46,
      timeRange: { start: '', end: '', durationMs: 0 },
      protocols: {},
      topSources: [],
      topDestinations: [],
    };
    render(<PcapStats stats={stats} filename="a.pcapng" fileSize={1} />);
    expect(screen.getAllByText('—')).toHaveLength(3);
  });
});
