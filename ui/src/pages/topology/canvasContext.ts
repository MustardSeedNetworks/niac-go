import { createContext } from 'react';

export interface TopologyCanvasState {
  /** Ids of the nodes whose names fit at the current zoom; null shows every name. */
  visibleNames: ReadonlySet<string> | null;
  expandGroup: (id: string) => void;
}

/**
 * What every canvas node reads but no node's data should carry: a node's data
 * changing makes React Flow replace the node, and names change with the zoom.
 */
export const TopologyCanvasContext = createContext<TopologyCanvasState>({
  visibleNames: null,
  expandGroup: () => undefined,
});
