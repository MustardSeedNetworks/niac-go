import { type APIRequestContext, expect, type Page, test } from '@playwright/test';
import { parse } from 'yaml';
import type { ScenarioDraft } from '../src/api/library-client';
import { withIsolatedDaemon } from './isolated-daemon';

const config = `devices:
  - name: dhcp-server
    type: server
    mac: "02:00:00:00:dd:01"
    ips: [192.0.2.1]
    dhcp:
      pool_start: 192.0.2.100
      pool_end: 192.0.2.110
  - name: peer
    type: workstation
    mac: "02:00:00:00:dd:02"
    ips: [192.0.2.20]
`;

// A draft is keyed by the name of the file the wizard uploaded, and creating
// one that already exists is a 409. Two things made that reachable: these
// tests run in parallel against one daemon and every one of them uploaded
// `address-conflict.yaml`, and the wizard's own cleanup is deliberately
// fire-and-forget (`discardDraft` logs and swallows), so a reupload can beat
// the delete of the draft it is replacing. Either way `openDraft` failed on
// its own ok() assertion -- the flake that ejected merge-queue run 34537475562.
//
// A fresh name per call removes both: no create can collide with another
// test, with a repeat of itself, or with a delete still in flight. The reopen
// case asserts that content round-trips, not that the draft keeps its
// identity, so a new name there changes nothing it checks.
// The counter is per worker process, so the worker index has to be in the
// name too: two workers running repeats of one test would otherwise both
// start at 1 and collide again.
let draftSequence = 0;

function draftName(): string {
  draftSequence += 1;
  const info = test.info();
  const slug = info.title.replace(/[^a-z0-9]+/gi, '-').toLowerCase();
  return `address-conflict-${slug}-w${info.workerIndex}-${draftSequence}.yaml`;
}

async function openDraft(page: Page, content: string): Promise<ScenarioDraft> {
  await page.getByTestId('wizard-interface-select').selectOption({ index: 1 });
  // #2195 put the library behind a tab; the upload control lives inside it and
  // the 'start' tab is the default, so it has to be opened before uploading.
  await page.getByTestId('wizard-source-tab-library').click();
  await page.getByLabel('Upload local file').setInputFiles({
    name: draftName(),
    mimeType: 'application/yaml',
    buffer: Buffer.from(content),
  });
  const created = page.waitForResponse(
    (response) =>
      response.url().endsWith('/library/drafts') && response.request().method() === 'POST',
  );
  await page.getByTestId('wizard-next-button').click();
  const response = await created;
  expect(response.ok(), await response.text()).toBe(true);
  const draft: ScenarioDraft = await response.json();
  await page.getByTestId('wizard-view-behaviors').click();
  return draft;
}

/** Starts `configData` on an isolated daemon's dry-run interface. */
async function startOnDaemon(request: APIRequestContext, baseURL: string, configData: string) {
  const csrf = await request.get(`${baseURL}/api/v1/csrf-token`);
  expect(csrf.ok()).toBe(true);
  const { token } = (await csrf.json()) as { token: string };
  const start = await request.post(`${baseURL}/api/v1/simulation`, {
    headers: { 'X-Csrf-Token': token },
    data: { interface: 'e2e-dry-run0', configData },
  });
  expect(start.ok(), await start.text()).toBe(true);
}

test('saves an imported interface conflict without changing its address or ownership', async ({
  page,
}) => {
  const content = `${config.replace('ips: [192.0.2.1]', 'ips: [192.0.2.1]\n    interfaces: [{name: Management}]')}
behavior_timelines:
  - name: Conflict
    repeat_count: 1
    phases:
      - name: ARP
        duration_ms: 1000
        reset: true
        faults:
          - device: dhcp-server
            interface: Management
            type: duplicate_ip
            address: 192.0.2.20
`;
  await page.goto('/new-simulation');
  await openDraft(page, content);
  await expect(page.getByLabel('Conflict IPv4 address')).toHaveValue('192.0.2.20');
  await expect(page.getByLabel('Fault', { exact: true })).toHaveValue('duplicate_ip');
  await page.getByLabel('Timeline name').fill('Another name');
  const savedResponse = page.waitForResponse(
    (response) => response.url().endsWith('/behaviors') && response.request().method() === 'PUT',
  );
  await page.getByTestId('save-behaviors').click();
  const response = await savedResponse;
  expect(response.ok(), await response.text()).toBe(true);
  const saved: ScenarioDraft = await response.json();
  expect(parse(saved.content)).toEqual(
    parse(content.replace('- name: Conflict', '- name: Another name')),
  );
});

