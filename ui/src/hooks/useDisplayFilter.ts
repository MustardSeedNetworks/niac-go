import { useMemo } from 'react';
import type { CapturePacket } from '../api/packet-types';
import { ParseError } from '../utils/filter/errors';
import { evaluate } from '../utils/filter/evaluator';
import { parse } from '../utils/filter/parser';
import type { ASTNode } from '../utils/filter/types';

export type FilterState =
  | { status: 'empty' }
  | { status: 'valid'; ast: ASTNode }
  | { status: 'invalid'; message: string; position: number };

/** Parse a display filter for the bar's green/red state and the applied view. */
export function parseFilter(expression: string): FilterState {
  if (!expression.trim()) return { status: 'empty' };
  try {
    return { status: 'valid', ast: parse(expression) };
  } catch (err) {
    if (err instanceof ParseError) {
      return { status: 'invalid', message: err.message, position: err.position };
    }
    throw err;
  }
}

/**
 * The packets an applied display filter shows. An invalid filter is never
 * applied (the bar refuses it), so this only ever sees empty or valid.
 */
export function useDisplayFilter(packets: CapturePacket[], applied: string): CapturePacket[] {
  const state = useMemo(() => parseFilter(applied), [applied]);
  return useMemo(() => {
    if (state.status !== 'valid') return packets;
    return packets.filter((packet) => evaluate(state.ast, packet));
  }, [packets, state]);
}
