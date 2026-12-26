import type { CapturePacket } from '../api/packet-types';

/** Wireshark's View › Time Display Format choices, minus the GPS/year-day forms. */
export const TIME_DISPLAY_MODES = [
  'relative',
  'previousCaptured',
  'previousDisplayed',
  'timeOfDay',
  'dateTime',
  'utcDateTime',
  'epoch',
] as const;

export type TimeDisplayMode = (typeof TIME_DISPLAY_MODES)[number];

export function isTimeDisplayMode(value: string): value is TimeDisplayMode {
  return (TIME_DISPLAY_MODES as readonly string[]).includes(value);
}

/**
 * Digits after the decimal point the capture actually carries. Wireshark's
 * "Automatic" precision: a millisecond timestamp is not shown to the
 * microsecond.
 */
export function timestampPrecision(timestamp: string): number {
  const fraction = /\.(\d+)/.exec(timestamp)?.[1];
  return Math.min(fraction?.length ?? 0, 9);
}

function pad(value: number, width = 2): string {
  return String(value).padStart(width, '0');
}

function fractionOf(timestamp: string, precision: number): string {
  if (precision === 0) return '';
  const digits = (/\.(\d+)/.exec(timestamp)?.[1] ?? '').padEnd(precision, '0');
  return `.${digits.slice(0, precision)}`;
}

/**
 * The Time column for one packet. `previousDisplayed` is the packet shown on
 * the row above, which only the list knows once the filter has run.
 */
export function formatPacketTime(
  packet: CapturePacket,
  mode: TimeDisplayMode,
  previousCaptured: CapturePacket | undefined,
  previousDisplayed: CapturePacket | undefined,
): string {
  const precision = timestampPrecision(packet.timestamp);
  const date = new Date(packet.timestamp);
  if (packet.relativeTime === undefined || Number.isNaN(date.getTime())) {
    return packet.timestamp || '—';
  }
  const fraction = fractionOf(packet.timestamp, precision);
  switch (mode) {
    case 'relative':
      return packet.relativeTime.toFixed(precision);
    case 'previousCaptured':
      return (
        packet.relativeTime - (previousCaptured?.relativeTime ?? packet.relativeTime)
      ).toFixed(precision);
    case 'previousDisplayed':
      return (
        packet.relativeTime - (previousDisplayed?.relativeTime ?? packet.relativeTime)
      ).toFixed(precision);
    case 'timeOfDay':
      return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}${fraction}`;
    case 'dateTime':
      return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}${fraction}`;
    case 'utcDateTime':
      return `${date.getUTCFullYear()}-${pad(date.getUTCMonth() + 1)}-${pad(date.getUTCDate())} ${pad(date.getUTCHours())}:${pad(date.getUTCMinutes())}:${pad(date.getUTCSeconds())}${fraction}`;
    case 'epoch':
      return `${Math.floor(date.getTime() / 1000)}${fraction}`;
  }
}
