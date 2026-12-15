import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { HelpDrawer } from './HelpDrawer';

describe('HelpDrawer — tabs', () => {
  beforeEach(() => {
    vi.spyOn(globalThis, 'fetch').mockRejectedValue(new Error('no daemon'));
  });

  it('exposes all of its tabs', () => {
    render(<HelpDrawer isOpen={true} onClose={() => undefined} />);
    expect(screen.getAllByRole('tab').length).toBeGreaterThanOrEqual(8);
  });

  it('activates the last tab, the one that used to sit outside the drawer, when clicked', () => {
    render(<HelpDrawer isOpen={true} onClose={() => undefined} />);
    const tabs = screen.getAllByRole('tab');
    const last = tabs.at(-1) as HTMLElement;
    expect(last).toHaveAttribute('aria-selected', 'false');

    fireEvent.click(last);

    expect(last).toHaveAttribute('aria-selected', 'true');
    expect(tabs[0]).toHaveAttribute('aria-selected', 'false');
  });
});
