import type { DeviceNode, GroupNode, TopologyCanvasNode } from '@mustardseednetworks/topology-map';
import { act, renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { useCanvasNames } from './useCanvasNames';

const device = (id: string, x: number, rank: number): DeviceNode => ({
  id,
  type: 'device',
  position: { x, y: 0 },
  data: { label: id, type: 'switch', rank },
});

const group: GroupNode = {
  id: 'group:core-rtr',
  type: 'deviceGroup',
  position: { x: 2000, y: 0 },
  data: { rank: 1, type: 'host', parent: 'core-rtr', members: ['a', 'b', 'c'] },
};

const links = [
  { source: 'core-rtr', target: 'access-sw', label: '' },
  { source: 'core-rtr', target: group.id, label: '' },
];

describe('useCanvasNames', () => {
  it('shows no name until the canvas reports its zoom, then the ones that fit', () => {
    // At zoom 0.25 the two devices' names would overlap; the core claims the spot.
    const nodes: TopologyCanvasNode[] = [
      device('core-rtr', 0, 0),
      device('access-sw', 120, 2),
      group,
    ];
    const { result } = renderHook(() => useCanvasNames(nodes, links));
    expect(result.current.visible.size).toBe(0);

    act(() => result.current.onZoom(0.25));
    expect(result.current.visible).toEqual(new Set(['core-rtr', 'group:core-rtr']));

    act(() => result.current.onZoom(1));
    expect(result.current.visible.size).toBe(3);
  });

  it('keeps the visible set when a move changes nothing it shows', () => {
    const { result, rerender } = renderHook(
      ({ nodes }: { nodes: TopologyCanvasNode[] }) => useCanvasNames(nodes, links),
      { initialProps: { nodes: [device('core-rtr', 0, 0), group] } },
    );
    act(() => result.current.onZoom(1));
    const shown = result.current.visible;
    rerender({ nodes: [device('core-rtr', 10, 0), group] });
    expect(result.current.visible).toBe(shown);
  });

  it('recomputes only when the zoom crosses a step', () => {
    const { result } = renderHook(() => useCanvasNames([group], links));
    act(() => result.current.onZoom(0.5));
    const step = result.current.step;
    act(() => result.current.onZoom(0.51));
    expect(result.current.step).toBe(step);
    act(() => result.current.onZoom(0.8));
    expect(result.current.step).not.toBe(step);
  });

  it('sets the canvas zoom variable on every move', () => {
    const { result } = renderHook(() => useCanvasNames([group], links));
    const canvas = document.createElement('div');
    result.current.canvasRef.current = canvas;
    act(() => result.current.onZoom(0.37));
    expect(canvas.style.getPropertyValue('--topology-zoom')).toBe('0.37');
  });
});
