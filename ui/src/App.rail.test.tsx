/**
 * App.rail.test.tsx — the rail as the shell wires it: the theme toggle shared
 * with Settings and the phone drawer, the scenario switcher, the connection
 * verdict, and the collapsed rail's names and labels.
 *
 * What needs a layout engine stays in e2e/shell-top.spec.ts: the real Tab
 * order through the page, control sizes and containment, and the native
 * `color-scheme` the stylesheet sets.
 */
import { configure, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { ScopeProvider } from './contexts/ScopeContext';
import { resetThemeStore } from './hooks/useTheme';
import { MemoryDataRouter } from './test/MemoryDataRouter';
import { isTooltipShown, tooltipOf } from './test/tooltipDom';

const responses = vi.hoisted(() => ({
  fetchSimulationStatus: {
    running: true,
    sessionId: 'hospital',
    deviceCount: 0,
    uptimeSeconds: 1,
    sessions: ['hospital', 'warehouse'].map((sessionId) => ({
      running: true,
      sessionId,
      deviceCount: 0,
      uptimeSeconds: 1,
    })),
  },
  fetchSessions: [],
}));

vi.mock('./api/client', async (importOriginal) =>
  (await import('./test/stubFetchExports')).stubFetchExports(
    await importOriginal<Record<string, unknown>>(),
    responses,
  ),
);
vi.mock('./api/requestCore', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  deduplicatedGet: vi.fn(async () => ({ scope: 'admin' })),
}));

configure({ asyncUtilTimeout: 5000 });
// The first render of the whole shell resolves its lazy chunks under coverage, which
// takes most of vitest's 5 s default on a loaded runner (see App.primaryAction.test.tsx).
vi.setConfig({ testTimeout: 20_000 });

const originalMatchMedia = window.matchMedia;

/** Makes the operating system report a colour scheme; the theme store reads it. */
function stubOperatingSystem(scheme: 'light' | 'dark') {
  window.matchMedia = ((query: string) => ({
    matches: scheme === 'dark',
    media: query,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  })) as unknown as typeof window.matchMedia;
  resetThemeStore();
}

beforeEach(() => {
  window.localStorage.clear();
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL) =>
      String(input).endsWith('/api/v1/version')
        ? Promise.resolve(Response.json({ version: '1.2.3' }))
        : new Promise<Response>(() => {}),
    ),
  );
});

afterEach(() => {
  vi.unstubAllGlobals();
  window.matchMedia = originalMatchMedia;
  window.localStorage.clear();
  document.documentElement.classList.remove('dark');
});

function renderShell(path = '/definitely/not/a/page') {
  return render(
    <MemoryDataRouter initialEntries={[path]}>
      <ScopeProvider>
        <App />
      </ScopeProvider>
    </MemoryDataRouter>,
  );
}

const desktopRail = async () => within(await screen.findByTestId('sidebar-desktop'));

/** The product control is a menu of radio items: open it and choose one. */
async function chooseSession(
  user: ReturnType<typeof userEvent.setup>,
  rail: ReturnType<typeof within>,
  id: string,
) {
  await user.click(rail.getByTestId('rail-product-slot'));
  await user.click(await screen.findByRole('menuitemradio', { name: id }));
}

