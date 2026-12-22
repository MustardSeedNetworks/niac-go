import { readFile } from 'node:fs/promises';
import { type Download, expect, type Page, test } from '@playwright/test';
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

test('resolves a comparison block by block, and starts what each merge exports', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    const runs = async (configData: string) => {
      const { token } = (await (await request.get(`${baseURL}/api/v1/csrf-token`)).json()) as {
        token: string;
      };
      const headers = { 'X-Csrf-Token': token };
      const start = await request.post(`${baseURL}/api/v1/simulation`, {
        headers,
        data: { interface: 'e2e-dry-run0', configData },
      });
      expect(start.ok(), await start.text()).toBe(true);
      const devices = (await (await request.get(`${baseURL}/api/v1/devices`)).json()) as {
        name: string;
        ips: string[];
      }[];
      const stop = await request.delete(`${baseURL}/api/v1/simulation`, { headers });
      expect(stop.ok(), await stop.text()).toBe(true);
      return Object.fromEntries(devices.map(({ name, ips }) => [name, ips]));
    };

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
    expect(await runs(await text(exported))).toEqual({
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
    expect(await runs(await text(merged))).toEqual({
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
