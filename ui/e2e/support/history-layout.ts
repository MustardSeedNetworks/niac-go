import { expect, type Page } from '@playwright/test';
import { openMobileSidebar } from './sidebar';

export async function checkLongHistoryLayout(page: Page) {
  // The recovery generation name from the failing CI history response.
  const configName = '_running.e2e-three-way.dd51b35c1e85d1c7718579cc6c5ff6f5.inline.yaml';
  await page.route('**/api/v1/history*', (route) =>
    route.fulfill({
      json: [
        {
          id: 1,
          startedAt: '2026-09-10T07:37:13Z',
          durationMs: 42861,
          interface: 'e2e-dry-run0',
          configName: configName,
          deviceCount: 2,
          packetsSent: 0,
          packetsReceived: 0,
          errors: 0,
        },
      ],
    }),
  );

  for (const path of ['/', '/runtime']) {
    await page.goto(path);
    await expect(page.getByText(configName, { exact: true })).toBeVisible();
    const layout = await page.evaluate(() => ({
      width: document.documentElement.clientWidth,
      content: document.documentElement.scrollWidth,
    }));
    expect.soft(layout.content, `${path} with a long run name`).toBeLessThanOrEqual(layout.width);
    const nav = await openMobileSidebar(page);
    await nav.getByTestId('nav-item-devices').click();
    await expect(page).toHaveURL(/\/devices$/);
    // The URL advances before the lazy Devices route finishes loading. Starting
    // the next goto while that transition is still settling makes WebKit report
    // the goto as interrupted by a navigation to /devices. The title reads
    // "Running devices" while a simulation runs, so match the ending only.
    await expect(page.getByTestId('page-header-title')).toHaveText(/devices$/i);
  }
}
