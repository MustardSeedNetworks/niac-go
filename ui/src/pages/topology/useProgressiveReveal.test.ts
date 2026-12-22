import type { DeviceNode, LinkEdge } from '@mustardseednetworks/topology-map';
import { act, renderHook, waitFor } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { useProgressiveReveal } from './useProgressiveReveal';

const nodes = (count: number): DeviceNode[] =>
  Array.from({ length: count }, (_, i) => ({
    id: `n${i}`,
    type: 'device',
    position: { x: i, y: 0 },
    data: { label: `n${i}`, type: 'switch' },
  }));
const chain = (count: number): LinkEdge[] =>
  Array.from({ length: count - 1 }, (_, i) => ({
    id: `e${i}`,
    source: `n${i}`,
    target: `n${i + 1}`,
  }));

describe('useProgressiveReveal', () => {
  it('reveals a graph on an empty canvas a slice at a time, edges with both ends shown', async () => {
    const { result, rerender } = renderHook(
      (props) => useProgressiveReveal(props.nodes, props.edges, true),
      {
        initialProps: { nodes: [] as DeviceNode[], edges: [] as LinkEdge[] },
      },
    );
    const graph = { nodes: nodes(150), edges: chain(150) };
    rerender(graph);

    expect(result.current.nodes).toHaveLength(60);
    expect(result.current.edges).toHaveLength(59);
    expect(result.current.complete).toBe(false);
    await waitFor(() => expect(result.current.nodes).toBe(graph.nodes));
    expect(result.current.edges).toBe(graph.edges);
    expect(result.current.complete).toBe(true);
  });

  it('hands a change to a graph already on the canvas over whole', async () => {
    const first = { nodes: nodes(150), edges: chain(150) };
    const { result, rerender } = renderHook(
      (props) => useProgressiveReveal(props.nodes, props.edges, true),
      {
        initialProps: { nodes: [] as DeviceNode[], edges: [] as LinkEdge[] },
      },
    );
    rerender(first);
    await waitFor(() => expect(result.current.nodes).toBe(first.nodes));

    const next = { nodes: nodes(140), edges: chain(140) };
    rerender(next);

    expect(result.current.nodes).toBe(next.nodes);
  });

  it('holds at the first slice until the canvas is framed', async () => {
    const graph = { nodes: nodes(150), edges: chain(150) };
    const { result, rerender } = renderHook(
      (props) => useProgressiveReveal(props.nodes, props.edges, props.framed),
      {
        initialProps: { nodes: [] as DeviceNode[], edges: [] as LinkEdge[], framed: false },
      },
    );
    rerender({ ...graph, framed: false });
    // Frames pass with the fit still owed; nothing past the first slice shows.
    await act(
      () =>
        new Promise<void>((resolve) =>
          requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
        ),
    );
    expect(result.current.nodes).toHaveLength(60);

    rerender({ ...graph, framed: true });
    await waitFor(() => expect(result.current.nodes).toBe(graph.nodes));
  });
});
