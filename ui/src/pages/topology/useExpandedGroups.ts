import { useCallback, useEffect, useRef, useState } from 'react';
import { readExpandedGroups, writeExpandedGroups } from './persistence';

export interface ExpandedGroups {
  /** Changes identity only when a group opens or closes. */
  expanded: ReadonlySet<string>;
  expand: (id: string) => void;
  collapse: (id: string) => void;
  /** Closes every group: the overview again. */
  reset: () => void;
  /**
   * True once after a group opened or closed. The next layout then places
   * every node afresh, since the canvas's nodes sit where the old grouping
   * put them.
   */
  takeRegrouped: () => boolean;
}

/**
 * The groups the operator opened, remembered per pack. A pack opens on the
 * grouped overview; each group expanded since stays expanded across reloads
 * until it is collapsed or the layout is reset.
 */
export function useExpandedGroups(pack: string): ExpandedGroups {
  const [state, setState] = useState(() => ({ pack, expanded: readExpandedGroups(pack) }));
  // Another pack brings its own set, read during render so the first layout
  // of that pack already uses it.
  let current = state;
  if (state.pack !== pack) {
    current = { pack, expanded: readExpandedGroups(pack) };
    setState(current);
  }

  useEffect(() => {
    writeExpandedGroups(current.pack, current.expanded);
  }, [current]);

  const regrouped = useRef(false);
  const takeRegrouped = useCallback(() => {
    const taken = regrouped.current;
    regrouped.current = false;
    return taken;
  }, []);

  const change = useCallback((id: string, open: boolean) => {
    regrouped.current = true;
    setState((prev) => {
      if (prev.expanded.has(id) === open) {
        return prev;
      }
      const expanded = new Set(prev.expanded);
      if (open) {
        expanded.add(id);
      } else {
        expanded.delete(id);
      }
      return { pack: prev.pack, expanded };
    });
  }, []);
  const expand = useCallback((id: string) => change(id, true), [change]);
  const collapse = useCallback((id: string) => change(id, false), [change]);
  const reset = useCallback(() => {
    setState((prev) =>
      prev.expanded.size === 0 ? prev : { pack: prev.pack, expanded: new Set() },
    );
  }, []);

  return { expanded: current.expanded, expand, collapse, reset, takeRegrouped };
}
