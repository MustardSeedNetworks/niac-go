/**
 * The phone drawer mounts its rail only while open (#2284). Parked off-canvas
 * it kept every nav link, Help, Settings and a second product mark in the
 * tree; `inert` and `invisible` hid them, but the shell still carried a menu
 * nobody could see, which seed's drawer stopped doing under UI-SEED-10.
 */
import { fireEvent, render, screen, within } from '@testing-library/react';
import { Boxes } from 'lucide-react';
import { describe, expect, it } from 'vitest';
import { MemoryDataRouter } from '../test/MemoryDataRouter';
import { testFooter } from '../test/railFooter';
import { SidebarLayout } from './Sidebar';

function renderLayout() {
  render(
    <MemoryDataRouter>
      <SidebarLayout
        groups={[
          {
            id: 'simulate',
            label: 'Simulate',
            items: [{ path: '/devices', label: 'Devices', icon: Boxes }],
          },
        ]}
        footer={testFooter}
      >
        <div />
      </SidebarLayout>
    </MemoryDataRouter>,
  );
}

describe('SidebarLayout phone drawer', () => {
  it('holds no control and no product mark while closed', () => {
    renderLayout();
    const drawer = screen.getByTestId('sidebar-mobile');

    expect(within(drawer).queryAllByRole('button')).toHaveLength(0);
    expect(within(drawer).queryByTestId('product-mark')).toBeNull();
  });

  it('mounts the rail on open, drops it again on close, and says which on the toggle', () => {
    renderLayout();
    const drawer = screen.getByTestId('sidebar-mobile');
    const toggle = screen.getByTestId('mobile-menu-toggle');

    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(toggle).toHaveAttribute('aria-controls', drawer.id);

    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    expect(within(drawer).getByTestId('nav-item-devices')).toBeInTheDocument();
    expect(within(drawer).getByTestId('rail-help')).toBeInTheDocument();
    expect(within(drawer).getByTestId('product-mark')).toBeInTheDocument();

    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(within(drawer).queryAllByRole('button')).toHaveLength(0);
  });

  it('closes the drawer when a nav item inside it is chosen', () => {
    renderLayout();
    const drawer = screen.getByTestId('sidebar-mobile');

    fireEvent.click(screen.getByTestId('mobile-menu-toggle'));
    fireEvent.click(within(drawer).getByTestId('nav-item-devices'));

    expect(within(drawer).queryByTestId('nav-item-devices')).toBeNull();
  });
});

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
              items: [{ path: '/library/walks', label: 'Walks', icon: Boxes }],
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
    const toggle = within(rail).getByTestId('nav-group-toggle-Build');
    expect(toggle).toHaveAttribute('aria-expanded', 'false');
    expect(within(rail).queryByTestId('nav-item-library/walks')).toBeNull();

    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute('aria-expanded', 'true');
    expect(within(rail).getByTestId('nav-item-library/walks')).toBeInTheDocument();
  });

  it('opens by itself while one of its pages is current, with no dead toggle', () => {
    const rail = renderAt('/library/walks');
    expect(within(rail).getByTestId('nav-item-library/walks')).toBeInTheDocument();
    expect(within(rail).queryByTestId('nav-group-toggle-Build')).toBeNull();
    expect(within(rail).getByRole('heading', { name: 'Build' })).toBeInTheDocument();
  });
});
