import { useCallback, useEffect, useReducer, useRef } from 'react';
import type { CapturePacket } from '../../api/packet-types';
import type { StreamedPacket } from './packet-from-stream';

/**
 * Frames the browser keeps. Wireshark keeps everything because it writes to a
 * temp file; a browser tab has only memory, so the oldest frames go and the
 * status bar says how many. The daemon's ring still has them for the pcapng.
 */
export const MAX_PACKETS = 5000;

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
  | { type: 'packets'; packets: StreamedPacket[] }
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
  return action.packets.reduce(appendOne, state);
}

function appendOne(state: BufferState, streamed: StreamedPacket): BufferState {
  const arrival = Date.parse(streamed.timestamp);
  const firstEpochMs = state.firstEpochMs ?? (Number.isNaN(arrival) ? 0 : arrival);
  const packet: CapturePacket = {
    ...streamed,
    id: `live-${state.nextNumber}`,
    number: state.nextNumber,
    relativeTime: Number.isNaN(arrival) ? 0 : (arrival - firstEpochMs) / 1000,
  };
  const full = state.retained.length === MAX_PACKETS;
  const retained = full ? [...state.retained.slice(1), packet] : [...state.retained, packet];
  return {
    ...state,
    retained,
    visible: state.paused ? state.visible : retained,
    pending: state.paused ? state.pending + 1 : 0,
    evicted: state.evicted + Number(full),
    nextNumber: state.nextNumber + 1,
    firstEpochMs,
  };
}

/**
 * The live packet buffer. Frames arriving within one animation frame are
 * applied together: a busy simulation sends hundreds a second, and filtering,
 * colouring and re-rendering the list once per frame rather than once per
 * packet is what keeps the page responsive.
 */
export function usePacketBuffer() {
  const [state, dispatch] = useReducer(reduceBuffer, emptyBuffer);
  const queue = useRef<StreamedPacket[]>([]);
  const frame = useRef<number | null>(null);

  const flush = useCallback(() => {
    frame.current = null;
    const packets = queue.current;
    queue.current = [];
    if (packets.length > 0) dispatch({ type: 'packets', packets });
  }, []);

  const appendPacket = useCallback(
    (packet: StreamedPacket) => {
      queue.current.push(packet);
      frame.current ??= requestAnimationFrame(flush);
    },
    [flush],
  );
  const clearPackets = useCallback(() => {
    queue.current = [];
    dispatch({ type: 'clear' });
  }, []);
  const togglePause = useCallback(() => {
    flush();
    dispatch({ type: 'toggle' });
  }, [flush]);

  useEffect(
    () => () => {
      if (frame.current !== null) cancelAnimationFrame(frame.current);
    },
    [],
  );

  return { ...state, appendPacket, clearPackets, togglePause };
}
