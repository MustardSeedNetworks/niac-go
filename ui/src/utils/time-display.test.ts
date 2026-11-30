import { describe, expect, it } from 'vitest';
import { goldenPackets } from '../test/capturePackets';
import { formatPacketTime, timestampPrecision } from './time-display';

const [first, second, third] = goldenPackets();

describe('Time column formats', () => {
  it('shows the precision the capture carries, not more', () => {
    expect(timestampPrecision('2026-11-30T12:00:00.250Z')).toBe(3);
    expect(timestampPrecision('2026-11-30T12:00:00.250123Z')).toBe(6);
    expect(timestampPrecision('2026-11-30T12:00:00Z')).toBe(0);
  });

  it.each([
    ['relative', '0.500'],
    ['previousCaptured', '0.250'],
    ['previousDisplayed', '0.500'],
    ['utcDateTime', '2026-11-30 12:00:00.500'],
    ['epoch', '1796040000.500'],
  ] as const)('%s', (mode, expected) => {
    if (!third || !second || !first) throw new Error('golden capture is short');
    expect(formatPacketTime(third, mode, second, first)).toBe(expected);
  });
});
