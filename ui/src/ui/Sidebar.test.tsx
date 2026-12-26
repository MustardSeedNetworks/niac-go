/**
 * NIAC's folding group in the shared rail. What the rail and the phone menu do
 * on their own is ui-shared's and tested there.
 */
import { fireEvent, render, screen, within } from '@testing-library/react';
import { Boxes } from 'lucide-react';
import { describe, expect, it } from 'vitest';
import { MemoryDataRouter } from '../test/MemoryDataRouter';
import { testFooter } from '../test/railFooter';
import { SidebarLayout } from './Sidebar';

describe('SidebarLayout collapsible group', () => {
  function renderAt(path: string) {
    render(
      <MemoryDataRouter initialEntries={[path]}>
        <SidebarLayout
          groups={[
            {
              id: 'run',
              label: 'Run',
              items: [{ path: '/devices', label: 'Devices', icon: Boxes }],
            },
            {
              id: 'build',
              label: 'Build',
              collapsible: true,
              items: [
                { path: '/library/walks', label: 'Walks', icon: Boxes },
                { path: '/config-diff', label: 'Compare', icon: Boxes },
              ],
            },
          ]}
          footer={testFooter}
        >
          <div />
        </SidebarLayout>
      </MemoryDataRouter>,
    );
    return screen.getByTestId('sidebar-desktop');
  }

  it('shows only its heading until opened', () => {
    const rail = renderAt('/devices');
    const toggle = within(rail).getByTestId('nav-group-toggle-build');
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(within(rail).queryByTestId('nav-item-library/walks')).toBeNull();

    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    expect(within(rail).getByTestId('nav-item-library/walks')).toBeInTheDocument();
  });

  it('opens by itself while one of its pages is current, with no dead toggle', () => {
    const rail = renderAt('/library/walks');
    expect(within(rail).getByTestId('nav-item-library/walks')).toBeInTheDocument();
    expect(within(rail).queryByTestId('nav-group-toggle-build')).toBeNull();
    expect(within(rail).getByRole('list', { name: 'Build' })).toBeInTheDocument();
  });
});
