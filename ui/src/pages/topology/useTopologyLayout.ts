import {
  filterGraph,
  type LayoutMode,
  type LayoutReply,
  type LayoutRequest,
  mergeLinks,
  type TopologyFilter,
  type TopologyLayout,
} from '@mustardseednetworks/topology-map';
import { useEffect, useMemo, useRef, useState } from 'react';
import type { NeighborRecord, TopologyGraph } from '../../api/types';
import { createLayoutWorker } from './layoutWorker';

interface TopologyLayoutInput {
  topology: TopologyGraph | null;
  neighbors: NeighborRecord[] | null;
  filter: TopologyFilter;
  layoutMode: LayoutMode;
  /** Groups drawn expanded; its identity changes only when one opens or closes. */
  expanded: ReadonlySet<string>;
  /** Bumped to force a fresh layout over unchanged data (Reset, Refresh). */
  revision: number;
}

interface TopologyLayoutState {
  layout: TopologyLayout | null;
  error: Error | null;
}

/**
 * The laid-out graph for the current data, filters and layout mode.
 *
 * Dagre over 543 devices is hundreds of milliseconds, so it runs in a worker
 * and the canvas keeps the previous layout until the new one arrives. Only a
 * change to the data, the filters, the mode, the expanded groups or the
 * revision posts a request;
 * what changes often (the focused node, the hovered edge, the label toggle)
 * never reaches it. A reply to a request that has since been superseded is
 * dropped.
 */
export function useTopologyLayout({
  topology,
  neighbors,
  filter,
  layoutMode,
  expanded,
  revision,
}: TopologyLayoutInput): TopologyLayoutState {
  const links = useMemo(
    () => (topology ? mergeLinks(topology.links ?? [], neighbors ?? []) : null),
    [topology, neighbors],
  );
  const visible = useMemo(
    () => (topology && links ? filterGraph(topology.nodes ?? [], links, filter) : null),
    [topology, links, filter],
  );

  const [state, setState] = useState<TopologyLayoutState>({
    layout: null,
    error: null,
  });
  const worker = useRef<Worker | null>(null);
  const latest = useRef(0);

  useEffect(
    () => () => {
      worker.current?.terminate();
      worker.current = null;
    },
    [],
  );

  useEffect(() => {
    // The revision carries no data; naming it here is what makes a bump re-run this.
    void revision;
    latest.current += 1;
    if (!visible) {
      setState({ layout: null, error: null });
      return;
    }
    if (!worker.current) {
      const created = createLayoutWorker();
      created.addEventListener('message', (event: MessageEvent<LayoutReply>) => {
        if (event.data.id === latest.current) {
          setState({ layout: event.data.layout, error: null });
        }
      });
      created.addEventListener('error', (event: ErrorEvent) => {
        setState((current) => ({
          layout: current.layout,
          error: new Error(event.message),
        }));
      });
      worker.current = created;
    }
    const request: LayoutRequest = {
      id: latest.current,
      nodes: visible.nodes,
      links: visible.links,
      mode: layoutMode,
      expanded,
    };
    worker.current.postMessage(request);
  }, [visible, layoutMode, expanded, revision]);

  return state;
}
