import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import type { CapturePacket } from '../api/packet-types';
import { packetFromStreamEvent } from '../pages/packets/packet-from-stream';

export interface StreamEvent {
  type: string;
  timestamp: string;
  data: Record<string, unknown>;
}

/**
 * The golden capture: twelve frames dissected by the real Go decoder and
 * written by internal/api/sse/packet_stream_fixture_test.go. Tests read what
 * the daemon really sends rather than a hand-written approximation of it.
 */
export function goldenEvents(): StreamEvent[] {
  const path = resolve(__dirname, '../../e2e/fixtures/packet-stream.json');
  return JSON.parse(readFileSync(path, 'utf8')) as StreamEvent[];
}

export function goldenPackets(): CapturePacket[] {
  const events = goldenEvents();
  const first = Date.parse(events[0]?.timestamp ?? '');
  return events.map((event, index) => ({
    ...packetFromStreamEvent(event.data, event.timestamp),
    id: `golden-${index + 1}`,
    number: index + 1,
    relativeTime: (Date.parse(event.timestamp) - first) / 1000,
  }));
}

/** The golden packet whose Protocol column reads `protocol`. */
export function goldenPacket(protocol: string, nth = 0): CapturePacket {
  const packet = goldenPackets().filter((p) => p.protocol === protocol)[nth];
  if (!packet) throw new Error(`no golden ${protocol} packet #${nth}`);
  return packet;
}
