import type { TopologyLink, TopologyNode } from '../../api/types';
import type { TopologyLayout } from './buildLayout';
import type { LayoutMode } from './layout';

export interface LayoutRequest {
  id: number;
  nodes: TopologyNode[];
  links: TopologyLink[];
  mode: LayoutMode;
}

export interface LayoutReply {
  id: number;
  layout: TopologyLayout;
}

/**
 * The worker that runs `buildLayout`. Dagre over a 543-device pack is one
 * synchronous call of a few hundred milliseconds, so on the page's thread it
 * froze the canvas on every load and filter change.
 */
export function createLayoutWorker(): Worker {
  return new Worker(new URL('./layout.worker.ts', import.meta.url), { type: 'module' });
}
