import { expect, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

/**
 * AP-4 slice 1. Several testers can share one scenario, each on its own pool
 * port (AP-2). The runtime page has to say who is plugged in and where, so an
 * operator can tell two cables into two ports from two MACs on one segment.
 *
 * The dry-run E2E daemon captures no wire, so it observes no client; the
 * clients read is stubbed with what a running pool session reports. Placement
 * itself is asserted on the wire by AP-2's wiretest.
 */

const running = {
  running: true,
  sessionId: 'hospital',
  interface: 'e2e-dry-run0',
  deviceCount: 12,
  uptimeSeconds: 42,
};

const seen = (mac: string, device: string, port: string) => ({
  mac,
  device,
  interface: port,
  firstSeen: '2026-09-26T08:00:00Z',
  lastSeen: new Date().toISOString(),
  expireAt: '2026-09-26T08:05:00Z',
  frames: 10,
});

const first = '00:c0:17:00:00:01';
const second = '00:c0:17:00:00:02';

test('lists each attached client at its own device and port and follows a move', async ({
  page,
}) => {
  let clients = [
    seen(first, 'MED-ACC-SW01', 'GigabitEthernet1/0/45'),
    seen(second, 'MED-ACC-SW01', 'GigabitEthernet1/0/46'),
  ];
  const clientReads: string[] = [];

  await page.route('**/api/v1/simulation', async (route) => {
    if (route.request().method() !== 'GET') {
      await route.fallback();
      return;
    }
    await route.fulfill({ json: { ...running, sessions: [running] } });
  });
  await page.route('**/api/v1/sessions/*/**', async (route) => {
    const url = new URL(route.request().url());
    const resource = url.pathname.split('/').pop();
    if (resource === 'clients') {
      clientReads.push(url.pathname);
      await route.fulfill({ json: clients });
      return;
    }
    await route.fulfill({ json: resource === 'topology' ? { nodes: [], edges: [] } : [] });
  });

  await page.goto('/runtime');
  const card = page.getByTestId('attached-clients');
  await expect(card).toBeVisible();

  const firstRow = card.getByRole('row').filter({ hasText: first });
  const secondRow = card.getByRole('row').filter({ hasText: second });
  await expect(firstRow.getByTestId('attached-client-device')).toHaveText('MED-ACC-SW01');
  await expect(firstRow.getByTestId('attached-client-port')).toHaveText('GigabitEthernet1/0/45');
  await expect(secondRow.getByTestId('attached-client-device')).toHaveText('MED-ACC-SW01');
  await expect(secondRow.getByTestId('attached-client-port')).toHaveText('GigabitEthernet1/0/46');
  expect(clientReads.every((path) => path === '/api/v1/sessions/hospital/clients')).toBe(true);

  // The session re-places one tester on another switch; the next poll must
  // show it there and leave the other where it was.
  clients = [
    seen(first, 'MED-ACC-SW02', 'GigabitEthernet1/0/45'),
    seen(second, 'MED-ACC-SW01', 'GigabitEthernet1/0/46'),
  ];
  await expect(firstRow.getByTestId('attached-client-device')).toHaveText('MED-ACC-SW02', {
    timeout: 15000,
  });
  await expect(firstRow.getByTestId('attached-client-port')).toHaveText('GigabitEthernet1/0/45');
  await expect(secondRow.getByTestId('attached-client-device')).toHaveText('MED-ACC-SW01');
  await expect(secondRow.getByTestId('attached-client-port')).toHaveText('GigabitEthernet1/0/46');
});

const pooled = {
  ...running,
  fabric: {
    topology: {
      binding: {
        attachment: 'cyberscope',
        interface: 'e2e-dry-run0',
        mode: 'direct',
        network: 'clinical',
        wireTagged: false,
      },
      networks: [],
      interfaces: [],
      routes: [],
      dhcpScopes: [],
      attachments: [
        {
          name: 'cyberscope',
          network: 'clinical',
          ports: [
            { device: 'MED-ACC-SW01', interface: 'GigabitEthernet1/0/45', network: 'clinical' },
            { device: 'MED-ACC-SW01', interface: 'GigabitEthernet1/0/46', network: 'clinical' },
            { device: 'MED-ACC-SW02', interface: 'GigabitEthernet1/0/45', network: 'clinical' },
          ],
        },
      ],
    },
    forwarded: 0,
    drops: 0,
    received: 0,
    transmitted: 0,
  },
};

test('re-pins one client to a free pool port and leaves the other where it was', async ({
  page,
}) => {
  let clients = [
    seen(first, 'MED-ACC-SW01', 'GigabitEthernet1/0/45'),
    seen(second, 'MED-ACC-SW01', 'GigabitEthernet1/0/46'),
  ];
  const pins: unknown[] = [];

  await page.route('**/api/v1/simulation', async (route) => {
    if (route.request().method() !== 'GET') {
      await route.fallback();
      return;
    }
    await route.fulfill({ json: { ...pooled, sessions: [pooled] } });
  });
  await page.route('**/api/v1/sessions/*/**', async (route) => {
    const url = new URL(route.request().url());
    const resource = url.pathname.split('/').pop();
    if (resource === 'pins' && route.request().method() === 'POST') {
      const pin = route.request().postDataJSON();
      pins.push({ path: url.pathname, pin });
      // The daemon moves the pinned client to its new port on the running
      // session, and every other client stays where it was.
      clients = [
        seen(first, pin.device, pin.interface),
        seen(second, 'MED-ACC-SW01', 'GigabitEthernet1/0/46'),
      ];
      await route.fulfill({ json: pin });
      return;
    }
    if (resource === 'clients') {
      await route.fulfill({ json: clients });
      return;
    }
    await route.fulfill({ json: resource === 'topology' ? { nodes: [], edges: [] } : [] });
  });

  await page.goto('/runtime');
  const move = page.getByTestId('attached-client-move');
  await expect(move).toBeVisible();

  // The free ports are the pool less the two the clients hold.
  const portPicker = move.getByTestId('attached-client-move-port');
  await expect(portPicker.getByRole('option')).toHaveText([
    'Choose a free port',
    'MED-ACC-SW02 GigabitEthernet1/0/45',
  ]);
  await move.getByTestId('attached-client-move-mac').selectOption(first);
  await portPicker.selectOption({ label: 'MED-ACC-SW02 GigabitEthernet1/0/45' });
  await move.getByTestId('attached-client-move-submit').click();

  await expect(move.getByRole('status')).toHaveText(
    `Pinned ${first} to MED-ACC-SW02 GigabitEthernet1/0/45.`,
  );
  expect(pins).toEqual([
    {
      path: '/api/v1/sessions/hospital/pins',
      pin: { mac: first, device: 'MED-ACC-SW02', interface: 'GigabitEthernet1/0/45' },
    },
  ]);

  const card = page.getByTestId('attached-clients');
  const firstRow = card.getByRole('row').filter({ hasText: first });
  const secondRow = card.getByRole('row').filter({ hasText: second });
  await expect(firstRow.getByTestId('attached-client-device')).toHaveText('MED-ACC-SW02');
  await expect(firstRow.getByTestId('attached-client-port')).toHaveText('GigabitEthernet1/0/45');
  await expect(secondRow.getByTestId('attached-client-device')).toHaveText('MED-ACC-SW01');
  await expect(secondRow.getByTestId('attached-client-port')).toHaveText('GigabitEthernet1/0/46');
});

/**
 * AP-4 and AP-6: the move works however the tester's NIC is bound, and it
 * moves the client on the running session. A restart would drop every other
 * client's port and lease, and one that lost the mode or the wire VLAN would
 * land the session on another binding.
 *
 * Everything but the clients read is the real dry-run daemon: the dry run
 * captures no wire, so it observes no client.
 */

const scenario = `networks:
  - name: med-data
    subnet: 10.51.210.0/24
    virtual_vlan: 210
attachments:
  - name: cyberscope
    at:
      - device: MED-ACC-SW01
        ports:
          - GigabitEthernet1/0/20
          - GigabitEthernet1/0/21
          - GigabitEthernet1/0/22
    pins:
      - mac: "00:c0:17:00:00:02"
        device: MED-ACC-SW01
        interface: GigabitEthernet1/0/22
devices:
  - name: MED-ACC-SW01
    type: switch
    mac: "02:00:00:00:00:01"
    interfaces:
      - name: Vlan210
        network: med-data
        address: 10.51.210.21/24
      - name: GigabitEthernet1/0/20
        vlans: [210]
      - name: GigabitEthernet1/0/21
        vlans: [210]
      - name: GigabitEthernet1/0/22
        vlans: [210]
`;

const seenOnSwitch = (mac: string, iface: string) => ({
  mac,
  device: 'MED-ACC-SW01',
  interface: iface,
  firstSeen: '2026-09-30T08:00:00Z',
  lastSeen: new Date().toISOString(),
  expireAt: '2099-01-01T00:00:00Z',
  frames: 10,
});

interface Pin {
  mac: string;
  device: string;
  interface: string;
}

interface Session {
  sessionId: string;
  running: boolean;
  startedAt?: string;
  attachmentMode?: string;
  physicalVlan?: number;
  fabric?: {
    topology?: {
      binding?: { mode?: string; wireTagged?: boolean };
      attachments?: { name: string; pins?: Pin[] }[];
    };
  };
}

const bindings = [
  { mode: 'direct', policy: 'e2e-dry-run0=direct', start: {}, vlan: undefined, tagged: false },
  {
    mode: 'access',
    policy: 'e2e-dry-run0=access:200',
    start: { accessVlan: 200 },
    vlan: 200,
    tagged: false,
  },
  {
    mode: 'trunk',
    policy: 'e2e-dry-run0=trunk:200,201',
    start: { accessVlan: 201 },
    vlan: 201,
    tagged: true,
  },
] as const;

for (const binding of bindings) {
  test(`re-pins a client on a ${binding.mode} binding and keeps the binding`, async ({
    page,
    request,
  }) => {
    await withIsolatedDaemon(
      request,
      async (baseURL) => {
        const session = async (): Promise<Session> => {
          const status = await request.get(`${baseURL}/api/v1/simulation`);
          expect(status.ok()).toBe(true);
          const [only] = ((await status.json()) as { sessions: Session[] }).sessions;
          return only;
        };
        const csrf = await request.get(`${baseURL}/api/v1/csrf-token`);
        const { token } = (await csrf.json()) as { token: string };
        const start = await request.post(`${baseURL}/api/v1/simulation`, {
          headers: { 'X-Csrf-Token': token },
          data: {
            // A trunk carries one session per tag, so it has to be named.
            sessionId: 'hospital',
            interface: 'e2e-dry-run0',
            attachment: 'cyberscope',
            attachmentMode: binding.mode,
            ...binding.start,
            configData: scenario,
          },
        });
        expect(start.ok(), await start.text()).toBe(true);
        const before = await session();
        expect(before.attachmentMode).toBe(binding.mode);
        expect(before.physicalVlan).toBe(binding.vlan);
        expect(before.fabric?.topology?.binding?.wireTagged ?? false).toBe(binding.tagged);

        await page.route('**/api/v1/sessions/*/clients', (route) =>
          route.fulfill({
            json: [
              seenOnSwitch(first, 'GigabitEthernet1/0/20'),
              seenOnSwitch(second, 'GigabitEthernet1/0/22'),
            ],
          }),
        );
        await page.goto(`${baseURL}/runtime`);
        const move = page.getByTestId('attached-client-move');
        const portPicker = move.getByTestId('attached-client-move-port');
        // The pool less the port each client holds.
        await expect(portPicker.getByRole('option')).toHaveText([
          'Choose a free port',
          'MED-ACC-SW01 GigabitEthernet1/0/21',
        ]);
        await move.getByTestId('attached-client-move-mac').selectOption(first);
        await portPicker.selectOption({ label: 'MED-ACC-SW01 GigabitEthernet1/0/21' });
        await move.getByTestId('attached-client-move-submit').click();
        await expect(move.getByRole('status')).toHaveText(
          `Pinned ${first} to MED-ACC-SW01 GigabitEthernet1/0/21.`,
        );

        const after = await session();
        expect(after.running).toBe(true);
        expect(after.startedAt).toBe(before.startedAt);
        expect(after.sessionId).toBe('hospital');
        expect(after.attachmentMode).toBe(binding.mode);
        expect(after.physicalVlan).toBe(binding.vlan);
        expect(after.fabric?.topology?.binding?.wireTagged ?? false).toBe(binding.tagged);
        const pins = after.fabric?.topology?.attachments?.find(
          (attachment) => attachment.name === 'cyberscope',
        )?.pins;
        expect(pins).toEqual([
          { mac: second, device: 'MED-ACC-SW01', interface: 'GigabitEthernet1/0/22' },
          { mac: first, device: 'MED-ACC-SW01', interface: 'GigabitEthernet1/0/21' },
        ]);
      },
      binding.policy,
    );
  });
}
