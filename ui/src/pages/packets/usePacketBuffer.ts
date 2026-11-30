import { useCallback, useEffect, useReducer, useRef } from 'react';
import type { CapturePacket } from '../../api/packet-types';
import type { StreamedPacket } from './packet-from-stream';

/**
 * Frames the browser keeps. Wireshark keeps everything because it writes to a
 * temp file; a browser tab has only memory, so the oldest frames go and the
 * status bar says how many. The daemon's ring still has them for the pcapng.
 */
export const MAX_PACKETS = 5000;

/**
 * How often a hidden tab applies queued frames. Browsers stop animation
 * frames in a background tab, so without a timer the queue would only ever
 * grow there.
 */
const HIDDEN_FLUSH_MS = 1000;

interface BufferState {
  retained: CapturePacket[];
  visible: CapturePacket[];
  paused: boolean;
  pending: number;
  evicted: number;
  /** No. of the next frame: Wireshark numbers from 1 and never renumbers. */
  nextNumber: number;
  /** Arrival of frame 1, the zero of frame.time_relative. */
  firstEpochMs: number | null;
}

type BufferAction =
  | { type: 'packets'; packets: StreamedPacket[]; dropped: number }
  | { type: 'toggle' }
  | { type: 'clear' };

const emptyBuffer: BufferState = {
  retained: [],
  visible: [],
  paused: false,
  pending: 0,
  evicted: 0,
  nextNumber: 1,
  firstEpochMs: null,
};

function reduceBuffer(state: BufferState, action: BufferAction): BufferState {
  if (action.type === 'clear') return { ...emptyBuffer, paused: state.paused };
  if (action.type === 'toggle') {
    return { ...state, paused: !state.paused, visible: state.retained, pending: 0 };
  }
  // Frames dropped from the queue before they arrived here still had numbers.
  let nextNumber = state.nextNumber + action.dropped;
  let firstEpochMs = state.firstEpochMs;
  const incoming = action.packets.map((streamed): CapturePacket => {
    const arrival = Date.parse(streamed.timestamp);
    firstEpochMs ??= Number.isNaN(arrival) ? 0 : arrival;
    const packet = {
      ...streamed,
      id: `live-${nextNumber}`,
      number: nextNumber,
      relativeTime: Number.isNaN(arrival) ? 0 : (arrival - firstEpochMs) / 1000,
    };
    nextNumber++;
    return packet;
  });
  const combined = state.retained.length + incoming.length;
  const retained = [...state.retained, ...incoming].slice(-MAX_PACKETS);
  return {
    ...state,
    retained,
    visible: state.paused ? state.visible : retained,
    pending: state.paused ? state.pending + incoming.length + action.dropped : 0,
    evicted: state.evicted + action.dropped + Math.max(0, combined - MAX_PACKETS),
    nextNumber,
    firstEpochMs,
  };
}

/**
 * The live packet buffer. Frames arriving within one animation frame are
 * applied together: a busy simulation sends hundreds a second, and filtering,
 * colouring and re-rendering the list once per frame rather than once per
 * packet is what keeps the page responsive. The queue itself never holds more
 * than the buffer does, so a tab left in the background cannot grow without
 * bound.
 */
export function usePacketBuffer() {
  const [state, dispatch] = useReducer(reduceBuffer, emptyBuffer);
  const queue = useRef<StreamedPacket[]>([]);
  const dropped = useRef(0);
  const scheduled = useRef<(() => void) | null>(null);

  const flush = useCallback(() => {
    scheduled.current?.();
    scheduled.current = null;
    const packets = queue.current;
    const lost = dropped.current;
    queue.current = [];
    dropped.current = 0;
    if (packets.length > 0 || lost > 0) dispatch({ type: 'packets', packets, dropped: lost });
  }, []);

  const appendPacket = useCallback(
    (packet: StreamedPacket) => {
      queue.current.push(packet);
      if (queue.current.length > MAX_PACKETS) {
        queue.current.shift();
        dropped.current++;
      }
      if (scheduled.current) return;
      if (document.hidden) {
        const timer = setTimeout(flush, HIDDEN_FLUSH_MS);
        scheduled.current = () => clearTimeout(timer);
      } else {
        const frame = requestAnimationFrame(flush);
        scheduled.current = () => cancelAnimationFrame(frame);
      }
    },
    [flush],
  );

  // A frame scheduled while visible never fires once the tab is hidden; apply
  // what is queued whenever visibility changes, either way.
  useEffect(() => {
    document.addEventListener('visibilitychange', flush);
    return () => {
      document.removeEventListener('visibilitychange', flush);
      scheduled.current?.();
    };
  }, [flush]);

  const clearPackets = useCallback(() => {
    scheduled.current?.();
    scheduled.current = null;
    queue.current = [];
    dropped.current = 0;
    dispatch({ type: 'clear' });
  }, []);
  const togglePause = useCallback(() => {
    flush();
    dispatch({ type: 'toggle' });
  }, [flush]);

  return { ...state, appendPacket, clearPackets, togglePause };
}
