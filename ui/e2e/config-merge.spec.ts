import { readFile } from 'node:fs/promises';
import { type APIRequestContext, type Download, expect, type Page, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

/**
 * Compare & Merge: two scenarios in, one out. The proof that a merge is good
 * is that NIAC starts it, so each result is started on the dry-run interface
 * and the running devices are read back.
 */
const device = (name: string, octet: number) => `  - name: ${name}
    type: router
    mac: "02:00:00:00:d1:0${octet}"
    ips: ["192.0.2.${octet}"]
`;

const ORIGINAL = `devices:
${device('merge-core', 1)}${device('merge-edge', 2)}`;
// merge-core moves to another address and merge-lab is new.
const MODIFIED = `devices:
${device('merge-core', 1).replace('192.0.2.1', '192.0.2.10')}${device('merge-edge', 2)}${device('merge-lab', 3)}`;

async function load(page: Page, testId: string, name: string, yaml: string) {
  await page
    .getByTestId(testId)
    .setInputFiles({ name, mimeType: 'application/yaml', buffer: Buffer.from(yaml) });
  await expect(page.getByTestId(testId)).toHaveCount(0);
}

async function text(download: Download): Promise<string> {
  return readFile(await download.path(), 'utf8');
}

/** Starts a scenario on the dry-run interface and reads its devices back. */
async function runs(request: APIRequestContext, baseURL: string, configData: string, binding = {}) {
  const { token } = (await (await request.get(`${baseURL}/api/v1/csrf-token`)).json()) as {
    token: string;
  };
  const headers = { 'X-Csrf-Token': token };
  const start = await request.post(`${baseURL}/api/v1/simulation`, {
    headers,
    data: { interface: 'e2e-dry-run0', configData, ...binding },
  });
  expect(start.ok(), await start.text()).toBe(true);
  const devices = (await (await request.get(`${baseURL}/api/v1/devices`)).json()) as {
    name: string;
    ips: string[];
  }[];
  const stop = await request.delete(`${baseURL}/api/v1/simulation?discardUnsaved=true`, {
    headers,
  });
  expect(stop.ok(), await stop.text()).toBe(true);
  return Object.fromEntries(devices.map(({ name, ips }) => [name, ips]));
}

test('resolves a comparison block by block, and starts what each merge exports', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    await page.goto(`${baseURL}/config-diff`);
    await load(page, 'config-diff-original', 'site.yaml', ORIGINAL);
    await load(page, 'config-diff-modified', 'site-new.yaml', MODIFIED);

    // Nothing can be exported while a change is unresolved.
    const exportMerge = page.getByTestId('merge-export');
    await expect(exportMerge).toBeDisabled();
    // Keep the original address, take the new device.
    await expect(page.getByTestId('merge-choose-left')).toHaveCount(2);
    await page.getByTestId('merge-choose-left').first().click();
    await expect(exportMerge).toBeDisabled();
    await page.getByTestId('merge-choose-right').last().click();
    await expect(exportMerge).toBeEnabled();
    const [exported] = await Promise.all([page.waitForEvent('download'), exportMerge.click()]);
    expect(exported.suggestedFilename()).toBe('site-merged.yaml');
    expect(await runs(request, baseURL, await text(exported))).toEqual({
      'merge-core': ['192.0.2.1'],
      'merge-edge': ['192.0.2.2'],
      'merge-lab': ['192.0.2.3'],
    });

    // The server merge applies the whole right-hand file over the left.
    const [merged] = await Promise.all([
      page.waitForEvent('download'),
      page.getByTestId('config-diff-server-merge').click(),
    ]);
    expect(merged.suggestedFilename()).toBe('site-overlay-merged.yaml');
    await expect(page.getByTestId('config-diff-message')).toContainText('3 devices');
    // It names what the right-hand file replaced.
    await expect(page.getByTestId('config-diff-message')).toContainText('devices merge-core');
    expect(await runs(request, baseURL, await text(merged))).toEqual({
      'merge-core': ['192.0.2.10'],
      'merge-edge': ['192.0.2.2'],
      'merge-lab': ['192.0.2.3'],
    });

    await page.goto(`${baseURL}/config-diff`);
    await load(page, 'config-diff-original', 'site.yaml', ORIGINAL);
    await load(page, 'config-diff-modified', 'broken.yaml', 'devices: [');
    await page.getByTestId('config-diff-server-merge').click();
    await expect(page.getByTestId('config-diff-message')).toContainText('does not load');
  });
});

const ROUTED = `networks: [{name: users, subnet: 10.1.0.0/24}]
attachments: [{name: tester, connect: users}]
devices:
  - {name: merge-core, type: router, mac: "02:00:00:00:d1:01", interfaces: [{name: g0, network: users, address: 10.1.0.1/24}]}
`;
const GUEST = `networks: [{name: guest, subnet: 10.2.0.0/24}]
devices:
  - {name: merge-guest, type: server, mac: "02:00:00:00:d1:03", interfaces: [{name: g0, network: guest, address: 10.2.0.10/24}]}
`;

test('a server merge keeps the networks of both sides, and refuses two owners of one address', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    await page.goto(`${baseURL}/config-diff`);
    await load(page, 'config-diff-original', 'routed.yaml', ROUTED);
    await load(page, 'config-diff-modified', 'guest.yaml', GUEST);
    const [merged] = await Promise.all([
      page.waitForEvent('download'),
      page.getByTestId('config-diff-server-merge').click(),
    ]);
    const yaml = await text(merged);
    for (const kept of ['subnet: 10.1.0.0/24', 'subnet: 10.2.0.0/24', 'connect: users']) {
      expect(yaml).toContain(kept);
    }
    // The merged scenario starts on the attachment the first file defined.
    const binding = { attachment: 'tester', attachmentMode: 'access', accessVlan: 200 };
    const devices = await runs(request, baseURL, yaml, binding);
    expect(Object.keys(devices)).toHaveLength(2);
    expect(devices).toHaveProperty('merge-core');
    expect(devices).toHaveProperty('merge-guest');

    // Two devices cannot both answer for 192.0.2.1.
    await page.goto(`${baseURL}/config-diff`);
    await load(page, 'config-diff-original', 'one.yaml', `devices:\n${device('merge-core', 1)}`);
    await load(
      page,
      'config-diff-modified',
      'other.yaml',
      `devices:\n${device('merge-edge', 2).replace('192.0.2.2', '192.0.2.1')}`,
    );
    let downloads = 0;
    page.on('download', () => downloads++);
    await page.getByTestId('config-diff-server-merge').click();
    await expect(page.getByTestId('config-diff-message')).toContainText('192.0.2.1');
    await expect(page.getByTestId('config-diff-message')).toContainText('conflict');
    expect(downloads).toBe(0);
  });
});
