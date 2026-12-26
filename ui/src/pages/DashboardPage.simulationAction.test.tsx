/**
 * DashboardPage.simulationAction.test.tsx — which simulation action the
 * dashboard offers: View while one runs, the quick start while idle.
 */
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createMemoryRouter, RouterProvider } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { SimulationStatus } from '../api/types';
import { AppProvider } from '../contexts/AppContext';
import '../i18n';
import { DashboardPage } from './DashboardPage';

const fetchSimulationStatus = vi.fn<() => Promise<SimulationStatus>>();

vi.mock('../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
  useScope: () => ({ isAdmin: true }),
}));

vi.mock('../api/client', () => ({
  fetchSimulationStatus: () => fetchSimulationStatus(),
  fetchStats: () =>
    Promise.resolve({
      timestamp: '2026-09-10T07:37:13Z',
      interface: 'feth0',
      version: '0.0.0',
      deviceCount: 2,
      stack: {
        packetsSent: 0,
        packetsReceived: 0,
        packetsDropped: 0,
        packetsIfDropped: 0,
        arpRequests: 0,
        arpReplies: 0,
        icmpRequests: 0,
        icmpReplies: 0,
        dnsQueries: 0,
        dhcpRequests: 0,
        dhcpOffers: 0,
        dhcpAcks: 0,
        snmpQueries: 0,
        errors: 0,
      },
    }),
  fetchDevices: () => Promise.resolve([]),
  fetchHistory: () => Promise.resolve([]),
  fetchNeighbors: () => Promise.resolve([]),
  fetchVersion: () => Promise.resolve({ version: '0.0.0' }),
  fetchErrorTypes: () => Promise.resolve({ availableTypes: [], info: '' }),
  fetchInterfaces: () => Promise.resolve({ interfaces: [] }),
  stopSimulation: vi.fn(),
  fetchUsableInterfaces: () => Promise.resolve({ interfaces: [] }),
  fetchAttachmentPolicies: () => Promise.resolve({ policies: [] }),
  fetchSimulationAttachments: () => Promise.resolve({ routed: false, attachments: [] }),
}));
vi.mock('../api/library-client', () => ({
  fetchLibraryNetworks: () => Promise.resolve([]),
}));

function renderDashboard() {
  const router = createMemoryRouter(
    [
      {
        path: '/',
        element: (
          <AppProvider>
            <DashboardPage />
          </AppProvider>
        ),
      },
      { path: '/runtime', element: <p>runtime page</p> },
    ],
    { initialEntries: ['/'] },
  );
  render(<RouterProvider router={router} />);
  return router;
}

describe('Dashboard simulation action', () => {
  beforeEach(() => fetchSimulationStatus.mockReset());

  it('offers View, not Start, while a simulation runs', async () => {
    fetchSimulationStatus.mockResolvedValue({
      running: true,
      sessionId: 'default',
      interface: 'feth0',
      deviceCount: 2,
      uptimeSeconds: 120,
    });
    const router = renderDashboard();
    const view = await screen.findByTestId('dashboard-view-simulation');
    expect(screen.queryByTestId('dashboard-start-simulation')).not.toBeInTheDocument();
    await userEvent.click(view);
    expect(router.state.location.pathname).toBe('/runtime');
  });

  it('offers the quick start while idle', async () => {
    fetchSimulationStatus.mockResolvedValue({ running: false, deviceCount: 0, uptimeSeconds: 0 });
    renderDashboard();
    expect(await screen.findByTestId('start-panel')).toBeInTheDocument();
    expect(screen.queryByTestId('dashboard-view-simulation')).not.toBeInTheDocument();
  });
});
