// This isolated component fixture represents an authenticated operator.
vi.mock('../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
}));

/**
 * PacketInspectorPage.test.tsx — the live capture as Wireshark's main window,
 * fed the golden stream the Go dissector wrote (e2e/fixtures/packet-stream.json).
 */
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '../api/errors';
import { renderWithResources as render } from '../test/renderWithResources';
import '../i18n'; // initialise i18next before the page renders (uses t('packets.inspector.*'))
import { goldenEvents } from '../test/capturePackets';
import { PacketInspectorPage } from './PacketInspectorPage';
import { MAX_PACKETS } from './packets/usePacketBuffer';

const fetchCaptureStatus = vi.fn();
const fetchSimulationStatus = vi.fn();
const fetchUsableInterfaces = vi.fn();
const startStandaloneCapture = vi.fn();
const stopStandaloneCapture = vi.fn();

vi.mock('../api/client', () => ({
  fetchCaptureStatus: () => fetchCaptureStatus(),
  fetchSimulationStatus: () => fetchSimulationStatus(),
  fetchUsableInterfaces: () => fetchUsableInterfaces(),
  startStandaloneCapture: (...args: unknown[]) => startStandaloneCapture(...args),
  stopStandaloneCapture: () => stopStandaloneCapture(),
}));

let capturedOnMessage: ((data: unknown) => void) | undefined;
let capturedStreamSessionId: string | undefined;

vi.mock('../hooks/useEventSource', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../hooks/useEventSource')>();
  return {
    ...actual,
    usePacketStream: (options: { onMessage?: (data: unknown) => void; sessionId?: string }) => {
      capturedOnMessage = options.onMessage;
      capturedStreamSessionId = options.sessionId;
      return { connected: true, reconnect: vi.fn() };
    },
  };
});

// The page reads the scenario this browser picked from AppContext. Mock the
// hook so this unit test doesn't need the whole AppProvider + its fan of
// client polls; these cases all run with no scenario selected, so the live
// stream comes from the standalone capture rather than a session.
let selectedSessionId: string | null = null;

vi.mock('../contexts/AppContext', () => ({
  useAppContext: () => ({
    sessionId: selectedSessionId,
    selectedSession: selectedSessionId
      ? { running: true, sessionId: selectedSessionId, interface: 'veth-hospital' }
      : null,
  }),
}));

/** Push SSE events through the stream and let the buffer's frame flush run. */
async function deliver(events: unknown[]) {
  act(() => {
    for (const event of events) capturedOnMessage?.(event);
  });
  // The buffer applies a burst on the next animation frame; wait for it.
  await new Promise<void>((done) => requestAnimationFrame(() => done()));
  await waitFor(() => undefined);
}

async function readBlobAsJson(blob: Blob): Promise<unknown> {
  const text = await blob.text();
  return JSON.parse(text);
}

