/**
 * App.drawers.test.tsx — the Help and Settings drawers as the shell wires them
 * to the rail: what opens them, where focus goes, what it returns to, and how
 * their copy follows the language.
 *
 * Rendered on the unknown-route page, the cheapest page that still has the
 * whole shell around it.
 */
import { configure, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { ScopeProvider } from './contexts/ScopeContext';
import i18n from './i18n';
import { MemoryDataRouter } from './test/MemoryDataRouter';
import { isTooltipShown, tooltipOf } from './test/tooltipDom';

const responses = vi.hoisted(() => ({
  fetchSessions: [{ sessionId: 'sim-1', deviceCount: 1, interface: 'eth0' }],
  fetchSimulationStatus: {
    sessionId: 'sim-1',
    running: true,
    deviceCount: 1,
    uptimeSeconds: 42,
    interface: 'eth0',
  },
  fetchAlerts: { packetsThreshold: 0, webhookUrl: '' },
  fetchDevices: [],
  fetchUsableInterfaces: { interfaces: [{ name: 'eth0', addresses: ['10.0.0.9'] }] },
  fetchSegments: [],
}));

vi.mock('./api/client', async (importOriginal) =>
  (await import('./test/stubFetchExports')).stubFetchExports(
    await importOriginal<Record<string, unknown>>(),
    responses,
  ),
);
vi.mock('./api/library-client', async (importOriginal) =>
  (await import('./test/stubFetchExports')).stubFetchExports(
    await importOriginal<Record<string, unknown>>(),
    responses,
  ),
);
vi.mock('./api/scenario-client', async (importOriginal) =>
  (await import('./test/stubFetchExports')).stubFetchExports(
    await importOriginal<Record<string, unknown>>(),
    responses,
  ),
);
vi.mock('./api/capture', async (importOriginal) =>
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

// Lazy pages resolve for the first time under coverage; see App.primaryAction.
const SLOW_ROUTE_MS = 20_000;

beforeEach(() => {
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL) =>
      String(input) === '/__version'
        ? Promise.resolve(
            Response.json({
              version: '1.2.3-build',
              commit: 'abc',
              buildTime: 'now',
              uiBuildHash: 'h',
            }),
          )
        : new Promise<Response>(() => {}),
    ),
  );
});

afterEach(async () => {
  vi.unstubAllGlobals();
  await i18n.changeLanguage('en');
  window.localStorage.removeItem('niac-language');
});

async function renderShell(path = '/definitely/not/a/page') {
  render(
    <MemoryDataRouter initialEntries={[path]}>
      <ScopeProvider>
        <App />
      </ScopeProvider>
    </MemoryDataRouter>,
  );
  return within(await screen.findByTestId('sidebar-desktop'));
}

describe('settings drawer', () => {
  it('opens from the rail and closes from its close button', async () => {
    const user = userEvent.setup();
    const rail = await renderShell();

    await user.click(rail.getByTestId('rail-settings'));
    expect(await screen.findByTestId('settings-drawer')).toBeVisible();

    await user.click(screen.getByTestId('settings-drawer-close'));
    expect(screen.queryByTestId('settings-drawer')).not.toBeInTheDocument();
  });
});

describe('command palette', () => {
  it('opens on Ctrl+K and runs a page jump and the Settings action', async () => {
    const user = userEvent.setup();
    await renderShell();

    await user.keyboard('{Control>}k{/Control}');
    const palette = within(await screen.findByRole('dialog', { name: 'Command palette' }));
    await user.click(palette.getByRole('option', { name: /Topology/ }));
    expect(screen.queryByRole('dialog', { name: 'Command palette' })).not.toBeInTheDocument();
    expect(
      await screen.findByRole(
        'heading',
        { level: 1, name: /Topology/ },
        { timeout: SLOW_ROUTE_MS },
      ),
    ).toBeInTheDocument();

    await user.keyboard('{Control>}k{/Control}');
    await user.click(
      within(await screen.findByRole('dialog', { name: 'Command palette' })).getByRole('option', {
        name: 'Open Settings',
      }),
    );
    expect(await screen.findByTestId('settings-drawer')).toBeVisible();
  });
});

