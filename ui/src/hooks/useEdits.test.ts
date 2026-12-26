import { act, renderHook } from '@testing-library/react';
import { expect, it } from 'vitest';
import { useEdits } from './useEdits';

const same = (a: string, b: string) => a === b;
const open = () =>
  renderHook(({ loaded }) => useEdits(loaded, same), { initialProps: { loaded: 'before' } });

it('shows what was saved until something else was read', () => {
  const { result, rerender } = open();
  act(() => result.current.change(() => 'mine'));
  act(() => result.current.saved('mine', 'kept'));

  // The read after the save failed, so what was loaded is still the old value.
  rerender({ loaded: 'before' });
  expect(result.current).toMatchObject({ value: 'kept', base: 'kept', dirty: false });

  rerender({ loaded: 'theirs' });
  expect(result.current).toMatchObject({ value: 'theirs', base: 'theirs', dirty: false });
});

it('follows the daemon back to the value from before the save', () => {
  const { result, rerender } = open();
  act(() => result.current.change(() => 'kept'));
  act(() => result.current.saved('kept', 'kept'));
  rerender({ loaded: 'kept' });

  rerender({ loaded: 'before' });

  expect(result.current).toMatchObject({ value: 'before', base: 'before', dirty: false });
});

it('changes the saved value, not the one still loaded', () => {
  const { result } = open();
  act(() => result.current.change(() => 'mine'));
  act(() => result.current.saved('mine', 'kept'));

  act(() => result.current.change((value) => `${value} and more`));

  expect(result.current).toMatchObject({ value: 'kept and more', base: 'kept', dirty: true });
});
