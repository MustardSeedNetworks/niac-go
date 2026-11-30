import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { PaneSplitter } from './PaneSplitter';

describe('PaneSplitter', () => {
  it('moves in steps with the arrow keys, within its bounds', () => {
    const onChange = vi.fn();
    const { rerender } = render(
      <PaneSplitter
        label="Resize"
        value={40}
        min={10}
        max={42}
        onChange={onChange}
        containerHeight={() => 500}
      />,
    );
    const bar = screen.getByRole('separator', { name: 'Resize' });
    fireEvent.keyDown(bar, { key: 'ArrowDown' });
    expect(onChange).toHaveBeenLastCalledWith(42);
    rerender(
      <PaneSplitter
        label="Resize"
        value={12}
        min={10}
        max={42}
        onChange={onChange}
        containerHeight={() => 500}
      />,
    );
    fireEvent.keyDown(bar, { key: 'ArrowUp' });
    expect(onChange).toHaveBeenLastCalledWith(10);
  });

  it('follows a drag as a share of the container', () => {
    const onChange = vi.fn();
    render(
      <PaneSplitter
        label="Resize"
        value={40}
        min={10}
        max={80}
        onChange={onChange}
        containerHeight={() => 500}
      />,
    );
    const bar = screen.getByRole('separator', { name: 'Resize' });
    bar.setPointerCapture = vi.fn();
    fireEvent.pointerDown(bar, { clientY: 100, pointerId: 1 });
    fireEvent.pointerMove(bar, { clientY: 150, pointerId: 1 });
    expect(onChange).toHaveBeenLastCalledWith(50);
  });
});