test('saves an explicit zero mask without changing canonical addressing', async ({ page }) => {
  const content = `${config.replace('ips: [192.0.2.1]', 'interfaces: [{name: eth0, address: 192.0.2.1/24}]')}
behavior_timelines:
  - name: Mask
    repeat_count: 1
    phases:
      - name: Fault
        duration_ms: 1000
        reset: true
        faults:
          - device: dhcp-server
            interface: eth0
            type: bad_mask
            prefix_bits: 0
`;
  await page.goto('/new-simulation');
  await openDraft(page, content);
  const mask = page.getByLabel('IPv4 prefix length (0–32)');
  await expect(mask).toHaveValue('0');
  await mask.fill('');
  await expect(page.getByTestId('save-behaviors')).toBeDisabled();
  await mask.fill('0');
  await page.getByLabel('Timeline name').fill('Another name');
  const savedResponse = page.waitForResponse(
    (response) => response.url().endsWith('/behaviors') && response.request().method() === 'PUT',
  );
  await page.getByTestId('save-behaviors').click();
  const response = await savedResponse;
  expect(response.ok(), await response.text()).toBe(true);
  const saved: ScenarioDraft = await response.json();
  expect(parse(saved.content)).toEqual(
    parse(content.replace('- name: Mask', '- name: Another name')),
  );
});

test('saves and reopens an address fault without changing device inventory', async ({
  page,
  request,
}) => {
  await page.goto('/new-simulation');
  const original = await openDraft(page, config);
  await page.getByTestId('add-timeline').click();
  await page.getByTestId('add-device-fault').click();
  await page.getByLabel('Fault', { exact: true }).selectOption('duplicate_dhcp_offer');
  await expect(page.getByTestId('save-behaviors')).toBeDisabled();
  await page.getByLabel('Conflict IPv4 address').fill('192.0.2.20');
  const savedResponse = page.waitForResponse(
    (response) => response.url().endsWith('/behaviors') && response.request().method() === 'PUT',
  );
  await page.getByTestId('save-behaviors').click();
  const response = await savedResponse;
  expect(response.ok(), await response.text()).toBe(true);
  const saved: ScenarioDraft = await response.json();
  const before: Record<string, unknown> = parse(original.content);
  expect(parse(saved.content)).toEqual({
    ...before,
    behavior_timelines: [
      {
        name: 'Business day',
        repeat_count: 1,
        phases: [
          {
            name: 'Busy period',
            duration_ms: 30000,
            reset: true,
            faults: [
              { device: 'dhcp-server', type: 'duplicate_dhcp_offer', address: '192.0.2.20' },
            ],
          },
        ],
      },
    ],
  });
  const persistedResponse = await request.get(
    `/api/v1/library/drafts/${encodeURIComponent(saved.name)}`,
  );
  expect(persistedResponse.ok()).toBe(true);
  const persisted: ScenarioDraft = await persistedResponse.json();
  expect(persisted.content).toBe(saved.content);
  expect(persisted.revision).toBe(saved.revision);
  expect(saved.revision).not.toBe(original.revision);
  await page.reload();
  const reopened = await openDraft(page, persisted.content);
  expect(parse(reopened.content)).toEqual(parse(saved.content));
  await expect(page.getByLabel('Conflict IPv4 address')).toHaveValue('192.0.2.20');
  await expect(page.getByLabel('Fault', { exact: true })).toHaveValue('duplicate_dhcp_offer');
});

test('applies an address fault and clears only that fault through the real daemon', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    await startOnDaemon(request, baseURL, config);
    await page.goto(`${baseURL}/traffic`);
    const panel = page.getByTestId('device-fault-panel');
    await panel.getByLabel('Device fault target').selectOption('dhcp-server');
    await panel.getByLabel('Device fault', { exact: true }).selectOption('Latency');
    await panel.getByRole('spinbutton').fill('50');
    await panel.getByTestId('apply-device-fault').click();
    await expect(panel.getByText('50 ms', { exact: true })).toBeVisible();
    await panel.getByLabel('Device fault', { exact: true }).selectOption('Duplicate DHCP Offer');
    await expect(panel.getByRole('spinbutton')).toHaveCount(0);
    await expect(panel.getByTestId('apply-device-fault')).toBeDisabled();
    await panel.getByLabel('Conflict IPv4 address').fill('192.0.2.20');
    await panel.getByTestId('apply-device-fault').click();
    await expect(panel.getByText('192.0.2.20', { exact: true })).toBeVisible();
    const active = await request.get(`${baseURL}/api/v1/errors`);
    expect(active.ok()).toBe(true);
    expect((await active.json()).active_device_errors).toEqual({
      'dhcp-server': { Latency: { value: 50 }, 'Duplicate DHCP Offer': { address: '192.0.2.20' } },
    });
    await panel.getByRole('button', { name: 'Clear Duplicate DHCP Offer on dhcp-server' }).click();
    await expect(panel.getByText('192.0.2.20', { exact: true })).toHaveCount(0);
    const cleared = await request.get(`${baseURL}/api/v1/errors`);
    expect(cleared.ok()).toBe(true);
    expect((await cleared.json()).active_device_errors).toEqual({
      'dhcp-server': { Latency: { value: 50 } },
    });
  });
});

