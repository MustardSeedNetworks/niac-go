import { readFileSync } from 'node:fs';
import { type APIRequestContext, expect, type Page, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

/**
 * The packet capture view as Wireshark's main window, end to end.
 *
 * The E2E daemon runs simulations in dry-run mode: there is no wire, so its
 * stack never emits a frame. The live stream is therefore fed the golden
 * capture that internal/api/sse/packet_stream_fixture_test.go writes with the
 * real Go dissector (and fails CI if it drifts). Everything else is the real
 * daemon: the simulation, the session, the pcapng export, and — in the PCAP
 * files case — the analyzer decoding the same frames from an uploaded file.
 */

interface StreamEvent {
  type: string;
  timestamp: string;
  data: { raw_data: string; size: number };
}

const events = JSON.parse(
  readFileSync(new URL('./fixtures/packet-stream.json', import.meta.url), 'utf8'),
) as StreamEvent[];

async function startSimulation(request: APIRequestContext, baseURL: string) {
  const { token } = (await (await request.get(`${baseURL}/api/v1/csrf-token`)).json()) as {
    token: string;
  };
  const start = await request.post(`${baseURL}/api/v1/simulation`, {
    headers: { 'X-Csrf-Token': token },
    data: {
      interface: 'e2e-dry-run0',
      configData: `devices:
  - name: sim-router-01
    type: router
    mac: "02:00:00:00:00:0a"
    ips: ["192.0.2.10"]
`,
    },
  });
  expect(start.ok(), await start.text()).toBe(true);
}

/** Hold the stream until `release` resolves, then send the golden capture once. */
async function feedGoldenStream(page: Page, release: Promise<void>) {
  let sent = false;
  await page.route('**/api/v1/stream/packets*', async (route) => {
    await release;
    const body = sent ? '' : events.map((e) => `data: ${JSON.stringify(e)}\n\n`).join('');
    sent = true;
    await route.fulfill({ contentType: 'text/event-stream', body });
  });
}

function cells(page: Page, number: number) {
  return page.getByTestId(`packet-row-${number}`).getByRole('cell');
}

test('says why the capture is empty when no simulation is running', async ({ page, request }) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    await page.goto(`${baseURL}/packets`);
    await expect(page.getByText('No simulation is running')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Go to Simulation' })).toBeVisible();
  });
});