describe('help drawer', () => {
  it('opens from the rail, shows the NIAC version badge, and closes from its close button', async () => {
    const user = userEvent.setup();
    const rail = await renderShell();
    expect(screen.queryByTestId('help-drawer')).not.toBeInTheDocument();

    await user.click(rail.getByTestId('rail-help'));
    const drawer = await screen.findByTestId('help-drawer');
    expect(drawer).toBeVisible();
    // The build hash and commit follow the version, so match the lead only.
    await waitFor(() =>
      expect(screen.getByTestId('help-drawer-version')).toHaveTextContent(/^NIAC v1\.2\.3-build/),
    );

    await user.click(screen.getByTestId('help-drawer-close'));
    expect(drawer).not.toBeInTheDocument();
  });

  it('opened by keyboard, takes focus on its first button, tabs close then search, and gives focus back on close', async () => {
    const user = userEvent.setup();
    const rail = await renderShell();
    const help = rail.getByTestId('rail-help');

    help.focus();
    await user.keyboard('{Enter}');
    const drawer = within(await screen.findByTestId('help-drawer'));
    const close = drawer.getByRole('button', { name: 'Close help' });
    expect(drawer.getAllByRole('button')[0]).toHaveFocus();

    close.focus();
    await user.tab();
    const search = drawer.getByRole('searchbox');
    expect(search).toHaveFocus();

    // Tab from the search around the drawer: focus never leaves it, the close
    // button is one stop, and the cycle returns to the search.
    let closeStops = 0;
    let completedCycle = false;
    for (let step = 0; step < 70 && !completedCycle; step++) {
      await user.tab();
      expect(screen.getByTestId('help-drawer')).toContainElement(
        document.activeElement as HTMLElement,
      );
      if (document.activeElement === close) closeStops++;
      completedCycle = document.activeElement === search;
    }
    expect(completedCycle).toBe(true);
    expect(closeStops).toBe(1);
    expect(drawer.getAllByRole('button', { name: 'Close help' })).toHaveLength(1);

    close.focus();
    await user.keyboard('{Enter}');
    expect(screen.queryByTestId('help-drawer')).not.toBeInTheDocument();
    expect(help).toHaveFocus();
  });

  it('clears the Help tooltip when activated, moves focus into the drawer, and Escape closes it', async () => {
    const user = userEvent.setup();
    const rail = await renderShell();
    const help = rail.getByTestId('rail-help');
    const bubble = tooltipOf(help);

    await user.hover(help);
    await waitFor(() => expect(isTooltipShown(bubble)).toBe(true));
    await user.click(help);

    expect(await screen.findByTestId('help-drawer')).toBeVisible();
    expect(isTooltipShown(bubble)).toBe(false);
    expect(screen.getByTestId('help-drawer-close')).toHaveFocus();

    await user.keyboard('{Escape}');
    expect(screen.queryByTestId('help-drawer')).not.toBeInTheDocument();
  });

  it(
    'renders page help and the shared glossary from the active locale',
    async () => {
      await i18n.changeLanguage('es');
      const user = userEvent.setup();
      const pages = [
        ['/new-simulation', 'Revisar antes de iniciar'],
        ['/runtime', 'Inicie, detenga e inspeccione la simulación.'],
        ['/packets', 'Captura en vivo'],
      ] as const;

      for (const [route, text] of pages) {
        const { unmount } = render(
          <MemoryDataRouter initialEntries={[route]}>
            <ScopeProvider>
              <App />
            </ScopeProvider>
          </MemoryDataRouter>,
        );
        await user.click(
          await screen.findByRole(
            'button',
            { name: /^Abrir la ayuda de / },
            { timeout: SLOW_ROUTE_MS },
          ),
        );
        const drawer = within(await screen.findByTestId('help-drawer'));
        expect(drawer.getAllByText(text, { exact: false }).at(-1)).toBeVisible();
        await user.click(screen.getByTestId('help-drawer-close'));
        unmount();
      }

      const rail = await renderShell();
      await user.click(rail.getByTestId('rail-help'));
      const drawer = within(await screen.findByTestId('help-drawer'));
      await user.click(drawer.getByRole('tab', { name: 'Glosario' }));
      await user.type(drawer.getByRole('searchbox'), 'Borrador');
      expect(await drawer.findByText('Borrador', { exact: true })).toBeVisible();
      expect(
        drawer.getByText('Configuración de simulación guardada y editable.', { exact: false }),
      ).toBeVisible();
      expect(drawer.queryByText('Draft', { exact: true })).not.toBeInTheDocument();
    },
    SLOW_ROUTE_MS * 2,
  );
});