describe('theme', () => {
  it('is one choice: Settings and the rail toggle share the visible theme', async () => {
    stubOperatingSystem('dark');
    const user = userEvent.setup();
    renderShell();
    const rail = await desktopRail();

    await user.click(rail.getByTestId('rail-settings'));
    const drawer = within(await screen.findByTestId('settings-drawer'));
    await user.click(drawer.getByRole('tab', { name: 'Appearance' }));
    await user.click(drawer.getByRole('radio', { name: 'Light' }));
    await user.click(screen.getByTestId('settings-drawer-close'));

    expect(document.documentElement).not.toHaveClass('dark');
    expect(rail.getByTestId('rail-theme')).toHaveAccessibleName('Switch to dark mode');
    await user.click(rail.getByTestId('rail-theme'));
    expect(document.documentElement).toHaveClass('dark');
  });

  it.each(['light', 'dark'] as const)(
    'follows an OS set to %s until the operator picks a side, and keeps the pick after a reload',
    async (scheme) => {
      stubOperatingSystem(scheme);
      const user = userEvent.setup();
      const own = scheme === 'dark';
      const first = renderShell();
      expect(document.documentElement.classList.contains('dark')).toBe(own);

      await user.click((await desktopRail()).getByTestId('rail-theme'));
      expect(document.documentElement.classList.contains('dark')).toBe(!own);

      // A reload: the page is gone, the stored choice and the OS are not.
      first.unmount();
      resetThemeStore();
      renderShell();
      await desktopRail();
      expect(document.documentElement.classList.contains('dark')).toBe(!own);
    },
  );

  it('is shared by the phone drawer, which keeps its controls after the desktop rail collapsed', async () => {
    stubOperatingSystem('dark');
    window.localStorage.setItem('niac-sidebar-collapsed', 'true');
    const user = userEvent.setup();
    renderShell();
    await user.click((await desktopRail()).getByTestId('rail-theme'));
    expect(document.documentElement).not.toHaveClass('dark');

    await user.click(screen.getByTestId('mobile-menu-toggle'));
    const drawer = screen.getByTestId('sidebar-mobile');
    const rail = within(drawer);
    expect(rail.getByTestId('rail-theme')).toHaveAccessibleName('Switch to dark mode');
    expect(rail.getByTestId('rail-product-slot')).toBeVisible();

    rail.getByTestId('rail-theme').focus();
    await user.keyboard('{Enter}');
    expect(document.documentElement).toHaveClass('dark');

    await chooseSession(user, rail, 'warehouse');
    expect(rail.getByTestId('rail-product-slot')).toHaveTextContent('warehouse');
    // The status belongs to the rail alone, never to the page beside it.
    expect(within(screen.getByRole('main')).queryByTestId('rail-status')).not.toBeInTheDocument();

    await user.click(screen.getByTestId('mobile-menu-toggle'));
    expect(within(drawer).queryAllByRole('button')).toHaveLength(0);
  });
});

describe.each([false, true])('desktop rail, collapsed=%s', (collapsed) => {
  beforeEach(() => {
    window.localStorage.setItem('niac-sidebar-collapsed', String(collapsed));
  });

  it('reads the connection as a verdict, toggles the theme by keyboard, and switches scenario', async () => {
    stubOperatingSystem('dark');
    const user = userEvent.setup();
    renderShell();
    const rail = await desktopRail();

    // A pill in the rail, a dot when collapsed: a verdict to read, not a control.
    expect(await rail.findByTestId('rail-status')).toBeVisible();
    if (!collapsed) {
      await waitFor(() => expect(rail.getByTestId('rail-status')).toHaveTextContent('Connected'));
    }
    expect(within(screen.getByRole('main')).queryByTestId('rail-status')).not.toBeInTheDocument();

    const theme = rail.getByTestId('rail-theme');
    theme.focus();
    await user.keyboard('{Enter}');
    expect(theme).toHaveAccessibleName('Switch to dark mode');
    expect(document.documentElement).not.toHaveClass('dark');

    // A collapsed rail shows the scenario as an icon; expand it to read the choice.
    if (collapsed) {
      rail.getByTestId('rail-collapse').focus();
      await user.keyboard('{Enter}');
    }
    await chooseSession(user, rail, 'warehouse');
    expect(rail.getByTestId('rail-product-slot')).toHaveTextContent('warehouse');
  });
});

describe('collapsed navigation', () => {
  it('keeps every name and reveals its label on focus', async () => {
    const user = userEvent.setup();
    renderShell();
    const rail = await desktopRail();
    const buttons = await rail.findAllByTestId(/^nav-item-/);
    const names = buttons.map((button) => ({
      id: button.getAttribute('data-testid') ?? '',
      name: button.getAttribute('aria-label') ?? '',
    }));
    expect(names.length).toBeGreaterThan(0);

    await user.click(rail.getByRole('button', { name: 'Collapse sidebar' }));
    for (const { id, name } of names) {
      expect(name).not.toBe('');
      expect(rail.getByTestId(id)).toHaveAccessibleName(name);
    }

    const simulation = rail.getByTestId('nav-item-runtime');
    const bubble = tooltipOf(simulation);
    simulation.focus();
    await waitFor(() => expect(isTooltipShown(bubble)).toBe(true));
    expect(simulation).toHaveAccessibleDescription(/.+/);

    await user.keyboard('{Escape}');
    expect(isTooltipShown(bubble)).toBe(false);
    expect(simulation).toHaveFocus();

    await user.click(simulation);
    expect(rail.getByTestId('nav-item-runtime')).toHaveAttribute('aria-current', 'page');
  });
});
