import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { LibraryNetwork, NetworkInterface } from '../../api/types';
import '../../i18n';
import { useUIStore } from '../../stores/ui-store';
import { renderWithResources } from '../../test/renderWithResources';
import { DEMO_SCENARIO, defaultInterface, defaultScenario, StartPanel } from './StartPanel';

const startSimulation = vi.fn();
const fetchSimulationAttachments = vi.fn(() =>
  Promise.resolve({ routed: true, attachments: ['cyberscope'] }),
);
const fetchUsableInterfaces = vi.fn();
const fetchInterfaces = vi.fn();
const fetchLibraryNetworks = vi.fn();
const refetch = vi.fn();

vi.mock('../../api/client', () => ({
  startSimulation: (payload: unknown) => startSimulation(payload),
  fetchUsableInterfaces: () => fetchUsableInterfaces(),
  fetchInterfaces: () => fetchInterfaces(),
  fetchAttachmentPolicies: () =>
    Promise.resolve({ policies: [{ interface: 'eth1', mode: 'direct' }] }),
  fetchSimulationAttachments: () => fetchSimulationAttachments(),
  preflightSimulation: () =>
    Promise.resolve({
      safe: true,
      diagnostics: [],
      topology: { binding: {}, networks: [] },
    }),
}));
const fileToText = vi.fn((file: File) => file.text());
vi.mock('../../utils/file', () => ({ fileToText: (file: File) => fileToText(file) }));

vi.mock('../../api/library-client', () => ({
  fetchLibraryNetworks: () => fetchLibraryNetworks(),
}));
vi.mock('../../hooks/useSimulationStatus', () => ({
  useSimulationStatus: () => ({ data: null, loading: false, error: null, refetch }),
}));
let startAllowed = true;
vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: !startAllowed }),
  useScope: () => ({ isAdmin: true }),
}));

function port(name: string, over: Partial<NetworkInterface> = {}): NetworkInterface {
  return {
    name,
    description: '',
    addresses: ['10.0.0.9'],
    approved: [],
    present: true,
    up: true,
    link: true,
    ...over,
  };
}

function network(name: string, over: Partial<LibraryNetwork> = {}): LibraryNetwork {
  return {
    name,
    deviceCount: 3,
    modifiedAt: '',
    sizeBytes: 0,
    source: 'example',
    valid: true,
    ...over,
  };
}

describe('defaultInterface', () => {
  it.each([
    [
      'the last used port, when the host still has it',
      [port('eth0'), port('eth1')],
      'eth1',
      'eth1',
    ],
    [
      'an approved port with a link over an unapproved one',
      [port('eth0'), port('eth1', { approved: [{ interface: 'eth1', mode: 'direct' }] })],
      '',
      'eth1',
    ],
    [
      'a connected port with a real address over loopback and a dead port',
      [port('lo0', { addresses: ['127.0.0.1'] }), port('eth0', { link: false }), port('eth1')],
      '',
      'eth1',
    ],
    ['the first port when none is connected', [port('eth0', { up: false })], 'gone0', 'eth0'],
    ['nothing on a host with no port', [], 'eth0', ''],
  ])('picks %s', (_, interfaces, lastUsed, want) => {
    expect(defaultInterface(interfaces, lastUsed)).toBe(want);
  });
});

describe('defaultScenario', () => {
  it.each([
    ['the last used scenario', [network(DEMO_SCENARIO), network('retail')], 'retail', 'retail'],
    [
      'the demo pack on a first run',
      [network('basic-network'), network(DEMO_SCENARIO)],
      '',
      DEMO_SCENARIO,
    ],
    ['the demo pack when the last one is gone', [network(DEMO_SCENARIO)], 'deleted', DEMO_SCENARIO],
    [
      'the first valid one when there is no demo',
      [network('broken', { valid: false }), network('mine')],
      '',
      'mine',
    ],
  ])('picks %s', (_, networks, lastUsed, want) => {
    expect(defaultScenario(networks, lastUsed)).toBe(want);
  });
});

