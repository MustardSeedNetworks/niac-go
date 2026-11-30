/**
 * DashboardPage.test.tsx — locks the dashboard-honesty fixes (PR
 * "Dashboard honesty + shell sim-status"):
 *   - the Error Injection catalog deep-links to /traffic with the error
 *     type preselected via query param, instead of duplicating the
 *     injection form on the dashboard
 *   - the Automation timeline card (a verbatim duplicate of Recent Runs)
 *     is gone
 *   - "View all history" points at the real Recent Runs section on
 *     /runtime instead of the top of that page
 *   - the RX/TX and DNS/DHCP stat cards show both real counters as a
 *     labeled pair, not one smuggled into the other's helper text
 *   - the primary action is "Start a Simulation" when idle and "View
 *     Simulation" while one runs, both linking to /runtime
 */

import enPages from '@locales/en/pages.json';
import { render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type {
  ErrorInjectionInfo,
  HistoryRecord,
  SimulationStatus,
  StackStatsResponse,
} from '../api/types';
import { AppProvider } from '../contexts/AppContext';
import '../i18n';
import { DashboardPage } from './DashboardPage';

const fetchSimulationStatus = vi.fn<() => Promise<SimulationStatus>>();
const fetchStats = vi.fn<() => Promise<StackStatsResponse>>();
const fetchDevices = vi.fn();
const fetchHistory = vi.fn<() => Promise<HistoryRecord[]>>();
const fetchNeighbors = vi.fn();
const fetchVersion = vi.fn();
const fetchErrorTypes = vi.fn<() => Promise<ErrorInjectionInfo>>();
const fetchInterfaces = vi.fn();

vi.mock('../api/client', () => ({
  fetchSimulationStatus: () => fetchSimulationStatus(),
  fetchStats: () => fetchStats(),
  fetchDevices: () => fetchDevices(),
  fetchHistory: () => fetchHistory(),
  fetchNeighbors: () => fetchNeighbors(),
  fetchVersion: () => fetchVersion(),
  fetchErrorTypes: () => fetchErrorTypes(),
  fetchInterfaces: () => fetchInterfaces(),
}));

const stats: StackStatsResponse = {
  timestamp: new Date().toISOString(),
  interface: 'eth0',
  version: '0.0.0',
  deviceCount: 5,
  stack: {
    packetsSent: 200,
    packetsReceived: 1000,
    packetsDropped: 0,
    packetsIfDropped: 0,
    arpRequests: 0,
    arpReplies: 0,
    icmpRequests: 0,
    icmpReplies: 0,
    dnsQueries: 40,
    dhcpRequests: 12,
    snmpQueries: 0,
    errors: 0,
  },
};

const history: HistoryRecord[] = [
  {
    id: 1,
    configName: 'demo.yaml',
    startedAt: new Date().toISOString(),
    durationMs: 762000,
    interface: 'eth0',
    deviceCount: 3,
    packetsReceived: 100,
    packetsSent: 50,
    errors: 0,
  },
];

const errorInfo: ErrorInjectionInfo = {
  availableTypes: [
    { type: 'drop', description: 'Drop packets', valueKind: 'number' },
    { type: 'delay', description: 'Delay packets', valueKind: 'number' },
  ],
  info: 'Inject errors on a device interface.',
};

function renderDashboard() {
  return render(
    <MemoryRouter>
      <AppProvider>
        <DashboardPage />
      </AppProvider>
    </MemoryRouter>,
  );
}

describe('DashboardPage', () => {
  beforeEach(() => {
    fetchStats.mockReset().mockResolvedValue(stats);
    fetchDevices.mockReset().mockResolvedValue([]);
    fetchHistory.mockReset().mockResolvedValue(history);
    fetchNeighbors.mockReset().mockResolvedValue([]);
    fetchVersion.mockReset().mockResolvedValue({ version: '0.0.0' });
    fetchErrorTypes.mockReset().mockResolvedValue(errorInfo);
    fetchInterfaces.mockReset().mockResolvedValue({ interfaces: [] });
    fetchSimulationStatus.mockReset().mockResolvedValue({
      running: true,
      // Runtime reads are session-scoped, so the dashboard needs a session to
      // read stats from — a running simulation always reports one.
      sessionId: 'default',
      deviceCount: 5,
      uptimeSeconds: 120,
      interface: 'eth0',
    });
  });

  it('renders RX and TX as an honest labeled pair, not one hidden in helper text', async () => {
    renderDashboard();
    await screen.findByText('1,000'); // RX value renders once stats resolve
    expect(screen.getByText('1,000')).toBeInTheDocument();
    expect(screen.getByText('200')).toBeInTheDocument();
    expect(screen.getByText('RX')).toBeInTheDocument();
    expect(screen.getByText('TX')).toBeInTheDocument();
  });

  it('renders DNS and DHCP as an honest labeled pair, not one hidden in helper text', async () => {
    renderDashboard();
    await screen.findByText('40');
    expect(screen.getByText('40')).toBeInTheDocument();
    expect(screen.getByText('12')).toBeInTheDocument();
    expect(screen.getByText('DNS')).toBeInTheDocument();
    expect(screen.getByText('DHCP')).toBeInTheDocument();
  });

  it('does not render an Automation timeline card duplicating Recent Runs', async () => {
    renderDashboard();
    await screen.findByText('demo.yaml');
    expect(screen.queryByText('Automation timeline')).not.toBeInTheDocument();
  });

  it('"View all history" links to the real Recent Runs section on /runtime', async () => {
    renderDashboard();
    const link = await screen.findByText('View all history →');
    expect(link.closest('a')).toHaveAttribute('href', '/runtime#recent-runs');
  });

  it('offers "Start a Simulation" linking to /runtime while idle', async () => {
    fetchSimulationStatus
      .mockReset()
      .mockResolvedValue({ running: false, deviceCount: 0, uptimeSeconds: 0 });
    renderDashboard();
    const link = await screen.findByText('Start a Simulation');
    expect(link.closest('a')).toHaveAttribute('href', '/runtime');
    expect(screen.queryByText('View Simulation')).not.toBeInTheDocument();
  });

  it('offers "View Simulation" instead of Start while a simulation runs', async () => {
    renderDashboard();
    const link = await screen.findByText('View Simulation');
    expect(link.closest('a')).toHaveAttribute('href', '/runtime');
    expect(screen.queryByText('Start a Simulation')).not.toBeInTheDocument();
  });

  it('names the interface and device count while a simulation runs', async () => {
    renderDashboard();
    expect(await screen.findByText('Simulating 5 devices on eth0')).toBeInTheDocument();
  });

  it('reports no data rather than all-clear while the first poll is in flight', async () => {
    fetchSimulationStatus.mockReset().mockReturnValue(new Promise<SimulationStatus>(() => {}));
    const { container } = renderDashboard();
    await waitFor(() => expect(container.querySelector('[data-state]')).toBeInTheDocument());
    expect(container.querySelector('[data-state]')).toHaveAttribute('data-state', 'unknown');
  });

  it('prints em dashes rather than zeros when the daemon is not answering', async () => {
    fetchSimulationStatus.mockReset().mockResolvedValue(null as unknown as SimulationStatus);
    const { container } = renderDashboard();
    expect(await screen.findByText('The daemon is not answering')).toBeInTheDocument();
    const rollup = container.querySelector('[data-state]');
    expect(rollup).toHaveAttribute('data-state', 'unknown');
    // Devices and Uptime are unmeasurable without a daemon, not zero. The
    // stat cards below print their own dashes for the same reason, so scope
    // the count to the rollup's own figures.
    expect(within(rollup as HTMLElement).getAllByText('—')).toHaveLength(2);
  });

  it("uses the daemon's own reason as the headline when the stack is degraded", async () => {
    fetchSimulationStatus.mockReset().mockResolvedValue({
      running: true,
      sessionId: 'default',
      deviceCount: 5,
      uptimeSeconds: 120,
      interface: 'eth0',
      degraded: true,
      degradedReason: 'Shared trunk veth is down',
    });
    const { container } = renderDashboard();
    expect(await screen.findByText('Shared trunk veth is down')).toBeInTheDocument();
    expect(container.querySelector('[data-state]')).toHaveAttribute('data-state', 'warn');
  });

  it('names every quick action by its destination page title, and every one is a link (#2186)', async () => {
    renderDashboard();
    const actions = await screen.findByTestId('quick-actions');
    const links = within(actions).getAllByRole('link');

    // Every tile is a link: no tile is a local toggle wearing a card's clothes.
    expect(within(actions).queryAllByRole('button')).toHaveLength(0);
    expect(links.length).toBeGreaterThan(0);

    // The expected name is the destination page's own title, read from the
    // locale file the page header renders — not a second English literal.
    const titleByPath: Record<string, string> = {
      '/traffic': enPages.traffic.title,
      '/debug': enPages.debug.title,
      '/topology': enPages.topology.title,
    };

    for (const link of links) {
      const path = link.getAttribute('href') ?? '';
      const title = titleByPath[path];
      if (title === undefined) {
        throw new Error(`quick action links to ${path}, which is not a registered page`);
      }
      expect(link).toHaveTextContent(title);
    }

    // One tile per destination: the page's own rule is that a label may not
    // appear twice on it (see the rollup's primary action), so the two tiles
    // that used to lead to /traffic under two names are now one.
    const labels = links.map((l) => l.textContent);
    expect(new Set(labels).size).toBe(labels.length);
    expect(links.filter((l) => l.getAttribute('href') === '/traffic')).toHaveLength(1);
  });

  it('deep-links each catalog error type to /traffic with the type preselected, instead of an inline form', async () => {
    renderDashboard();
    const toggle = await screen.findByRole('button', { name: /Error Injection Types/ });
    toggle.click();

    const dropLink = await screen.findByText('drop');
    expect(dropLink.closest('a')).toHaveAttribute('href', '/traffic?errorType=drop');

    const delayLink = screen.getByText('delay');
    expect(delayLink.closest('a')).toHaveAttribute('href', '/traffic?errorType=delay');

    // No inline injection form (device/interface/value inputs) on the dashboard.
    expect(screen.queryByRole('slider')).not.toBeInTheDocument();
  });
});
