import { expect, type Page, test } from '@playwright/test';

const running = {
  running: true,
  sessionId: 'default',
  interface: 'feth0',
  deviceCount: 2,
  uptimeSeconds: 120,
};

async function mockSimulation(page: Page, status: object) {
  await page.route('**/api/v1/simulation', (route) =>
    route.request().method() === 'GET' ? route.fulfill({ json: status }) : route.fallback(),
  );
}

test.describe('Dashboard simulation action', () => {
  test('offers View, not Start, while a simulation runs', async ({ page }) => {
    await mockSimulation(page, running);
    await page.goto('/');
    const view = page.getByTestId('dashboard-view-simulation');
    await expect(view).toBeVisible();
    await expect(page.getByTestId('dashboard-start-simulation')).toHaveCount(0);
    await view.click();
    await expect(page).toHaveURL(/\/runtime$/);
  });

  test('offers Start while idle', async ({ page }) => {
    await mockSimulation(page, { running: false, deviceCount: 0, uptimeSeconds: 0 });
    await page.goto('/');
    await expect(page.getByTestId('dashboard-start-simulation')).toBeVisible();
    await expect(page.getByTestId('dashboard-view-simulation')).toHaveCount(0);
  });
});

test.describe('Run history duration', () => {
  test('reads as minutes and seconds, not a raw count', async ({ page }) => {
    await page.route('**/api/v1/history*', (route) =>
      route.fulfill({
        json: [
          {
            id: 1,
            started_at: '2026-09-10T07:37:13Z',
            duration_ms: 762887,
            interface: 'feth0',
            config_name: 'clinic.yaml',
            device_count: 2,
            packets_sent: 0,
            packets_received: 0,
            errors: 0,
          },
        ],
      }),
    );
    await page.goto('/runtime#recent-runs');
    const row = page.getByTestId('history-run');
    await expect(row).toContainText('12 min 42 sec');
    await expect(row).not.toContainText('762887');
  });
});