describe('StartPanel', () => {
  beforeEach(() => {
    startSimulation.mockReset().mockResolvedValue({ running: true });
    refetch.mockReset();
    fetchUsableInterfaces.mockReset().mockResolvedValue({
      interfaces: [
        port('eth0', { link: false }),
        port('eth1', { approved: [{ interface: 'eth1', mode: 'direct' }] }),
      ],
    });
    fetchLibraryNetworks
      .mockReset()
      .mockResolvedValue([
        network('basic-network', { deviceCount: 2 }),
        network(DEMO_SCENARIO, { deviceCount: 310, description: 'Two-building medical center.' }),
      ]);
    useUIStore.setState({
      simulationSettings: { selectedInterface: '', configSource: 'userConfig', configName: '' },
    });
  });

  function renderStartPanel() {
    return renderWithResources(
      <MemoryRouter>
        <StartPanel variant="dashboard" />
      </MemoryRouter>,
    );
  }

  it('preselects a connected port and the hospital demo, and says what each is', async () => {
    renderStartPanel();
    await waitFor(() => expect(screen.getByTestId('runtime-interface')).toHaveValue('eth1'));
    expect(screen.getByTestId('start-panel-scenario')).toHaveValue(DEMO_SCENARIO);
    expect(screen.getByTestId('interface-eth0')).toHaveTextContent('eth0 (10.0.0.9) — no link');
    expect(
      screen.getByRole('option', { name: 'hospital: 310 devices (demo)' }),
    ).toBeInTheDocument();
    expect(screen.getByTestId('start-panel-scenario-help')).toHaveTextContent(
      'Two-building medical center.',
    );
  });

  it('starts with one click and remembers the picks for next time', async () => {
    const user = userEvent.setup();
    renderStartPanel();
    const start = await screen.findByTestId('wizard-preflight-start');
    await waitFor(() => expect(start).toBeEnabled());
    await user.click(start);

    await waitFor(() =>
      expect(startSimulation).toHaveBeenCalledWith(
        expect.objectContaining({ interface: 'eth1', scenarioName: DEMO_SCENARIO }),
      ),
    );
    expect(useUIStore.getState().simulationSettings).toMatchObject({
      selectedInterface: 'eth1',
      configName: DEMO_SCENARIO,
    });
    expect(refetch).toHaveBeenCalled();
  });

  it('shows the connection beside Start, without the one-name attachment', async () => {
    renderStartPanel();
    const options = await screen.findByTestId('quick-connection-options');
    await waitFor(() =>
      expect(within(options).getByTestId('wizard-attachment-mode')).toHaveDisplayValue(
        'Direct cable (untagged)',
      ),
    );
    expect(screen.queryByTestId('wizard-attachment-name')).not.toBeInTheDocument();
  });

  it('starts a local file in place of a scenario', async () => {
    const user = userEvent.setup();
    const onClearUpload = vi.fn();
    renderWithResources(
      <MemoryRouter>
        <StartPanel
          variant="page"
          upload={new File(['devices: []\n'], 'lab.yaml')}
          onClearUpload={onClearUpload}
        />
      </MemoryRouter>,
    );
    expect(await screen.findByTestId('start-panel-upload')).toHaveTextContent(
      'Local file: lab.yaml',
    );
    expect(screen.queryByTestId('start-panel-more')).not.toBeInTheDocument();
    const start = await screen.findByTestId('wizard-preflight-start');
    await waitFor(() => expect(start).toBeEnabled());
    await user.click(start);
    await waitFor(() =>
      expect(startSimulation).toHaveBeenCalledWith(
        expect.objectContaining({ interface: 'eth1', configData: 'devices: []\n' }),
      ),
    );
    await user.click(screen.getByRole('button', { name: 'Use a scenario instead' }));
    expect(onClearUpload).toHaveBeenCalled();
  });

  it('says what to do on a host with no network port', async () => {
    fetchUsableInterfaces.mockReset().mockResolvedValue({ interfaces: [] });
    renderStartPanel();
    expect(
      await screen.findByText(
        'No network port found on this host. Plug in an Ethernet adapter, then reload this page.',
      ),
    ).toBeInTheDocument();
  });

  it('says why a picked file could not be read', async () => {
    const unreadable = new File(['x'], 'lab.yaml');
    fileToText.mockRejectedValueOnce(new DOMException('NotReadableError'));
    renderWithResources(
      <MemoryRouter>
        <StartPanel variant="page" upload={unreadable} onClearUpload={vi.fn()} />
      </MemoryRouter>,
    );
    expect(await screen.findByTestId('start-panel-upload-error')).toHaveTextContent(
      'Could not read lab.yaml.',
    );
  });

  it('lists wired ports and Wi-Fi, and keeps loopback and tunnels behind Show all', async () => {
    const user = userEvent.setup();
    fetchUsableInterfaces.mockReset().mockResolvedValue({
      interfaces: [
        port('en10', { kind: 'wired' }),
        port('en0', { kind: 'wireless' }),
        port('lo0', { kind: 'loopback', addresses: ['127.0.0.1'] }),
      ],
    });
    fetchInterfaces.mockReset().mockResolvedValue({
      interfaces: [
        port('en10', { kind: 'wired' }),
        port('en0', { kind: 'wireless' }),
        port('lo0', { kind: 'loopback', addresses: ['127.0.0.1'] }),
        port('utun3', { kind: 'wired', addresses: ['fe80::1'] }),
      ],
    });
    renderStartPanel();
    await waitFor(() => expect(screen.getByTestId('runtime-interface')).toHaveValue('en10'));
    expect(screen.getByTestId('interface-en0')).toHaveTextContent('en0 · Wi-Fi');
    expect(screen.queryByTestId('interface-lo0')).not.toBeInTheDocument();
    expect(screen.queryByTestId('interface-utun3')).not.toBeInTheDocument();

    await user.click(screen.getByTestId('start-panel-show-all-interfaces'));
    expect(await screen.findByTestId('interface-utun3')).toBeInTheDocument();
    expect(screen.getByTestId('interface-lo0')).toBeInTheDocument();
  });

  it('says why the scenario list could not be read, and retries', async () => {
    const user = userEvent.setup();
    fetchLibraryNetworks
      .mockReset()
      .mockRejectedValueOnce(new Error('The library is unavailable.'));
    renderStartPanel();
    const failure = await screen.findByTestId('start-panel-scenarios-error');
    expect(failure).toHaveTextContent('The library is unavailable.');
    fetchLibraryNetworks.mockResolvedValue([network(DEMO_SCENARIO)]);
    await user.click(within(failure).getByRole('button', { name: 'Retry' }));
    await waitFor(() =>
      expect(screen.getByTestId('start-panel-scenario')).toHaveValue(DEMO_SCENARIO),
    );
  });

  it('shows a token that may not start the disabled Start, without the binding lookup', async () => {
    startAllowed = false;
    fetchSimulationAttachments.mockClear();
    try {
      renderStartPanel();
      await waitFor(() => expect(screen.getByTestId('runtime-interface')).toHaveValue('eth1'));
      expect(screen.getByTestId('wizard-preflight-start')).toBeInTheDocument();
      expect(screen.queryByTestId('wizard-preflight-check')).not.toBeInTheDocument();
      expect(fetchSimulationAttachments).not.toHaveBeenCalled();
    } finally {
      startAllowed = true;
    }
  });
});
