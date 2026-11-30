import type { CapturePacket, DissectionNode, FabricTrace } from '../../api/packet-types';

/** What one SSE packet event says about a frame; the buffer adds its place in the capture. */
export type StreamedPacket = Omit<CapturePacket, 'id' | 'number' | 'relativeTime'>;

/**
 * Map a live SSE packet payload onto the capture packet shape.
 *
 * SSE payloads bypass the shared toCamelCase converter in client.ts, so the
 * keys are the daemon's snake_case spelling (internal/api/sse/packet_observer.go).
 */
export function packetFromStreamEvent(
  incoming: Record<string, unknown>,
  fallbackTimestamp: string,
): StreamedPacket {
  const text = (key: string) => (typeof incoming[key] === 'string' ? incoming[key] : undefined);
  const num = (key: string) => (typeof incoming[key] === 'number' ? incoming[key] : undefined);
  return {
    timestamp: text('timestamp') || fallbackTimestamp,
    protocol: text('protocol') || 'Unknown',
    length: num('size') ?? 0,
    info: text('summary') ?? '',
    rawData: text('raw_data') ?? '',
    tree: Array.isArray(incoming.tree) ? (incoming.tree as DissectionNode[]) : [],
    // Absent, not a placeholder: a frame with no IP layer has no address.
    sourceIp: text('source_ip'),
    destIp: text('dest_ip'),
    sourcePort: num('source_port'),
    destPort: num('dest_port'),
    fabric: fabricTrace(incoming),
  };
}

function fabricTrace(incoming: Record<string, unknown>): FabricTrace | undefined {
  if (typeof incoming.ingress_network !== 'string' || !incoming.ingress_network) return undefined;
  const text = (key: string) => (typeof incoming[key] === 'string' ? incoming[key] : undefined);
  return {
    ingressNetwork: incoming.ingress_network,
    physicalVlan: typeof incoming.physical_vlan === 'number' ? incoming.physical_vlan : undefined,
    routeDecision: text('route_decision'),
    hop: text('hop'),
    egressNetwork: text('egress_network'),
    egressRejectionReason: text('egress_rejection_reason'),
  };
}
