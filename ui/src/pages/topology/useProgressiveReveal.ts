import type { LinkEdge, TopologyCanvasNode } from '@mustardseednetworks/topology-map';
import { useEffect, useMemo, useState } from 'react';

/** Nodes added to the canvas per frame while a graph first appears. */
const REVEAL_PER_FRAME = 60;

/**
 * The nodes and edges to hand React Flow while a graph first appears.
 *
 * Mounting a fitted pack is ~170 nodes and ~380 edges in one commit, which
 * blocked a CI runner's page thread for 300 ms. Revealing it a slice a frame
 * keeps every commit short. Only an empty canvas reveals this way: a canvas
 * already showing the graph (a poll, a focus click, a refresh) takes every
 * change at once, so nothing on it flickers.
 */
export function useProgressiveReveal(
  nodes: TopologyCanvasNode[],
  edges: LinkEdge[],
): { nodes: TopologyCanvasNode[]; edges: LinkEdge[] } {
  const [shown, setShown] = useState(0);
  const [wasEmpty, setWasEmpty] = useState(true);
  // Decided during render, not in an effect: an effect would run after React
  // Flow had already mounted the whole graph once.
  if (wasEmpty !== (nodes.length === 0)) {
    setWasEmpty(nodes.length === 0);
    setShown(nodes.length === 0 ? 0 : REVEAL_PER_FRAME);
  }

  const complete = shown >= nodes.length;
  useEffect(() => {
    if (complete) {
      return;
    }
    const frame = window.requestAnimationFrame(() => setShown((n) => n + REVEAL_PER_FRAME));
    return () => window.cancelAnimationFrame(frame);
  }, [complete, shown]);

  return useMemo(() => {
    if (complete) {
      return { nodes, edges };
    }
    const revealed = nodes.slice(0, shown);
    const ids = new Set(revealed.map((node) => node.id));
    return {
      nodes: revealed,
      edges: edges.filter((edge) => ids.has(edge.source) && ids.has(edge.target)),
    };
  }, [complete, nodes, edges, shown]);
}
