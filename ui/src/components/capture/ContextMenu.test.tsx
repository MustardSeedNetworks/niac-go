import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { ContextMenu } from './ContextMenu';

function open(onClose = vi.fn(), onSelect = vi.fn()) {
  render(
    <ContextMenu
      x={10}
      y={10}
      label="Packet details actions"
      onClose={onClose}
      groups={[
        {
          heading: 'Apply as Filter',
          items: [
            { label: 'Selected', onSelect },
            { label: 'Not Selected', onSelect: vi.fn(), disabled: true },
          ],
        },
        { items: [{ label: 'Expand All', onSelect: vi.fn() }] },
      ]}
    />,
  );
  return { onClose, onSelect };
}

describe('ContextMenu', () => {
  it('focuses the first enabled item and moves past disabled ones', () => {
    open();
    expect(screen.getByRole('menuitem', { name: 'Selected' })).toHaveFocus();
    fireEvent.keyDown(screen.getByRole('menu'), { key: 'ArrowDown' });
    expect(screen.getByRole('menuitem', { name: 'Expand All' })).toHaveFocus();
    fireEvent.keyDown(screen.getByRole('menu'), { key: 'ArrowDown' });
    expect(screen.getByRole('menuitem', { name: 'Selected' })).toHaveFocus();
  });

  it('runs an item and closes', () => {
    const { onClose, onSelect } = open();
    fireEvent.click(screen.getByRole('menuitem', { name: 'Selected' }));
    expect(onSelect).toHaveBeenCalledOnce();
    expect(onClose).toHaveBeenCalled();
  });

  it('names its groups and closes on Escape or a click outside', () => {
    const { onClose } = open();
    expect(screen.getByRole('group', { name: 'Apply as Filter' })).toBeInTheDocument();
    fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' });
    fireEvent.pointerDown(document.body);
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});
