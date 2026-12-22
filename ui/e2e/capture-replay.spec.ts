import { readFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';
import { bundleOf, pcapOf } from './support/capture-file';

/**
 * A capture's whole life: installed in the library from a content bundle,
 * picked on Traffic, replayed onto a real interface, and read back on Packets
 * as the frames that interface carried.
 *
 * This daemon does not run dry, so it opens a capture on loopback. That takes
 * CAP_NET_RAW, which the CI container's root has. Elsewhere, name an interface
 * in E2E_CAPTURE_INTERFACE once the niac binary may open it; without it only
 * the library half runs.
 */
const LIVE_INTERFACE =
  process.env.E2E_CAPTURE_INTERFACE ??
  (process.env.CI && process.platform === 'linux' ? 'lo' : undefined);

/** Frames the Go dissector wrote; packet-capture.spec.ts explains the file. */
const golden = JSON.parse(
  readFileSync(new URL('./fixtures/packet-stream.json', import.meta.url), 'utf8'),
) as { data: { raw_data: string } }[];
const FRAMES = golden.map((event) => Buffer.from(event.data.raw_data, 'hex'));
const CAPTURE = 'e2e-golden.pcap';

test('installs a capture from a bundle, replays it, and shows its frames', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      await page.goto(`${baseURL}/library/pcaps`);
      await expect(page.getByTestId('content-bundle-install')).toBeDisabled();
      await page.getByTestId('content-bundle-file-input').setInputFiles({
        name: 'captures.tar.gz',
        mimeType: 'application/gzip',
        buffer: bundleOf(`pcaps/${CAPTURE}`, pcapOf(FRAMES)),
      });
      await page.getByTestId('content-bundle-install').click();
      // Reloading before the install answers would abort it.
      await expect(page.getByText('Content bundle installed')).toBeVisible();
      await page.reload();
      await expect(page.getByTestId('library-pcaps-table')).toContainText(CAPTURE);

      if (LIVE_INTERFACE === undefined) {
        test.info().annotations.push({ type: 'not run', description: 'replay: no live interface' });
        return;
      }

      const { token } = (await (await request.get(`${baseURL}/api/v1/csrf-token`)).json()) as {
        token: string;
      };
      const start = await request.post(`${baseURL}/api/v1/simulation`, {
        headers: { 'X-Csrf-Token': token },
        data: {
          interface: LIVE_INTERFACE,
          configData: `devices:
  - name: replay-host
    type: server
    mac: "02:00:00:00:e2:01"
    ips: ["192.0.2.10"]
`,
        },
      });
      expect(start.ok(), await start.text()).toBe(true);

      await page.goto(`${baseURL}/traffic`);
      await page.getByTestId('replay-file').selectOption(CAPTURE);
      // Repeats until stopped, so frames are still arriving when Packets opens.
      await page.getByTestId('replay-loop-interval').fill('1000');
      await page.getByTestId('replay-rate-mode').selectOption('pps');
      await page.getByTestId('replay-pps').fill('20');
      await page.getByTestId('replay-start').click();
      await expect(page.getByTestId('replay-progress')).toContainText(
        ` / ${FRAMES.length} packets`,
      );

      await page.goto(`${baseURL}/packets`);
      const filter = page.getByTestId('display-filter-input');
      await filter.fill('cdp or arp');
      await filter.press('Enter');
      await expect(
        page.getByText('Device ID: sim-router-01  Port ID: GigabitEthernet0/1').first(),
      ).toBeVisible();
      // The capture asks for 192.0.2.10; the simulated device answers it.
      await expect(page.getByText('192.0.2.10 is at 02:00:00:00:e2:01').first()).toBeVisible();

      await page.goto(`${baseURL}/traffic`);
      await page.getByTestId('replay-stop').click();
      await expect(page.getByTestId('replay-progress')).toHaveCount(0);
      await expect(page.getByTestId('replay-start')).toBeVisible();

      // Played once, it ends by itself: nobody presses Stop.
      await page.getByTestId('replay-file').selectOption(CAPTURE);
      await page.getByTestId('replay-loop-interval').fill('0');
      await page.getByTestId('replay-rate-mode').selectOption('pps');
      await page.getByTestId('replay-pps').fill('5');
      await page.getByTestId('replay-start').click();
      await expect(page.getByTestId('replay-stop')).toBeVisible();
      await expect(page.getByTestId('replay-start')).toBeVisible();
      const ended = await (await request.get(`${baseURL}/api/v1/replay`)).json();
      expect(ended).toMatchObject({
        running: false,
        file: expect.stringContaining(CAPTURE),
        packetsSent: FRAMES.length,
        packetsTotal: FRAMES.length,
      });
      expect(ended).not.toHaveProperty('error');
    },
    `${LIVE_INTERFACE ?? 'e2e-dry-run0'}=direct`,
    undefined,
    LIVE_INTERFACE === undefined,
  );
});
