/**
 * The packet shape both capture surfaces render: the live stream and the
 * uploaded-capture analyzer. The daemon dissects every frame once
 * (internal/packetdecode) and ships the tree; the browser never re-decodes.
 */

/**
 * One line of the packet-details pane. `field` is the Wireshark display-filter
 * name ("udp.dstport", or "udp" for the layer line) and `value` the bare value
 * a filter compares. `start`/`end` are frame byte offsets, `end` exclusive;
 * `start === end` marks a value the dissector derived rather than read.
 */
export interface DissectionNode {
  label: string;
  field?: string;
  value?: string;
  start: number;
  end: number;
  children?: DissectionNode[];
}

/** Why the simulated fabric forwarded or dropped a live frame. */
export interface FabricTrace {
  ingressNetwork: string;
  physicalVlan?: number;
  routeDecision?: string;
  hop?: string;
  egressNetwork?: string;
  egressRejectionReason?: string;
}

export interface CapturePacket {
  id: string;
  /** Wireshark's No.: 1-based capture order, stable under filtering. */
  number: number;
  /** Empty when the capture file has no time for the packet. */
  timestamp: string;
  /** Seconds since the first packet of the capture (frame.time_relative). */
  relativeTime?: number;
  protocol: string;
  /** Frame length on the wire. */
  length: number;
  info: string;
  /** Hex of the captured bytes, which may be fewer than `length`. */
  rawData: string;
  tree: DissectionNode[];
  sourceIp?: string;
  destIp?: string;
  sourcePort?: number;
  destPort?: number;
  fabric?: FabricTrace;
}
