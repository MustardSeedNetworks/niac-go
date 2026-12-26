import type { CapturePacket } from '../api/packet-types';
import { packetFields } from './filter/evaluator';

/**
 * A conversation is a bidirectional flow between two endpoints (address:port)
 * over TCP or UDP.
 */
export interface Conversation {
  id: string;
  endpointA: string;
  endpointB: string;
  protocol: 'TCP' | 'UDP';
  packets: number;
  bytes: number;
  startTime: string;
  endTime: string;
  /** Display filter showing only this conversation's packets. */
  filterExpression: string;
}

interface Flow {
  transport: 'TCP' | 'UDP';
  addressField: 'ip.addr' | 'ipv6.addr';
  source: string;
  destination: string;
  sourcePort: string;
  destPort: string;
}

/**
 * The TCP/UDP flow a packet belongs to, read from its dissected layers. The
 * Protocol column is not enough: it names the application (SNMP, DNS), and the
 * transport underneath is what a stream follows (#1494).
 */
function flowOf(packet: CapturePacket): Flow | null {
  const fields = packetFields(packet);
  const transport = fields.has('tcp') ? 'TCP' : fields.has('udp') ? 'UDP' : null;
  if (!transport) return null;
  const prefix = transport.toLowerCase();
  const v4 = fields.has('ip');
  const source = fields.get(v4 ? 'ip.src' : 'ipv6.src')?.[0];
  const destination = fields.get(v4 ? 'ip.dst' : 'ipv6.dst')?.[0];
  const sourcePort = fields.get(`${prefix}.srcport`)?.[0];
  const destPort = fields.get(`${prefix}.dstport`)?.[0];
  if (!source || !destination || !sourcePort || !destPort) return null;
  return {
    transport,
    addressField: v4 ? 'ip.addr' : 'ipv6.addr',
    source,
    destination,
    sourcePort,
    destPort,
  };
}

const endpoint = (address: string, port: string) =>
  address.includes(':') ? `[${address}]:${port}` : `${address}:${port}`;

/**
 * Wireshark's conversation filter for a flow: both addresses and both ports,
 * either direction.
 */
function conversationFilter(flow: Flow): string {
  const port = `${flow.transport.toLowerCase()}.port`;
  return (
    `${flow.addressField} == ${flow.source} && ${port} == ${flow.sourcePort} && ` +
    `${flow.addressField} == ${flow.destination} && ${port} == ${flow.destPort}`
  );
}

export function streamTransport(packet: CapturePacket): 'TCP' | 'UDP' | null {
  return flowOf(packet)?.transport ?? null;
}

export function canFollowStream(packet: CapturePacket | null | undefined): boolean {
  return Boolean(packet && flowOf(packet));
}

/** The display filter for the packet's TCP/UDP conversation, or null when it has none. */
export function getStreamFilter(packet: CapturePacket): string | null {
  const flow = flowOf(packet);
  return flow ? conversationFilter(flow) : null;
}

/** The packet's sending endpoint, as Follow Stream labels the client side. */
export function sourceEndpoint(packet: CapturePacket): string | null {
  const flow = flowOf(packet);
  return flow ? endpoint(flow.source, flow.sourcePort) : null;
}

/** All TCP/UDP conversations, busiest first. */
export function extractConversations(packets: CapturePacket[]): Conversation[] {
  const byKey = new Map<string, Conversation>();
  for (const packet of packets) {
    const flow = flowOf(packet);
    if (!flow) continue;
    const a = endpoint(flow.source, flow.sourcePort);
    const b = endpoint(flow.destination, flow.destPort);
    const [first, second] = a < b ? [a, b] : [b, a];
    const id = `${flow.transport}|${first}|${second}`;
    const existing = byKey.get(id);
    if (existing) {
      existing.packets += 1;
      existing.bytes += packet.length;
      if (packet.timestamp && (!existing.startTime || packet.timestamp < existing.startTime))
        existing.startTime = packet.timestamp;
      if (packet.timestamp > existing.endTime) existing.endTime = packet.timestamp;
    } else {
      byKey.set(id, {
        id,
        endpointA: first,
        endpointB: second,
        protocol: flow.transport,
        packets: 1,
        bytes: packet.length,
        startTime: packet.timestamp,
        endTime: packet.timestamp,
        filterExpression: conversationFilter(flow),
      });
    }
  }
  return [...byKey.values()].sort((x, y) => y.packets - x.packets);
}

/** Conversation duration in seconds. */
export function getConversationDuration(conv: Conversation): number {
  if (!conv.startTime) return 0;
  const start = new Date(conv.startTime).getTime();
  const end = new Date(conv.endTime).getTime();
  return Math.max(0, (end - start) / 1000);
}