describe('PacketInspectorPage — live capture', () => {
  beforeEach(() => {
    fetchCaptureStatus.mockReset().mockResolvedValue({ running: true, interface: 'eth0' });
    fetchSimulationStatus.mockReset().mockResolvedValue({ running: false });
    fetchUsableInterfaces.mockReset().mockResolvedValue({ interfaces: [] });
    startStandaloneCapture.mockReset();
    stopStandaloneCapture.mockReset();
    capturedOnMessage = undefined;
    capturedStreamSessionId = undefined;
    selectedSessionId = null;
  });

  async function renderWithGolden() {
    render(
      <MemoryRouter>
        <PacketInspectorPage />
      </MemoryRouter>,
    );
    await waitFor(() => expect(capturedOnMessage).toBeTypeOf('function'));
    await deliver(goldenEvents());
  }

  const counts = () => screen.getByTestId('capture-status-counts');

  it('lists the stream in Wireshark columns, numbered from 1', async () => {
    await renderWithGolden();
    const snmp = screen.getByTestId('packet-row-5');
    expect(
      within(snmp)
        .getAllByRole('cell')
        .map((cell) => cell.textContent),
    ).toEqual([
      '5',
      '1.000',
      '192.0.2.1',
      '192.0.2.10',
      'SNMP',
      '83',
      'get-request 1.3.6.1.2.1.1.1.0',
    ]);
    // A frame with no network layer is addressed by MAC, as in Wireshark.
    expect(within(screen.getByTestId('packet-row-7')).getAllByRole('cell')[2]).toHaveTextContent(
      '02:00:00:00:00:02',
    );
    expect(counts()).toHaveTextContent('Packets: 12 · Displayed: 12 (100.0%)');
  });

  it('holds packets while paused and shows them on resume', async () => {
    render(
      <MemoryRouter>
        <PacketInspectorPage />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Pause' }));
    await deliver(goldenEvents().slice(0, 5));
    expect(screen.getByTestId('packet-buffer-pending')).toHaveTextContent('Paused · 5 new');
    expect(screen.getByText('Paused')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Resume' }));
    expect(counts()).toHaveTextContent('Packets: 5 · Displayed: 5');
    expect(screen.queryByTestId('packet-buffer-pending')).not.toBeInTheDocument();
  });

  it('discloses evictions past the buffer limit and clears them', async () => {
    render(
      <MemoryRouter>
        <PacketInspectorPage />
      </MemoryRouter>,
    );
    await waitFor(() => expect(capturedOnMessage).toBeTypeOf('function'));
    const [arp] = goldenEvents();
    await deliver(Array.from({ length: MAX_PACKETS + 3 }, () => arp));
    expect(screen.getByTestId('packet-buffer-evictions')).toHaveTextContent(
      `Dropped: 3 (keeps the newest ${MAX_PACKETS})`,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }));
    expect(screen.queryByTestId('packet-buffer-evictions')).not.toBeInTheDocument();
    expect(screen.getByText(/Waiting for packets on eth0/)).toBeInTheDocument();
  });

  it('applies a display filter on Enter and exports only what it shows', async () => {
    await renderWithGolden();
    const input = screen.getByTestId('display-filter-input');
    fireEvent.change(input, { target: { value: 'udp.port == 161' } });
    // Typing alone changes nothing, as in Wireshark; Enter applies.
    expect(counts()).toHaveTextContent('Displayed: 12');
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(counts()).toHaveTextContent('Packets: 12 · Displayed: 2 (16.7%)');

    let exported: Blob | undefined;
    const create = vi.spyOn(URL, 'createObjectURL').mockImplementation((blob) => {
      exported = blob as Blob;
      return 'blob:mock';
    });
    const revoke = vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => undefined);
    fireEvent.click(screen.getByRole('button', { name: 'Export dissections' }));
    const packets = (await readBlobAsJson(exported as Blob)) as Array<{ number: number }>;
    expect(packets.map((p) => p.number)).toEqual([5, 6]);
    create.mockRestore();
    revoke.mockRestore();
  });

  it('refuses an invalid filter and says why', async () => {
    await renderWithGolden();
    const input = screen.getByTestId('display-filter-input');
    fireEvent.change(input, { target: { value: 'snmpp' } });
    expect(
      screen.getByTestId('display-filter-bar').querySelector('[data-filter-state]'),
    ).toHaveAttribute('data-filter-state', 'invalid');
    expect(screen.getByTestId('display-filter-error')).toHaveTextContent(
      '"snmpp" is neither a field nor a protocol name.',
    );
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(counts()).toHaveTextContent('Displayed: 12');
  });

  it('moves the selection with the arrow keys and links tree and bytes', async () => {
    await renderWithGolden();
    fireEvent.click(screen.getByTestId('packet-row-4'));
    fireEvent.keyDown(screen.getByTestId('packet-row-4'), { key: 'ArrowDown' });
    expect(screen.getByTestId('packet-row-5')).toHaveAttribute('aria-selected', 'true');

    const tree = screen.getByTestId('packet-detail-tree');
    fireEvent.click(
      within(tree).getByText('User Datagram Protocol, Src Port: 50000, Dst Port: 161'),
    );
    fireEvent.keyDown(within(tree).getByRole('treeitem', { selected: true }), {
      key: 'ArrowRight',
    });
    fireEvent.click(within(tree).getByText('Destination Port: 161'));
    expect(screen.getByTestId('hex-byte-36')).toHaveAttribute('data-highlighted', 'true');
    expect(screen.getByTestId('hex-byte-37')).toHaveAttribute('data-highlighted', 'true');
    expect(screen.getByTestId('hex-byte-35')).toHaveAttribute('data-highlighted', 'false');
    expect(screen.getByTestId('capture-status-field')).toHaveTextContent(
      'Destination port (udp.dstport), 2 bytes',
    );

    // Clicking a byte selects the field it belongs to, opening its layer.
    fireEvent.click(screen.getByTestId('hex-byte-50'));
    expect(within(tree).getByRole('treeitem', { selected: true })).toHaveTextContent(
      'community: public',
    );
  });

  it('applies a tree field as a filter from its context menu', async () => {
    await renderWithGolden();
    fireEvent.click(screen.getByTestId('packet-row-7'));
    const tree = screen.getByTestId('packet-detail-tree');
    fireEvent.click(within(tree).getByText('Link Layer Discovery Protocol'));
    fireEvent.keyDown(within(tree).getByRole('treeitem', { selected: true }), {
      key: 'ArrowRight',
    });
    fireEvent.click(within(tree).getByText('System Name = sim-switch-01'));
    fireEvent.keyDown(within(tree).getByRole('treeitem', { selected: true }), {
      key: 'ArrowRight',
    });
    fireEvent.contextMenu(within(tree).getByText('System Name: sim-switch-01'));
    const menu = screen.getByRole('menu');
    fireEvent.click(
      within(within(menu).getByRole('group', { name: 'Apply as Filter' })).getByRole('menuitem', {
        name: 'Selected',
      }),
    );
    expect(screen.getByTestId('display-filter-input')).toHaveValue(
      'lldp.tlv.system.name == "sim-switch-01"',
    );
    expect(counts()).toHaveTextContent('Displayed: 1');
  });

  it('shows the fabric decision as a packet comment', async () => {
    render(
      <MemoryRouter>
        <PacketInspectorPage />
      </MemoryRouter>,
    );
    await waitFor(() => expect(capturedOnMessage).toBeTypeOf('function'));
    const [, , icmp] = goldenEvents();
    await deliver([
      {
        ...icmp,
        data: {
          ...icmp?.data,
          ingress_network: 'access',
          physical_vlan: 200,
          route_decision: 'forwarded',
          hop: 'edge:inside',
          egress_network: 'servers',
        },
      },
    ]);
    fireEvent.click(screen.getByTestId('packet-row-1'));
    const tree = screen.getByTestId('packet-detail-tree');
    fireEvent.click(within(tree).getByText('Packet comments'));
    fireEvent.keyDown(within(tree).getByRole('treeitem', { selected: true }), {
      key: 'ArrowRight',
    });
    expect(
      within(tree).getByText(
        'ingress=access physical_vlan=200 route=forwarded hop=edge:inside egress=servers',
      ),
    ).toBeInTheDocument();
  });

  it('opens offline PCAP analysis when no live stream is active', async () => {
    fetchCaptureStatus.mockResolvedValue({ running: false });

    render(
      <MemoryRouter>
        <PacketInspectorPage />
      </MemoryRouter>,
    );

    await userEvent.click(await screen.findByRole('tab', { name: 'PCAP files' }));

    expect(screen.getByText('Drag & drop PCAP file')).toBeInTheDocument();
  });

  it('opens a bookmarked offline PCAP view directly', async () => {
    fetchCaptureStatus.mockResolvedValue({ running: false });

    render(
      <MemoryRouter initialEntries={['/packets?view=files']}>
        <PacketInspectorPage />
      </MemoryRouter>,
    );

    expect(await screen.findByText('Drag & drop PCAP file')).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'PCAP files' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
  });
});

