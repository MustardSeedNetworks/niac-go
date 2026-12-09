import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../api/errors';
import '../../i18n';
import { renderWithToasts } from '../../test/renderWithToasts';
import { RunningSimulationCard } from './RunningSimulationCard';

const fetchConfig = vi.fn();

vi.mock('../../api/client', () => ({
  fetchConfig: () => fetchConfig(),
}));

const simStatus = {
  interface: 'eth0',
  configName: 'demo.yaml',
  deviceCount: 3,
  uptimeSeconds: 120,
};

describe('RunningSimulationCard', () => {
  beforeEach(() => {
    fetchConfig.mockReset();
  });

  it('shows a download failure inline beside the buttons, not as a toast', async () => {
    const user = userEvent.setup();
    fetchConfig.mockRejectedValue(
      new ApiError('No configuration is loaded.', 503, 'unavailable', [], 'REQ-DL'),
    );

    renderWithToasts(
      <MemoryRouter>
        <RunningSimulationCard
          simStatus={simStatus}
          stopping={false}
          onStop={vi.fn()}
          message={null}
        />
      </MemoryRouter>,
    );

    await user.click(screen.getByRole('button', { name: 'Download YAML' }));

    const shown = await screen.findByTestId('runtime-download-error');
    expect(shown).toHaveTextContent('No configuration is loaded.');
    expect(within(shown).getByTestId('action-error-request-id')).toHaveTextContent('REQ-DL');
  });

  it('does not show an error after a successful download', async () => {
    const user = userEvent.setup();
    fetchConfig.mockResolvedValue({ content: 'devices: []', filename: 'niac-config.yaml' });

    // jsdom doesn't implement createObjectURL/revokeObjectURL
    URL.createObjectURL = vi.fn(() => 'blob:mock');
    URL.revokeObjectURL = vi.fn();

    renderWithToasts(
      <MemoryRouter>
        <RunningSimulationCard
          simStatus={simStatus}
          stopping={false}
          onStop={vi.fn()}
          message={null}
        />
      </MemoryRouter>,
    );

    await user.click(screen.getByRole('button', { name: 'Download YAML' }));

    expect(fetchConfig).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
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
              drops: 3,
              dropReasons: { egress_rejected: 1, discovery_not_on_attachment: 2 },
              received: 20,
              transmitted: 10,
            },
          }}
          stopping={false}
          onStop={vi.fn()}
          message={null}
        />
      </MemoryRouter>,
    );

    expect(screen.getByText(/Attachment: tester/)).toBeInTheDocument();
    expect(screen.getByText(/Physical VLAN:.*200/)).toBeInTheDocument();
    expect(screen.getByText(/Forwarded: 12/)).toBeInTheDocument();
    expect(screen.getByText(/Drops: 3/)).toBeInTheDocument();
    // Largest first, each in words, so a climbing total says why it climbs.
    expect(screen.getByTestId('fabric-drop-reasons')).toHaveTextContent(
      "Drops by reason: discovery from devices off the tester's segment (expected) 2 · transmit failed on the host interface 1",
    );
    expect(screen.getByText(/servers.*10\.20\.0\.0\/24.*Virtual VLAN:.*20/)).toBeInTheDocument();
    expect(screen.getByText(/edge:.*10\.20\.0\.0\/24.*inside/)).toBeInTheDocument();
  });
});