test('live capture reads like Wireshark: list, details, bytes, filter, save', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    await startSimulation(request, baseURL);
    const release = Promise.withResolvers<void>();
    await feedGoldenStream(page, release.promise);
    await page.goto(`${baseURL}/packets`);

    // Running, nothing seen yet: the pane says so rather than sitting blank.
    await expect(page.getByText('Waiting for packets on e2e-dry-run0')).toBeVisible();
    release.resolve();

    const status = page.getByTestId('capture-status-counts');
    await expect(status).toHaveText('Packets: 12 · Displayed: 12 (100.0%)');
    await expect(cells(page, 5)).toHaveText([
      '5',
      '1.000',
      '192.0.2.1',
      '192.0.2.10',
      'SNMP',
      '83',
      'get-request 1.3.6.1.2.1.1.1.0',
    ]);
    await expect(cells(page, 7).nth(4)).toHaveText('LLDP');
    await expect(cells(page, 8).nth(4)).toHaveText('CDP');

    // Keyboard: Down and Up move the selection.
    await page.getByTestId('packet-row-4').click();
    await page.keyboard.press('ArrowDown');
    await expect(page.getByTestId('packet-row-5')).toHaveAttribute('aria-selected', 'true');

    // Wireshark's window shortcuts with the platform's primary modifier (⌘ on
    // macOS, where ⌃+arrows never reach a page), and "/" to the filter.
    await page.keyboard.press('ControlOrMeta+ArrowDown');
    await expect(page.getByTestId('packet-row-6')).toHaveAttribute('aria-selected', 'true');
    await page.keyboard.press('ControlOrMeta+ArrowUp');
    await expect(page.getByTestId('packet-row-5')).toHaveAttribute('aria-selected', 'true');
    await page.keyboard.press('/');
    await expect(page.getByTestId('display-filter-input')).toBeFocused();
    await page.getByTestId('packet-row-5').click();

    // Details tree → bytes: the selected field's bytes light up.
    const tree = page.getByTestId('packet-detail-tree');
    await tree.getByText('User Datagram Protocol, Src Port: 50000, Dst Port: 161').click();
    await page.keyboard.press('ArrowRight');
    await tree.getByText('Destination Port: 161').click();
    await expect(page.getByTestId('hex-byte-36')).toHaveAttribute('data-highlighted', 'true');
    await expect(page.getByTestId('hex-byte-37')).toHaveAttribute('data-highlighted', 'true');
    await expect(page.getByTestId('hex-byte-38')).toHaveAttribute('data-highlighted', 'false');
    await expect(page.getByTestId('capture-status-field')).toHaveText(
      'Destination port (udp.dstport), 2 bytes',
    );

    // Bytes → details: clicking a byte selects its field.
    await page.getByTestId('hex-byte-50').click();
    await expect(tree.getByRole('treeitem', { selected: true })).toHaveText('community: public');

    // Display filter: red with the reason when invalid, applied on Enter when valid.
    const filter = page.getByTestId('display-filter-input');
    await filter.fill('snmpp');
    await expect(page.getByTestId('display-filter-error')).toHaveText(
      '"snmpp" is neither a field nor a protocol name.',
    );
    await filter.fill('udp.port == 161 || lldp');
    await expect(page.getByTestId('display-filter-error')).toHaveCount(0);
    await filter.press('Enter');
    await expect(status).toHaveText('Packets: 12 · Displayed: 3 (25.0%)');

    // Right-click a field: Apply as Filter.
    await page.getByTestId('packet-row-7').click();
    await tree.getByText('Link Layer Discovery Protocol').click();
    await page.keyboard.press('Shift+ArrowRight');
    await tree.getByText('System Name: sim-switch-01').click({ button: 'right' });
    await page
      .getByRole('group', { name: 'Apply as Filter' })
      .getByRole('menuitem', { name: 'Selected', exact: true })
      .click();
    await expect(filter).toHaveValue('lldp.tlv.system.name == "sim-switch-01"');
    await expect(status).toHaveText('Packets: 12 · Displayed: 1 (8.3%)');

    // Save .pcapng: the daemon's own export, which Wireshark opens.
    const download = page.waitForEvent('download');
    await page.getByRole('button', { name: 'Save .pcapng' }).click();
    const saved = await download;
    expect(saved.suggestedFilename()).toMatch(/\.pcapng$/);
    const bytes = readFileSync(await saved.path());
    // Section Header Block type 0x0A0D0D0A, then its byte-order mark.
    expect(bytes.subarray(0, 4).toString('hex')).toBe('0a0d0d0a');
    expect(bytes.subarray(8, 12).toString('hex')).toBe('4d3c2b1a');
  });
});