test('applies and independently clears an interface IPv4 conflict', async ({ page, request }) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    await startOnDaemon(
      request,
      baseURL,
      `devices:
  - name: conflict-host
    mac: "02:00:00:00:ed:01"
    ips: [192.0.2.1]
    interfaces: [{name: Management}]
    snmp_agent: {community: public}
  - name: peer
    mac: "02:00:00:00:ed:02"
    ips: [192.0.2.20]
`,
    );
    await page.goto(`${baseURL}/traffic`);
    const panel = page.getByTestId('interface-fault-panel');
    await panel.getByLabel('Device', { exact: true }).selectOption('conflict-host');
    await panel.getByLabel('Interface', { exact: true }).selectOption('Management');
    await panel.getByLabel('Error Type').selectOption('High Utilization');
    await panel.getByTestId('apply-interface-fault').click();
    await expect(panel.getByText('50%', { exact: true })).toBeVisible();
    await panel.getByLabel('Error Type').selectOption('Duplicate IP');
    await expect(panel.getByTestId('apply-interface-fault')).toBeDisabled();
    await panel.getByLabel('Conflict IPv4 address').fill('192.0.2.20');
    await panel.getByTestId('apply-interface-fault').click();
    const conflictRow = panel.getByRole('row').filter({ hasText: 'Duplicate IP' });
    await expect(conflictRow.getByText('192.0.2.20', { exact: true })).toBeVisible();
    const active = await request.get(`${baseURL}/api/v1/errors`);
    expect(active.ok()).toBe(true);
    expect((await active.json()).active_errors).toEqual({
      'conflict-host': {
        Management: {
          'High Utilization': { value: 50 },
          'Duplicate IP': { address: '192.0.2.20' },
        },
      },
    });
    await conflictRow
      .getByRole('button', { name: 'Clear error on conflict-host Management' })
      .click();
    await expect(conflictRow).toHaveCount(0);
    await expect(panel.getByText('50%', { exact: true })).toBeVisible();
    const cleared = await request.get(`${baseURL}/api/v1/errors`);
    expect((await cleared.json()).active_errors).toEqual({
      'conflict-host': { Management: { 'High Utilization': { value: 50 } } },
    });
  });
});

test('applies /0 and /32 masks and clears them independently', async ({
  page,
  request,
}, testInfo) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    await startOnDaemon(
      request,
      baseURL,
      `devices:
  - name: mask-host
    type: server
    mac: "02:00:00:00:ed:01"
    ips: [192.0.2.1]
    interfaces: [{name: Management, address: 192.0.2.1/24}]
    snmp_agent: {community: public}
`,
    );
    await page.goto(`${baseURL}/traffic`);
    const panel = page.getByTestId('interface-fault-panel');
    await panel.getByLabel('Device', { exact: true }).selectOption('mask-host');
    await panel.getByLabel('Interface', { exact: true }).selectOption('Management');
    await panel.getByLabel('Error Type').selectOption('High Utilization');
    await panel.getByTestId('apply-interface-fault').click();
    await expect(panel.getByText('50%', { exact: true })).toBeVisible();
    await panel.getByLabel('Error Type').selectOption('Bad Subnet Mask');
    const prefix = panel.getByTestId('interface-fault-prefix');
    const apply = panel.getByTestId('apply-interface-fault');
    await expect(apply).toBeDisabled();
    await expect(prefix).toHaveAccessibleName('Subnet mask length');
    for (const invalid of ['-1', '33', '1.5', '']) {
      await prefix.fill(invalid);
      await expect(apply).toBeDisabled();
    }
    for (const prefixBits of [0, 32]) {
      await prefix.fill(String(prefixBits));
      await apply.click();
      const row = panel.getByRole('row').filter({ hasText: 'Bad Subnet Mask' });
      await expect(row.getByText(`/${prefixBits}`, { exact: true })).toBeVisible();
      const active = await request.get(`${baseURL}/api/v1/errors`);
      expect(active.ok()).toBe(true);
      expect((await active.json()).active_errors).toEqual({
        'mask-host': {
          Management: { 'High Utilization': { value: 50 }, 'Bad Subnet Mask': { prefixBits } },
        },
      });
      if (prefixBits === 0) {
        await page.screenshot({
          path: testInfo.outputPath('interface-mask-active.png'),
          fullPage: true,
        });
        const viewport = page.viewportSize();
        await page.setViewportSize({ width: 320, height: 800 });
        for (const theme of ['light', 'dark']) {
          await page.evaluate(
            (dark) => document.documentElement.classList.toggle('dark', dark),
            theme === 'dark',
          );
          await expect(prefix).toBeVisible();
          const dimensions = await page.evaluate(() => ({
            width: document.documentElement.clientWidth,
            content: document.documentElement.scrollWidth,
          }));
          expect(dimensions.content).toBeLessThanOrEqual(dimensions.width + 1);
          await page.screenshot({
            path: testInfo.outputPath(`interface-mask-mobile-${theme}.png`),
            fullPage: true,
          });
        }
        if (viewport) await page.setViewportSize(viewport);
      }
      await row.getByRole('button', { name: 'Clear error on mask-host Management' }).click();
      await expect(row).toHaveCount(0);
      await expect(panel.getByText('50%', { exact: true })).toBeVisible();
      const cleared = await request.get(`${baseURL}/api/v1/errors`);
      expect(cleared.ok()).toBe(true);
      expect((await cleared.json()).active_errors).toEqual({
        'mask-host': { Management: { 'High Utilization': { value: 50 } } },
      });
    }
  });
});
