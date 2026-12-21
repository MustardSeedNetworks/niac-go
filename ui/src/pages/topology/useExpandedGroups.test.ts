import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import { TOPOLOGY_EXPANDED_KEY } from './persistence';
import { useExpandedGroups } from './useExpandedGroups';

const render = (pack: string) =>
  renderHook((props: { pack: string }) => useExpandedGroups(props.pack), {
    initialProps: { pack },
  });

describe('useExpandedGroups', () => {
  beforeEach(() => window.localStorage.clear());

  it('opens every pack on the overview', () => {
    const { result } = render('campus');
    expect(result.current.expanded.size).toBe(0);
  });

  it('remembers the groups opened in each pack apart', () => {
    const { result, rerender } = render('campus');
    act(() => result.current.expand('group:ACC-01'));
    rerender({ pack: 'hospital' });
    expect(result.current.expanded.size).toBe(0);
    act(() => result.current.expand('group:WARD-SW'));

    const reloaded = render('campus');
    expect([...reloaded.result.current.expanded]).toEqual(['group:ACC-01']);
    expect(JSON.parse(window.localStorage.getItem(TOPOLOGY_EXPANDED_KEY) ?? '{}')).toEqual({
      campus: ['group:ACC-01'],
      hospital: ['group:WARD-SW'],
    });
  });

  it('keeps the set the same object until a group opens or closes', () => {
    const { result, rerender } = render('campus');
    const empty = result.current.expanded;
    act(() => result.current.collapse('group:ACC-01'));
    act(() => result.current.reset());
    rerender({ pack: 'campus' });
    expect(result.current.expanded).toBe(empty);

    act(() => result.current.expand('group:ACC-01'));
    const opened = result.current.expanded;
    expect(opened).not.toBe(empty);
    act(() => result.current.expand('group:ACC-01'));
    expect(result.current.expanded).toBe(opened);
  });

  it('collapses one group, and reset collapses all of them', () => {
    const { result } = render('campus');
    act(() => {
      result.current.expand('group:A');
      result.current.expand('group:B');
    });
    act(() => result.current.collapse('group:A'));
    expect([...result.current.expanded]).toEqual(['group:B']);
    act(() => result.current.reset());
    expect(result.current.expanded.size).toBe(0);
    expect(window.localStorage.getItem(TOPOLOGY_EXPANDED_KEY)).toBe('{}');
  });

  it('reports a regroup once, after a group opens or closes', () => {
    const { result } = render('campus');
    expect(result.current.takeRegrouped()).toBe(false);
    act(() => result.current.expand('group:A'));
    expect(result.current.takeRegrouped()).toBe(true);
    expect(result.current.takeRegrouped()).toBe(false);
    act(() => result.current.collapse('group:A'));
    expect(result.current.takeRegrouped()).toBe(true);
  });
});
