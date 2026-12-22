import type { LinkEdge, TopologyCanvasNode } from '@mustardseednetworks/topology-map';
import { useEffect, useMemo, useState } from 'react';

/**
 * Nodes added to the canvas per frame while a graph first appears. With
 * slices of 60, WebKit's CI page thread blocked 218-348 ms while a pack
 * appeared (pack-scale), over the 200 ms budget; a smaller slice is a shorter
 * commit, at the cost of a few more frames.
 */
const REVEAL_PER_FRAME = 20;

/**
 * The nodes and edges to hand React Flow while a graph first appears.
 *
 * Mounting a fitted pack is ~170 nodes and ~380 edges in one commit, which
 * blocked a CI runner's page thread for 300 ms. Revealing it a slice a frame
 * keeps every commit short. Only an empty canvas reveals this way: a canvas
 * already showing the graph (a poll, a focus click, a refresh) takes every
 * change at once, so nothing on it flickers.
 *
 * The reveal holds at its first slice until `framed`. React Flow culls nodes
 * outside the viewport, so slices revealed before the canvas is fitted stay
 * unmounted and then mount together when the fit lands: one commit of the
 * whole graph, which is what revealing in slices exists to avoid.
 *
 * `complete` is true once every node has been handed over.
 */
export function useProgressiveReveal(
  nodes: TopologyCanvasNode[],
  edges: LinkEdge[],
  framed: boolean,
): { nodes: TopologyCanvasNode[]; edges: LinkEdge[]; complete: boolean } {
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
    if (complete || !framed) {
      return;
    }
    const frame = window.requestAnimationFrame(() => setShown((n) => n + REVEAL_PER_FRAME));
    return () => window.cancelAnimationFrame(frame);
  }, [complete, framed, shown]);

  return useMemo(() => {
    if (complete) {
      return { nodes, edges, complete };
    }
    const revealed = nodes.slice(0, shown);
    const ids = new Set(revealed.map((node) => node.id));
    return {
      nodes: revealed,
      edges: edges.filter((edge) => ids.has(edge.source) && ids.has(edge.target)),
      complete,
    };
  }, [complete, nodes, edges, shown]);
}