/**
 * The daemon runs several scenarios at once and the packet stream is scoped to
 * one of them. Before U3 the page streamed whichever session the daemon
 * reported at the top level, so switching scenario in the shell left the
 * operator watching another scenario's packets under the new scenario's name.
 */
describe('PacketInspectorPage — scenario scoping', () => {
  beforeEach(() => {
    fetchCaptureStatus.mockReset().mockResolvedValue({ running: false });
    fetchSimulationStatus.mockReset().mockResolvedValue({ running: false });
    fetchUsableInterfaces.mockReset().mockResolvedValue({ interfaces: [] });
    capturedStreamSessionId = undefined;
    selectedSessionId = 'hospital';
  });

  it('streams the scenario this browser selected, with its interface', async () => {
    render(
      <MemoryRouter>
        <PacketInspectorPage />
      </MemoryRouter>,
    );

    await waitFor(() => expect(capturedStreamSessionId).toBe('hospital'));
    expect(await screen.findByTestId('capture-interface')).toHaveTextContent(
      'Live on veth-hospital',
    );
  });
});

describe('PacketInspectorPage — stop capture confirmation', () => {
  beforeEach(() => {
    fetchCaptureStatus.mockReset().mockResolvedValue({ running: true, interface: 'eth0' });
    fetchSimulationStatus.mockReset().mockResolvedValue({ running: false });
    fetchUsableInterfaces.mockReset().mockResolvedValue({ interfaces: [] });
    startStandaloneCapture.mockReset();
    stopStandaloneCapture.mockReset().mockResolvedValue(undefined);
    selectedSessionId = null;
  });

  it('asks before stopping and does nothing if the operator backs out', async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter>
        <PacketInspectorPage />
      </MemoryRouter>,
    );

    await user.click(await screen.findByRole('button', { name: 'Stop capture' }));

    // Stopping discards the live wire; it must not fire on the first click.
    expect(stopStandaloneCapture).not.toHaveBeenCalled();
    const dialog = await screen.findByRole('dialog', { name: 'Stop the capture?' });

    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));

    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(stopStandaloneCapture).not.toHaveBeenCalled();
  });

  it('stops the capture once the operator confirms', async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter>
        <PacketInspectorPage />
      </MemoryRouter>,
    );

    await user.click(await screen.findByRole('button', { name: 'Stop capture' }));
    const dialog = await screen.findByRole('dialog', { name: 'Stop the capture?' });
    await user.click(within(dialog).getByRole('button', { name: 'Stop capture' }));

    await waitFor(() => expect(stopStandaloneCapture).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });
  it('shows why the daemon refused to stop the capture, beside it, with its request ID', async () => {
    const user = userEvent.setup();
    stopStandaloneCapture.mockRejectedValue(
      new ApiError(
        'The capture is already closing.',
        409,
        'conflict',
        [],
        'REQ-CAP',
        'Wait a moment and look at the interface again.',
      ),
    );
    render(
      <MemoryRouter>
        <PacketInspectorPage />
      </MemoryRouter>,
    );

    await user.click(await screen.findByRole('button', { name: 'Stop capture' }));
    const dialog = await screen.findByRole('dialog', { name: 'Stop the capture?' });
    await user.click(within(dialog).getByRole('button', { name: 'Stop capture' }));

    const shown = await screen.findByTestId('capture-stop-error');
    expect(shown).toHaveTextContent('The capture is already closing.');
    expect(within(shown).getByTestId('action-error-hint')).toHaveTextContent(
      'look at the interface',
    );
    expect(within(shown).getByTestId('action-error-request-id')).toHaveTextContent('REQ-CAP');
  });
});

