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
 *   - while a scenario runs, "What's happening now" names it, its port and
 *     link state, and what has come in from a tester; idle, no dead counters
 *   - the primary action is "Start a Simulation" when idle and Stop (with a
 *     one-sentence confirmation) while one runs
 */

import enPages from '@locales/en/pages.json';
import { render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/errors';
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
const stopSimulation = vi.fn();
const fetchUsableInterfaces = vi.fn();

// An authenticated operator, so Stop is not gated by scope.
vi.mock('../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
  useScope: () => ({ isAdmin: true }),
}));

vi.mock('../api/client', () => ({
  fetchSimulationStatus: () => fetchSimulationStatus(),
  fetchStats: () => fetchStats(),
  fetchDevices: () => fetchDevices(),
  fetchHistory: () => fetchHistory(),
  fetchNeighbors: () => fetchNeighbors(),
  fetchVersion: () => fetchVersion(),
  fetchErrorTypes: () => fetchErrorTypes(),
  fetchInterfaces: () => fetchInterfaces(),
  stopSimulation: (sessionId?: string) => stopSimulation(sessionId),
  fetchSimulationUnsaved: () => Promise.resolve({ unsaved: false }),
  fetchUsableInterfaces: () => fetchUsableInterfaces(),
  fetchAttachmentPolicies: () => Promise.resolve({ policies: [] }),
  fetchSimulationAttachments: () => Promise.resolve({ routed: false, attachments: [] }),
}));
vi.mock('../api/library-client', () => ({
  fetchLibraryNetworks: () => Promise.resolve([]),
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
    dhcpOffers: 6,
    dhcpAcks: 6,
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
    fetchUsableInterfaces.mockReset().mockResolvedValue({ interfaces: [] });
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

  it('shows what has come in from the tester while a scenario runs', async () => {
    renderDashboard();
    const now = await screen.findByTestId('dashboard-now');
    await within(now).findByText('1,000');
    const tester = within(now).getByTestId('now-tester');
    expect(tester).toHaveTextContent('1,000packets received');
    expect(tester).toHaveTextContent('200packets sent');
    expect(tester).toHaveTextContent('12DHCP requests');
    expect(tester).toHaveTextContent('40DNS queries');
    expect(within(now).queryByTestId('now-quiet')).not.toBeInTheDocument();
  });

  it('says that the saved simulations are starting after a restart', async () => {
    fetchSimulationStatus.mockReset().mockResolvedValue({
      running: false,
      deviceCount: 0,
      uptimeSeconds: 0,
      recovery: { state: 'starting', message: '', attemptedAt: '' },
    });
    renderDashboard();
    expect(await screen.findByText('The saved simulations are starting')).toBeInTheDocument();
  });

  it('says that more saved simulations are starting while one already runs', async () => {
    const status = await fetchSimulationStatus();
    fetchSimulationStatus.mockReset().mockResolvedValue({
      ...status,
      recovery: { state: 'starting', message: '', attemptedAt: '' },
    });
    renderDashboard();
    expect(await screen.findByText(/More saved simulations are starting\.$/)).toBeInTheDocument();
  });

  it('says to plug a tester in when nothing has arrived yet', async () => {
    fetchStats.mockReset().mockResolvedValue({
      ...stats,
      stack: { ...stats.stack, packetsReceived: 0, packetsSent: 0 },
    });
    renderDashboard();
    expect(await screen.findByTestId('now-quiet')).toHaveTextContent(
      'Nothing from a tester yet. Plug one into eth0 and run its test.',
    );
  });

  it.each([
    [{ present: true, up: true, link: true }, 'link up', null],
    [
      { present: true, up: true, link: false },
      'no link',
      'eth0 has no link. Check the cable from eth0 to the tester or switch port.',
    ],
    [
      { present: true, up: false, link: false },
      'down',
      'eth0 is down on this host. Bring it up, then check its cable.',
    ],
  ])('reports the interface link state %o and its fix', async (state, label, problem) => {
    fetchInterfaces.mockReset().mockResolvedValue({
      interfaces: [{ name: 'eth0', description: '', addresses: [], approved: [], ...state }],
    });
    renderDashboard();
    await waitFor(() => expect(screen.getByTestId('now-link')).toHaveTextContent(label));
    if (problem) expect(screen.getByTestId('now-problem')).toHaveTextContent(problem);
    else expect(screen.queryByTestId('now-problem')).not.toBeInTheDocument();
  });

  it('names the scenario the operator picked', async () => {
    fetchSimulationStatus.mockReset().mockResolvedValue({
      running: true,
      sessionId: 'default',
      deviceCount: 310,
      uptimeSeconds: 120,
      interface: 'en10',
      configName: 'hospital',
    });
    renderDashboard();
    expect(await screen.findByText('hospital: 310 simulated devices on en10')).toBeInTheDocument();
    expect(
      screen.getByText('A tester plugged into the port on en10 sees them.'),
    ).toBeInTheDocument();
  });

  it('stops the running scenario only after a one-sentence confirmation', async () => {
    stopSimulation.mockReset().mockResolvedValue({ status: 'stopped' });
    renderDashboard();
    (await screen.findByTestId('dashboard-stop-simulation')).click();
    expect(
      await screen.findByText(
        'The 5 simulated devices leave eth0, and a tester there stops seeing them. You can start again at any time.',
      ),
    ).toBeInTheDocument();
    expect(stopSimulation).not.toHaveBeenCalled();
    screen.getByRole('button', { name: 'Stop' }).click();
    await waitFor(() => expect(stopSimulation).toHaveBeenCalledWith('default'));
  });

  it('keeps a refused Stop beside the button, with the reason', async () => {
    stopSimulation
      .mockReset()
      .mockRejectedValue(
        new ApiError(
          'The session is busy.',
          409,
          'conflict',
          [],
          'REQ-STOP',
          'Wait, then stop it again.',
        ),
      );
    renderDashboard();
    (await screen.findByTestId('dashboard-stop-simulation')).click();
    (await screen.findByRole('button', { name: 'Stop' })).click();
    expect(await screen.findByTestId('dashboard-stop-error')).toHaveTextContent(
      'The session is busy.',
    );
  });

  it('shows an idle daemon as idle, with no dead counters', async () => {
    fetchSimulationStatus
      .mockReset()
      .mockResolvedValue({ running: false, deviceCount: 0, uptimeSeconds: 0 });
    const { container } = renderDashboard();
    await screen.findByText('No simulation is running');
    expect(container.querySelector('[data-state]')).toHaveAttribute('data-state', 'idle');
    expect(screen.queryByTestId('dashboard-now')).not.toBeInTheDocument();
    expect(screen.queryByText('Uptime')).not.toBeInTheDocument();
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

  it('opens the quick start while idle, with no dead shortcuts', async () => {
    fetchSimulationStatus
      .mockReset()
      .mockResolvedValue({ running: false, deviceCount: 0, uptimeSeconds: 0 });
    fetchHistory.mockReset().mockResolvedValue([]);
    renderDashboard();
    expect(await screen.findByTestId('start-panel')).toBeInTheDocument();
    expect(screen.queryByTestId('quick-actions')).not.toBeInTheDocument();
    expect(screen.queryByText('Recent Runs')).not.toBeInTheDocument();
    // Start lives in the quick start, not twice on the page.
    expect(screen.queryByTestId('dashboard-start-simulation')).not.toBeInTheDocument();
  });

  it('offers Stop and "View Simulation" instead of Start while a simulation runs', async () => {
    renderDashboard();
    const link = await screen.findByText('View Simulation');
    expect(link.closest('a')).toHaveAttribute('href', '/runtime');
    expect(screen.getByTestId('dashboard-stop-simulation')).toBeInTheDocument();
    // The map of what is running is one click away, beside Stop.
    expect(screen.getByTestId('dashboard-view-topology')).toHaveAttribute('href', '/topology');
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
    // Devices and Uptime are unmeasurable without a daemon, not zero.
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