test('at phone width the panes stack and the page does not scroll sideways', async ({
  page,
  request,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await withIsolatedDaemon(request, async (baseURL) => {
    await startSimulation(request, baseURL);
    await feedGoldenStream(page, Promise.resolve());
    await page.goto(`${baseURL}/packets`);
    await expect(page.getByTestId('capture-status-counts')).toContainText('Packets: 12');
    await page.getByTestId('packet-row-1').click();
    for (const name of ['Packet list', 'Packet details', 'Packet bytes']) {
      await expect(page.getByRole('region', { name })).toBeVisible();
    }
    const list = await page.getByRole('region', { name: 'Packet list' }).boundingBox();
    const details = await page.getByRole('region', { name: 'Packet details' }).boundingBox();
    expect(details?.y).toBeGreaterThan((list?.y ?? 0) + (list?.height ?? 0) - 1);
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBe(0);
  });
});

/** A classic libpcap file holding the golden frames, as a user would upload one. */
function goldenPcap(): Buffer {
  const header = Buffer.from('d4c3b2a1020004000000000000000000ffff000001000000', 'hex');
  const records = events.map((event) => {
    const frame = Buffer.from(event.data.raw_data, 'hex');
    const record = Buffer.alloc(16);
    const ms = Date.parse(event.timestamp);
    record.writeUInt32LE(Math.floor(ms / 1000), 0);
    record.writeUInt32LE((ms % 1000) * 1000, 4);
    record.writeUInt32LE(frame.length, 8);
    record.writeUInt32LE(event.data.size, 12);
    return Buffer.concat([record, frame]);
  });
  return Buffer.concat([header, ...records]);
}

test('a PCAP file opens in the same Wireshark layout, dissected by the daemon', async ({
  page,
}) => {
  await page.goto('/packets?view=files');
  const chooser = page.waitForEvent('filechooser');
  await page.getByRole('button', { name: 'Drop PCAP file here or click to select' }).click();
  await (await chooser).setFiles({
    name: 'golden.pcap',
    mimeType: 'application/vnd.tcpdump.pcap',
    buffer: goldenPcap(),
  });
  await page.getByRole('button', { name: 'Analyze PCAP' }).click();

  const status = page.getByTestId('capture-status-counts');
  await expect(status).toHaveText('Packets: 12 · Displayed: 12 (100.0%)');
  await expect(cells(page, 8).nth(6)).toHaveText(
    'Device ID: sim-router-01  Port ID: GigabitEthernet0/1',
  );

  await page.getByTestId('packet-row-8').click();
  const tree = page.getByTestId('packet-detail-tree');
  await tree.getByText('Cisco Discovery Protocol').click();
  await page.keyboard.press('Shift+ArrowRight');
  await tree.getByText('Device ID: sim-router-01', { exact: true }).last().click();
  await expect(page.getByTestId('hex-byte-30')).toHaveAttribute('data-highlighted', 'true');
  await expect(page.getByTestId('hex-byte-42')).toHaveAttribute('data-highlighted', 'true');
  await expect(page.getByTestId('hex-byte-43')).toHaveAttribute('data-highlighted', 'false');

  const filter = page.getByTestId('display-filter-input');
  await filter.fill('cdp || stp');
  await filter.press('Enter');
  await expect(status).toHaveText('Packets: 12 · Displayed: 2 (16.7%)');
});

/** A classic pcap of `frames` with the given link type (DLT). */
function pcapOf(dlt: number, frames: Buffer[]): Buffer {
  const header = Buffer.alloc(24);
  header.writeUInt32LE(0xa1b2c3d4, 0);
  header.writeUInt16LE(2, 4);
  header.writeUInt16LE(4, 6);
  header.writeUInt32LE(65535, 16);
  header.writeUInt32LE(dlt, 20);
  return Buffer.concat([
    header,
    ...frames.map((frame, i) => {
      const record = Buffer.alloc(16);
      record.writeUInt32LE(1796040000 + i, 0);
      record.writeUInt32LE(frame.length, 8);
      record.writeUInt32LE(frame.length, 12);
      return Buffer.concat([record, frame]);
    }),
  ]);
}

test('captures from loopback and Linux "any" are read by their link type', async ({ page }) => {
  // The golden ICMP echo request, without its Ethernet header.
  const icmp = Buffer.from(events[2]?.data.raw_data ?? '', 'hex').subarray(14);
  const family = Buffer.alloc(4);
  family.writeUInt32LE(2, 0); // AF_INET, host order, as macOS lo0 writes it
  const sll2 = Buffer.from('08000000000000020001040602000000000100 00'.replace(/ /g, ''), 'hex');
  for (const [name, dlt, frame, layer] of [
    ['lo0.pcap', 0, Buffer.concat([family, icmp]), 'Null/Loopback'],
    ['any.pcap', 276, Buffer.concat([sll2, icmp]), 'Linux cooked capture v2'],
  ] as const) {
    await page.goto('/packets?view=files');
    const chooser = page.waitForEvent('filechooser');
    await page.getByRole('button', { name: 'Drop PCAP file here or click to select' }).click();
    await (await chooser).setFiles({
      name,
      mimeType: 'application/vnd.tcpdump.pcap',
      buffer: pcapOf(dlt, [frame]),
    });
    await page.getByRole('button', { name: 'Analyze PCAP' }).click();
    await expect(cells(page, 1)).toHaveText([
      '1',
      '0.000000',
      '192.0.2.1',
      '192.0.2.10',
      'ICMP',
      String(frame.length),
      'Echo (ping) request  id=0x0001, seq=1/256, ttl=64',
    ]);
    await page.getByTestId('packet-row-1').click();
    await expect(
      page.getByTestId('packet-detail-tree').getByText(layer, { exact: true }),
    ).toBeVisible();
  }
});
