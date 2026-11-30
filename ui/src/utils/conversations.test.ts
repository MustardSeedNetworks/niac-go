import { describe, expect, it } from 'vitest';
import { goldenPacket, goldenPackets } from '../test/capturePackets';
import {
  canFollowStream,
  extractConversations,
  getStreamFilter,
  sourceEndpoint,
  streamTransport,
} from './conversations';
import { evaluate } from './filter/evaluator';
import { parse } from './filter/parser';

describe('conversations from the dissected transport', () => {
  it('follows SNMP as UDP although the Protocol column says SNMP (#1494)', () => {
    const request = goldenPacket('SNMP');
    expect(streamTransport(request)).toBe('UDP');
    expect(canFollowStream(request)).toBe(true);
    expect(canFollowStream(goldenPacket('ARP'))).toBe(false);
  });

  it("writes Wireshark's conversation filter, matching both directions only", () => {
    const filter = getStreamFilter(goldenPacket('SNMP'));
    expect(filter).toBe(
      'ip.addr == 192.0.2.1 && udp.port == 50000 && ip.addr == 192.0.2.10 && udp.port == 161',
    );
    const ast = parse(filter ?? '');
    expect(
      goldenPackets()
        .filter((p) => evaluate(ast, p))
        .map((p) => p.number),
    ).toEqual([5, 6]);
  });

  it('brackets IPv6 endpoints', () => {
    const v6 = goldenPackets().find((p) => p.tree.some((n) => n.field === 'ipv6'));
    expect(v6 && sourceEndpoint(v6)).toBe('[2001:db8::1]:50003');
  });

  it('groups packets into conversations, busiest first', () => {
    const [busiest, ...rest] = extractConversations(goldenPackets());
    expect(busiest).toMatchObject({
      protocol: 'UDP',
      endpointA: '192.0.2.10:161',
      endpointB: '192.0.2.1:50000',
      packets: 2,
    });
    expect(rest.map((c) => c.protocol).sort((a, b) => a.localeCompare(b))).toEqual([
      'TCP',
      'UDP',
      'UDP',
    ]);
  });
});
