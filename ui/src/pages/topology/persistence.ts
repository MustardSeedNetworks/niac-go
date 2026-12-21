import {
  DEFAULT_LAYOUT_MODE,
  LAYOUT_MODES,
  type LayoutMode,
} from '@mustardseednetworks/topology-map';
import { warnOnce } from '../../utils/diagnostics';

/**
 * localStorage-backed persistence helpers for the topology page.
 *
 * Three pieces of state survive page reload:
 *  1. User-dragged node positions, keyed by device name
 *  2. The chosen layout mode (hierarchical / grid)
 *  3. The groups the operator expanded, per pack
 *
 * All helpers are SSR-safe — they no-op when `window` is undefined.
 * Lives in its own file so TopologyPage.tsx stays under the
 * 800-line file-size red-flag threshold.
 */

// Positions saved before the grouped overview were placed on the old spacing,
// so they live under a new key rather than pull nodes back onto it.
export const TOPOLOGY_POSITIONS_KEY = 'niac.topology.nodePositions';
export const TOPOLOGY_LAYOUT_MODE_KEY = 'niac.topology.layoutMode';
export const TOPOLOGY_EXPANDED_KEY = 'niac.topology.expandedGroups';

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

type ExpandedByPack = Record<string, string[]>;

function readExpandedByPack(): ExpandedByPack {
  const raw = window.localStorage.getItem(TOPOLOGY_EXPANDED_KEY);
  return raw ? (JSON.parse(raw) as ExpandedByPack) : {};
}

/** The group ids the operator expanded in this pack. */
export function readExpandedGroups(pack: string): Set<string> {
  if (typeof window === 'undefined') return new Set();
  try {
    return new Set(readExpandedByPack()[pack] ?? []);
  } catch (error) {
    warnOnce('topology-expanded-read', error);
    return new Set();
  }
}

export function writeExpandedGroups(pack: string, expanded: ReadonlySet<string>): void {
  if (typeof window === 'undefined') return;
  try {
    const all = readExpandedByPack();
    if (expanded.size === 0) {
      delete all[pack];
    } else {
      all[pack] = [...expanded];
    }
    window.localStorage.setItem(TOPOLOGY_EXPANDED_KEY, JSON.stringify(all));
  } catch (error) {
    warnOnce('topology-expanded-write', error);
  }
}
