import { buildLayout, type TopologyFilter } from '@mustardseednetworks/topology-map';
import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { NeighborRecord, TopologyGraph } from '../../api/types';
import { FakeLayoutWorker } from '../../test/fakeLayoutWorker';
import { useTopologyLayout } from './useTopologyLayout';

vi.mock('@mustardseednetworks/topology-map', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@mustardseednetworks/topology-map')>();
  return { ...actual, buildLayout: vi.fn(actual.buildLayout) };
});

vi.mock('./layoutWorker', async () => {
  const { FakeLayoutWorker } = await import('../../test/fakeLayoutWorker');
  return { createLayoutWorker: () => new FakeLayoutWorker() };
});

const topology: TopologyGraph = {
  nodes: [
    { name: 'COS-A', type: 'switch', ips: [], protocols: [], site: 'COS' },
    { name: 'COS-B', type: 'switch', ips: [], protocols: [], site: 'COS' },
    { name: 'EVT-A', type: 'switch', ips: [], protocols: [], site: 'EVT' },
  ],
  links: [{ source: 'COS-A', target: 'COS-B', label: 'Gi0/1' }],
};
const neighbors: NeighborRecord[] = [];
const allSites: TopologyFilter = {
  hidden: new Set(),
  types: new Set(),
  search: '',
  site: null,
};
const base = {
  topology,
  neighbors,
  filter: allSites,
  layoutMode: 'hierarchical' as const,
  expanded: new Set<string>() as ReadonlySet<string>,
  revision: 0,
};

const layoutRuns = () => vi.mocked(buildLayout).mock.calls.length;

function render(initial: Partial<Parameters<typeof useTopologyLayout>[0]> = {}) {
  return renderHook((props) => useTopologyLayout(props), {
    initialProps: { ...base, ...initial },
  });
}

describe('useTopologyLayout', () => {
  beforeEach(() => {
    vi.mocked(buildLayout).mockClear();
    FakeLayoutWorker.created = [];
  });

  it('lays the graph out off the page thread once, and not again for an unrelated re-render', async () => {
    const { result, rerender } = render();
    expect(result.current.layout).toBeNull();

    await waitFor(() => expect(result.current.layout).not.toBeNull());
    const first = result.current.layout;
    rerender({ ...base });
    rerender({ ...base });
    await act(() => new Promise((resolve) => setTimeout(resolve, 10)));

    expect(layoutRuns()).toBe(1);
    expect(result.current.layout).toBe(first);
    expect(FakeLayoutWorker.created).toHaveLength(1);
  });

  it('lays out again when a filter, the layout mode, the expanded groups or the revision changes', async () => {
    const { result, rerender } = render();
    await waitFor(() => expect(layoutRuns()).toBe(1));

    rerender({ ...base, filter: { ...allSites, site: 'COS' } });
    await waitFor(() => expect(layoutRuns()).toBe(2));
    await waitFor(() =>
      expect(result.current.layout?.nodes.map((n) => n.id).sort()).toEqual(['COS-A', 'COS-B']),
    );

    rerender({
      ...base,
      filter: { ...allSites, site: 'COS' },
      layoutMode: 'grid',
    });
    await waitFor(() => expect(layoutRuns()).toBe(3));

    rerender({
      ...base,
      filter: { ...allSites, site: 'COS' },
      layoutMode: 'grid',
      revision: 1,
    });
    await waitFor(() => expect(layoutRuns()).toBe(4));

    const expanded = new Set(['group:COS-A']);
    rerender({
      ...base,
      filter: { ...allSites, site: 'COS' },
      layoutMode: 'grid',
      revision: 1,
      expanded,
    });
    await waitFor(() => expect(layoutRuns()).toBe(5));
    expect(vi.mocked(buildLayout).mock.calls[4]?.[3]).toBe(expanded);
  });

  it('keeps only the answer to the latest request', async () => {
    const { result, rerender } = render();
    rerender({ ...base, filter: { ...allSites, site: 'EVT' } });

    await waitFor(() => expect(layoutRuns()).toBe(2));
    expect(result.current.layout?.nodes.map((n) => n.id)).toEqual(['EVT-A']);
  });

  it('reports a failed layout as an error', async () => {
    const { result, rerender } = render();
    await waitFor(() => expect(result.current.layout).not.toBeNull());

    const worker = FakeLayoutWorker.created[0] as FakeLayoutWorker;
    worker.failNext = true;
    rerender({ ...base, revision: 1 });

    await waitFor(() => expect(result.current.error?.message).toBe('layout failed'));
  });

  it('has no layout until the topology has loaded, and stops its worker on unmount', async () => {
    expect(render({ topology: null }).result.current.layout).toBeNull();
    expect(layoutRuns()).toBe(0);

    const { result, unmount } = render();
    await waitFor(() => expect(result.current.layout).not.toBeNull());
    unmount();
    expect(FakeLayoutWorker.created[0]?.terminated).toBe(true);
  });
});
