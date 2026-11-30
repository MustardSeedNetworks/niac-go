import { describe, expect, it } from 'vitest';
import { goldenPackets } from '../../test/capturePackets';
import { walkTree } from '../dissection';
import { evaluate } from './evaluator';
import { parse, validate } from './parser';
import { FIELD_ALIASES, FILTER_FIELDS, PROTOCOLS } from './types';

const packets = goldenPackets();

/** The frame numbers a filter displays from the golden capture. */
function displayed(filter: string): number[] {
  const ast = parse(filter);
  return packets.filter((p) => evaluate(ast, p)).map((p) => p.number);
}

// Golden capture, by frame number:
//  1 ARP request   2 ARP reply   3 ICMP echo request   4 ICMP echo reply
//  5 SNMP get      6 SNMP resp   7 LLDP   8 CDP   9 VLAN 200 TCP SYN
// 10 DNS query    11 IPv6 UDP   12 STP
describe('display filter against the golden capture', () => {
  it.each([
    ['arp', [1, 2]],
    ['snmp', [5, 6]],
    ['lldp', [7]],
    ['cdp', [8]],
    ['stp', [12]],
    ['icmp', [3, 4]],
    ['vlan', [9]],
    ['ipv6', [11]],
    ['udp', [5, 6, 10, 11]],
    ['tcp', [9]],
    ['udp.port == 161', [5, 6]],
    ['udp.dstport == 161', [5]],
    ['udp.srcport eq 161', [6]],
    ['ip.addr == 192.0.2.10', [3, 4, 5, 6, 9]],
    ['ip.src == 192.0.2.1 && icmp', [3]],
    ['ip.addr == 192.0.2.0/24 && !icmp', [5, 6, 9, 10]],
    ['ip.addr != 192.0.2.10', [10]],
    ['eth.addr == 02:00:00:00:00:02', [7, 12]],
    ['eth.src == 02-00-00-00-00-0A', [2, 4, 6, 8]],
    ['arp.opcode == 2', [2]],
    ['snmp.community == "public"', [5, 6]],
    ['snmp.name == 1.3.6.1.2.1.1.1.0 && snmp.data == 2', [6]],
    ['snmp.value.octets contains "simulated"', [6]],
    ['lldp.tlv.system.name matches "^SIM-"', [7]],
    ['cdp.deviceid == "sim-router-01"', [8]],
    ['vlan.id == 200 and tcp.flags.syn == 1', [9]],
    ['tcp.port in {80 443}', [9]],
    ['icmp.type in {0, 8}', [3, 4]],
    ['frame.number in {1..3}', [1, 2, 3]],
    ['eth.type == 0x0806', [1, 2]],
    ['ip.ttl >= 64 && ip.ttl < 65', [3, 4, 5, 6, 9, 10]],
    ['frame.len > 70', [3, 4, 5, 6, 7, 8, 10]],
    ['eth.dst.ig == 1', [1, 7, 8, 12]],
    ['!(arp || icmp) && ip', [5, 6, 9, 10]],
    ['not ip and not ipv6', [1, 2, 7, 8, 12]],
  ])('%s', (filter, expected) => {
    expect(displayed(filter)).toEqual(expected);
  });
});

describe('display filter errors', () => {
  it.each([
    ['snmpp', '"snmpp" is neither a field nor a protocol name.'],
    ['ip.source == 1.2.3.4', '"ip.source" is neither a field nor a protocol name.'],
    ['ip.addr ==', 'Missing value after "==".'],
    ['(arp', 'Missing closing parenthesis.'],
    ['arp &&', 'The filter ends too soon.'],
    ['arp ) ', '")" was unexpected in this context.'],
    ['ip.src = 1.2.3.4', '"=" was unexpected in this context.'],
    ['snmp.community == "public', 'The string is missing its closing quote.'],
    ['tcp.port in 80', '"in" needs a set of values in braces, e.g. {80 443}.'],
    ['dns.qry.name matches "("', '"(" is not a valid regular expression.'],
  ])('%s', (filter, message) => {
    expect(validate(filter)).toBe(message);
  });

  it('accepts the empty filter', () => {
    expect(validate('   ')).toBeNull();
  });
});

describe('filter registry', () => {
  it('names every field the dissector emits', () => {
    const missing = new Set<string>();
    for (const packet of packets) {
      walkTree(packet.tree, (node) => {
        if (node.field && !(node.field in FILTER_FIELDS) && !(node.field in PROTOCOLS)) {
          if (!node.field.startsWith('_ws.')) missing.add(node.field);
        }
      });
    }
    expect([...missing]).toEqual([]);
  });

  it('aliases only fields it knows', () => {
    for (const targets of Object.values(FIELD_ALIASES)) {
      for (const target of targets) expect(FILTER_FIELDS).toHaveProperty([target]);
    }
  });
});
