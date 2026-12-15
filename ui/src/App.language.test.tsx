/**
 * App.language.test.tsx — the shell renders in the active language. Which
 * language the app boots in, from the stored `niac-language`, is covered by
 * i18n/i18n.detection.test.ts; the switch itself by
 * components/SettingsDrawer.language.test.tsx.
 */
import { configure, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { ScopeProvider } from './contexts/ScopeContext';
import i18n from './i18n';
import { MemoryDataRouter } from './test/MemoryDataRouter';

const responses = vi.hoisted(() => ({
  fetchSessions: [{ sessionId: 'sim-1', deviceCount: 1, interface: 'eth0' }],
  fetchSimulationStatus: {
    sessionId: 'sim-1',
    running: true,
    deviceCount: 1,
    uptimeSeconds: 42,
    interface: 'eth0',
  },
  fetchDevices: [],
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

afterEach(async () => {
  await i18n.changeLanguage('en');
});

function renderDashboard() {
  return render(
    <MemoryDataRouter initialEntries={['/']}>
      <ScopeProvider>
        <App />
      </ScopeProvider>
    </MemoryDataRouter>,
  );
}

describe('shell language', () => {
  it('renders English, with the Dashboard label in the rail and <html lang="en">', async () => {
    renderDashboard();

    const rail = within(await screen.findByTestId('sidebar-desktop'));
    expect(rail.getByText(/^Dashboard$/)).toBeVisible();
    expect(document.documentElement.lang).toBe('en');
  });

  it('renders Spanish: the page title, <html lang="es">, and a translated rollup', async () => {
    await i18n.changeLanguage('es');
    renderDashboard();

    expect(await screen.findByTestId('page-header-title')).toHaveTextContent('Panel');
    expect(document.documentElement.lang).toBe('es');
    // The device count is a rollup figure with its own label, not a plural
    // string (those are covered by i18n/plurals.test.ts), so what is worth
    // asserting is that the rollup's copy is translated.
    const rollup = await screen.findByTestId('status-rollup');
    expect(rollup).toBeVisible();
    expect(rollup).not.toHaveTextContent(/dashboard\.rollup\./);
  });
});
