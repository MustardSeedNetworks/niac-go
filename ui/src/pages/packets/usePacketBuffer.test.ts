import { act, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { goldenEvents } from '../../test/capturePackets';
import { packetFromStreamEvent } from './packet-from-stream';
import { MAX_PACKETS, usePacketBuffer } from './usePacketBuffer';

const [event] = goldenEvents();
const frame = packetFromStreamEvent(event?.data ?? {}, event?.timestamp ?? '');

function setHidden(hidden: boolean) {
  Object.defineProperty(document, 'hidden', { configurable: true, get: () => hidden });
}

describe('usePacketBuffer', () => {
  afterEach(() => {
    setHidden(false);
    vi.useRealTimers();
  });

  it('applies a burst in one batch, numbering from 1', () => {
    vi.useFakeTimers({ toFake: ['requestAnimationFrame', 'cancelAnimationFrame'] });
    const { result } = renderHook(() => usePacketBuffer());
    act(() => {
      for (let i = 0; i < 3; i++) result.current.appendPacket(frame);
    });
    expect(result.current.visible).toHaveLength(0);
    act(() => {
      vi.advanceTimersToNextFrame();
    });
    expect(result.current.visible.map((p) => p.number)).toEqual([1, 2, 3]);
  });

  it('caps the queue, counts what it drops, and keeps numbering', () => {
    vi.useFakeTimers({ toFake: ['requestAnimationFrame', 'cancelAnimationFrame'] });
    const { result } = renderHook(() => usePacketBuffer());
    act(() => {
      for (let i = 0; i < MAX_PACKETS + 7; i++) result.current.appendPacket(frame);
    });
    act(() => {
      vi.advanceTimersToNextFrame();
    });
    expect(result.current.retained).toHaveLength(MAX_PACKETS);
    expect(result.current.evicted).toBe(7);
    expect(result.current.retained[0]?.number).toBe(8);
    expect(result.current.retained.at(-1)?.number).toBe(MAX_PACKETS + 7);
  });

  it('keeps flushing on a timer in a hidden tab, where animation frames stop', () => {
    vi.useFakeTimers();
    setHidden(true);
    const { result } = renderHook(() => usePacketBuffer());
    act(() => {
      result.current.appendPacket(frame);
      result.current.appendPacket(frame);
    });
    expect(result.current.retained).toHaveLength(0);
    act(() => {
      vi.advanceTimersByTime(1000);
    });
    expect(result.current.retained).toHaveLength(2);
  });

  it('applies the queue when the tab is hidden before its frame ran', () => {
    const { result } = renderHook(() => usePacketBuffer());
    act(() => {
      result.current.appendPacket(frame);
      setHidden(true);
      document.dispatchEvent(new Event('visibilitychange'));
    });
    expect(result.current.retained).toHaveLength(1);
  });
});
