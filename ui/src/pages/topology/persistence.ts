import {
  DEFAULT_LAYOUT_MODE,
  LAYOUT_MODES,
  type LayoutMode,
} from '@mustardseednetworks/topology-map';
import { warnOnce } from '../../utils/diagnostics';

/**
 * localStorage-backed persistence helpers for the topology page.
 *
 * Two pieces of state survive page reload:
 *  1. User-dragged node positions, keyed by device name
 *  2. The chosen layout mode (hierarchical / grid)
 *
 * All helpers are SSR-safe — they no-op when `window` is undefined.
 * Lives in its own file so TopologyPage.tsx stays under the
 * 800-line file-size red-flag threshold.
 */

export const TOPOLOGY_POSITIONS_KEY = 'niac.topology.positions';
export const TOPOLOGY_LAYOUT_MODE_KEY = 'niac.topology.layoutMode';

export type SavedPositions = Record<string, { x: number; y: number }>;

export function readSavedPositions(): SavedPositions {
  if (typeof window === 'undefined') return {};
  try {
    const raw = window.localStorage.getItem(TOPOLOGY_POSITIONS_KEY);
    if (!raw) return {};
    return JSON.parse(raw) as SavedPositions;
  } catch (error) {
    warnOnce('topology-positions-read', error);
    return {};
  }
}

export function writeSavedPositions(positions: SavedPositions): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(TOPOLOGY_POSITIONS_KEY, JSON.stringify(positions));
  } catch (error) {
    // Quota / privacy mode: positions will reset on reload.
    warnOnce('topology-positions-write', error);
  }
}

export function clearSavedPositions(): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.removeItem(TOPOLOGY_POSITIONS_KEY);
  } catch (error) {
    warnOnce('topology-positions-clear', error);
  }
}

export function readSavedLayoutMode(): LayoutMode {
  if (typeof window === 'undefined') return DEFAULT_LAYOUT_MODE;
  try {
    const raw = window.localStorage.getItem(TOPOLOGY_LAYOUT_MODE_KEY);
    const saved = LAYOUT_MODES.find((mode) => mode === raw);
    if (saved !== undefined) {
      return saved;
    }
  } catch (error) {
    // SSR / quota — fall through.
    warnOnce('topology-layout-read', error);
  }
  return DEFAULT_LAYOUT_MODE;
}

export function writeSavedLayoutMode(mode: LayoutMode): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(TOPOLOGY_LAYOUT_MODE_KEY, mode);
  } catch (error) {
    warnOnce('topology-layout-write', error);
  }
}