describe('PacketInspectorPage — start capture', () => {
  beforeEach(() => {
    fetchCaptureStatus.mockReset().mockResolvedValue({ running: false });
    fetchSimulationStatus.mockReset().mockResolvedValue({ running: false });
    fetchUsableInterfaces
      .mockReset()
      .mockResolvedValue({ interfaces: [{ name: 'en9', addresses: [] }] });
    startStandaloneCapture.mockReset();
    selectedSessionId = null;
  });

  it('keeps the refusal beside Start until the filter changes, then offers Retry', async () => {
    const user = userEvent.setup();
    startStandaloneCapture.mockRejectedValue(
      new ApiError(
        'Permission denied opening en9.',
        403,
        'permission_denied',
        [{ field: 'interface', issue: 'needs packet-capture rights' }],
        'REQ-START',
        'Run `sudo niac setcap`, then start again.',
      ),
    );
    render(
      <MemoryRouter>
        <PacketInspectorPage />
      </MemoryRouter>,
    );

    await user.click(await screen.findByRole('button', { name: 'Start capture' }));

    const shown = await screen.findByTestId('capture-start-error');
    expect(shown).toHaveTextContent('Permission denied opening en9.');
    expect(within(shown).getByTestId('action-error-details')).toHaveTextContent(
      'interface needs packet-capture rights',
    );
    expect(within(shown).getByTestId('action-error-hint')).toHaveTextContent('sudo niac setcap');
    expect(within(shown).getByTestId('action-error-request-id')).toHaveTextContent('REQ-START');

    startStandaloneCapture.mockResolvedValue(undefined);
    await user.click(within(shown).getByTestId('action-error-retry'));
    await waitFor(() => expect(startStandaloneCapture).toHaveBeenCalledTimes(2));
    expect(screen.queryByTestId('capture-start-error')).not.toBeInTheDocument();
  });

  it('removes the refusal as soon as the operator edits the filter', async () => {
    const user = userEvent.setup();
    startStandaloneCapture.mockRejectedValue(new ApiError('refused', 403, 'permission_denied'));
    render(
      <MemoryRouter>
        <PacketInspectorPage />
      </MemoryRouter>,
    );

    await user.click(await screen.findByRole('button', { name: 'Start capture' }));
    await screen.findByTestId('capture-start-error');
    await user.type(screen.getByPlaceholderText(/port 80/i), 'tcp');

    expect(screen.queryByTestId('capture-start-error')).not.toBeInTheDocument();
  });
});
