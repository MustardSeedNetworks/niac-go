import { expect, type Page, test } from '@playwright/test';

/**
 * A tab opened before an upgrade still names the previous build's page chunks.
 * The daemon no longer has them, so opening a page there failed with a dead
 * "Page Error" (owner report: View Devices on 0.140.1). The tab now reloads
 * once, which loads the current build; if the chunk still will not load, the
 * page says NIAC was updated and offers a reload.
 *
 * The test stands in for the missing chunk by answering the Devices page's
 * chunk with the 404 the daemon now gives an asset it does not have.
 */

const DEVICES_CHUNK = /\/assets\/DevicesPage-[^/]+\.js$/;

async function openDevicesFromNav(page: Page) {
  await page.goto('/');
  await page.getByTestId('nav-item-devices').click();
  await expect(page).toHaveURL(/\/devices$/);
}

test('a page chunk from an earlier build reloads into the current one', async ({ page }) => {
  let refused = 0;
  await page.route(DEVICES_CHUNK, async (route) => {
    if (refused === 0) {
      refused++;
      await route.fulfill({ status: 404, contentType: 'text/plain', body: '404 page not found' });
      return;
    }
    await route.fallback();
  });
  const documentLoads: string[] = [];
  page.on('framenavigated', (frame) => {
    if (frame === page.mainFrame()) documentLoads.push(new URL(frame.url()).pathname);
  });

  await openDevicesFromNav(page);

  await expect(page.getByTestId('devices-card')).toBeVisible();
  await expect(page.getByTestId('page-error-boundary')).toHaveCount(0);
  expect(refused).toBe(1);
  // The reload landed on the page the operator asked for.
  expect(documentLoads.at(-1)).toBe('/devices');
});

test('a chunk that still will not load says NIAC was updated', async ({ page }) => {
  await page.route(DEVICES_CHUNK, (route) =>
    route.fulfill({ status: 404, contentType: 'text/plain', body: '404 page not found' }),
  );

  await openDevicesFromNav(page);

  const boundary = page.getByTestId('page-error-boundary');
  await expect(boundary).toHaveAttribute('data-error-kind', 'page-load');
  await expect(boundary).toContainText('NIAC was updated');
  await expect(page.getByTestId('page-error-reload')).toBeVisible();
});

test('the daemon answers a missing asset with 404, not the app shell', async ({ request }) => {
  const response = await request.get('/assets/DevicesPage-from-an-earlier-build.js');
  expect(response.status()).toBe(404);
});
