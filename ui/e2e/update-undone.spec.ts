import { expect, type Page, test } from '@playwright/test';

/**
 * Settings > About > Updates after an update that failed here and was undone.
 * An E2E daemon never updates itself, so the state is what the daemon would
 * answer; the daemon's own tests cover where it comes from.
 */
const UNDONE = { version: '99.0.0', at: '2026-12-14T03:10:00Z' };
const STATE = {
  settings: { mode: 'automatic', source: 'github' },
  availability: {
    checkedAt: '2026-12-14T10:00:00Z',
    running: '98.0.0',
    latest: '99.0.0',
    available: true,
  },
  lastAttempt: null,
  cutShort: false,
  waiting: false,
  undone: null,
  requestPending: false,
  runActive: false,
};

async function openUpdates(page: Page): Promise<void> {
  await page.goto('/runtime');
  await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
  await page.getByTestId('settings-drawer').getByRole('tab', { name: 'About' }).click();
  await expect(page.getByTestId('update-mode-automatic')).toBeChecked();
}

for (const { cause, over, says, next } of [
  {
    cause: 'start_limit',
    over: { held: true },
    says: 'Install it by hand',
    next: 'until a newer release is out',
  },
  {
    cause: 'start_silent',
    over: { held: true },
    says: 'stopped getting on',
    next: 'until a newer release is out',
  },
  { cause: 'cut_short', over: { held: false }, says: 'was cut off', next: 'tries 99.0.0 again' },
  {
    cause: 'failed',
    over: { held: true, until: '2026-12-21T12:00:00Z' },
    says: 'did not start as it should',
    next: '2026',
  },
]) {
  test(`an administrator reads why an update was undone: ${cause}`, async ({ page }) => {
    await page.route('**/api/v1/update', (route) =>
      route.fulfill({ json: { ...STATE, undone: { ...UNDONE, cause, ...over } } }),
    );
    await page.route('**/api/v1/update/undone/log', (route) =>
      route.fulfill({ json: { lines: ['reading the networks', '<b>out of memory</b>'] } }),
    );
    await openUpdates(page);

    await expect(page.getByTestId('undone-update-cause')).toContainText(says);
    await expect(page.getByTestId('undone-update-next')).toContainText(next);
    await expect(page.getByTestId('undone-update-log')).toContainText('<b>out of memory</b>');
    await expect(page.getByTestId('undone-update-log').locator('b')).toHaveCount(0);
    await expect(page.getByTestId('update-install-open')).toBeEnabled();
  });
}

test('the notice goes once the hold has ended', async ({ page }) => {
  let undone: object | null = { ...UNDONE, cause: 'start_limit', held: true };
  await page.route('**/api/v1/update', (route) => route.fulfill({ json: { ...STATE, undone } }));
  await page.route('**/api/v1/update/undone/log', (route) =>
    route.fulfill({ json: { lines: [] } }),
  );
  await openUpdates(page);
  await expect(page.getByTestId('undone-update')).toBeVisible();
  await expect(page.getByTestId('undone-update-log')).toHaveCount(0);

  undone = null;
  await openUpdates(page);
  await expect(page.getByTestId('undone-update')).toHaveCount(0);
});

test('someone who may not install reads why, without the log', async ({ page }) => {
  let logReads = 0;
  await page.route('**/api/v1/auth/scope', (route) =>
    route.fulfill({ json: { scope: 'read-only' } }),
  );
  await page.route('**/api/v1/update', (route) =>
    route.fulfill({ json: { ...STATE, undone: { ...UNDONE, cause: 'failed', held: true } } }),
  );
  await page.route('**/api/v1/update/undone/log', (route) => {
    logReads += 1;
    return route.fulfill({ status: 403, json: {} });
  });
  await openUpdates(page);

  await expect(page.getByTestId('undone-update-cause')).toContainText('did not start');
  await expect(page.getByTestId('update-install-open')).toHaveCount(0);
  expect(logReads).toBe(0);
});
