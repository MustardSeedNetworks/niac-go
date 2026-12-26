import { expect, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

// An answer of the daemon that arrives late must not replace what somebody has
// typed in the meantime. Each test holds the answer back until after typing.

test('keeps a capture filter typed before the one in force is known', async ({ page, request }) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    const csrf = await request.get(`${baseURL}/api/v1/csrf-token`);
    const { token } = (await csrf.json()) as { token: string };
    const started = await request.post(`${baseURL}/api/v1/simulation`, {
      headers: { 'X-Csrf-Token': token },
      data: {
        interface: 'e2e-dry-run0',
        configData:
          'devices:\n  - {name: router-1, type: router, mac: "02:00:00:00:00:0a", ips: [192.0.2.10]}\n',
      },
    });
    expect(started.ok(), await started.text()).toBe(true);

    const typed = Promise.withResolvers<void>();
    await page.route('**/api/v1/capture/filter', async (route) => {
      await typed.promise;
      await route.fulfill({ json: { active: true, filter: 'tcp port 80' } });
    });
    await page.goto(`${baseURL}/packets`);
    const answered = page.waitForResponse('**/api/v1/capture/filter');
    await page.getByText('Capture filter (BPF)', { exact: true }).click();
    const filter = page.getByTestId('capture-filter-input');
    await filter.fill('udp port 53');
    typed.resolve();
    await answered;

    await expect(page.getByText('tcp port 80', { exact: true })).toBeVisible();
    await expect(filter).toHaveValue('udp port 53');
  });
});

test('keeps an alert threshold typed while a save is on its way', async ({ page, request }) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    const typed = Promise.withResolvers<void>();
    await page.route('**/api/v1/alerts', async (route) => {
      if (route.request().method() === 'PUT') await typed.promise;
      await route.continue();
    });
    await page.goto(`${baseURL}/alerts`);
    const threshold = page.getByTestId('alert-packet-threshold');
    await threshold.fill('50');
    await page.getByTestId('alert-save').click();
    await threshold.fill('5000');
    typed.resolve();

    await expect(page.getByTestId('alert-saved')).toBeVisible();
    await expect(threshold).toHaveValue('5000');
    await page.getByTestId('alert-save').click();
    await expect
      .poll(async () => (await request.get(`${baseURL}/api/v1/alerts`)).json())
      .toMatchObject({ packetsThreshold: 5000 });
    await expect(threshold).toHaveValue('5000');
  });
});
