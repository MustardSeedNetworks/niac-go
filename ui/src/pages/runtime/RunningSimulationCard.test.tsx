import { screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import '../../i18n';
import { renderWithToasts } from '../../test/renderWithToasts';
import { RunningSimulationCard } from './RunningSimulationCard';

const fetchConfig = vi.fn();

vi.mock('../../api/client', () => ({
  fetchConfig: () => fetchConfig(),
}));

// The card's "what's happening now" block reads the shared stats and
// interface polls; with nothing polled it shows dashes.
vi.mock('../../contexts/AppContext', () => ({
  useAppState: () => ({ data: null, loading: false, error: null, refetch: vi.fn() }),
}));

const simStatus = {
  interface: 'eth0',
  configName: 'hospital',
  deviceCount: 3,
  uptimeSeconds: 120,
};

describe('RunningSimulationCard', () => {
  beforeEach(() => {
    fetchConfig.mockReset();
  });

  it('shows the physical attachment, virtual networks, routes, and counters', () => {
    renderWithToasts(
      <MemoryRouter>
        <RunningSimulationCard
          simStatus={{
            ...simStatus,
            fabric: {
              topology: {
                binding: {
                  attachment: 'tester',
                  interface: 'eth0',
                  mode: 'access',
                  physicalVlan: 200,
                  network: 'access',
                  wireTagged: false,
                },
                networks: [{ name: 'servers', prefix: '10.20.0.0/24', virtualVlan: 20 }],
                interfaces: [],
                routes: [
                  {
                    device: 'edge',
                    destination: '10.20.0.0/24',
                    via: 'inside',
                    connected: true,
                  },
                ],
                dhcpScopes: [],
                attachments: [],
              },
              forwarded: 12,
              drops: 4,
              dropReasons: {
                egress_rejected: 1,
                discovery_not_on_attachment: 2,
                host_interface_lease: 1,
              },
              received: 20,
              transmitted: 10,
            },
          }}
          message={null}
        />
      </MemoryRouter>,
    );

    // The detail starts folded: hundreds of routes are not what an operator
    // came to read.
    const details = screen.getByTestId('running-fabric-details');
    expect(details).not.toHaveAttribute('open');
    expect(
      within(details).getByText('Networks and routes (1 networks, 1 routes)'),
    ).toBeInTheDocument();

    expect(screen.getByText(/Attachment: tester/)).toBeInTheDocument();
    expect(screen.getByText(/Physical VLAN:.*200/)).toBeInTheDocument();
    expect(screen.getByText(/Forwarded: 12/)).toBeInTheDocument();
    expect(screen.getByTestId('fabric-drops')).toHaveTextContent('Dropped (other segments): 4');
    // Largest first, each in words, so a climbing total says why it climbs.
    expect(screen.getByTestId('fabric-drop-reasons')).toHaveTextContent(
      "Drops by reason: discovery from devices off the tester's segment (expected) 2 · transmit failed on the host interface 1 · DHCP request from the NIAC host's own interface (not leased) 1",
    );
    expect(screen.getByText(/servers.*10\.20\.0\.0\/24.*Virtual VLAN:.*20/)).toBeInTheDocument();
    expect(screen.getByText(/edge:.*10\.20\.0\.0\/24.*inside/)).toBeInTheDocument();
  });

  // The daemon reports the host taking a simulated SLAAC address while the
  // session still runs; the card is where an operator who just pressed Start
  // looks (niac-go#3372).
  it("shows the host's interference with the running session and its fix", () => {
    renderWithToasts(
      <MemoryRouter>
        <RunningSimulationCard
          simStatus={{
            ...simStatus,
            warnings: [
              {
                code: 'host_ipv6_autoconf',
                field: 'interface',
                message: "The host's own interface eth0 took the simulated address fd00:51:c8::9.",
                hint: 'sudo sysctl -w net.ipv6.conf.eth0.accept_ra=0',
              },
            ],
          }}
          stopping={false}
          onStop={vi.fn()}
          message={null}
        />
      </MemoryRouter>,
    );

    const warnings = screen.getByTestId('running-host-warnings');
    expect(warnings).toHaveTextContent('took the simulated address fd00:51:c8::9');
    expect(within(warnings).getByTestId('host-warning-hint')).toHaveTextContent(
      'What to do: sudo sysctl -w net.ipv6.conf.eth0.accept_ra=0',
    );
  });
});
