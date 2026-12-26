import { expect, test } from '@playwright/test';
import { sidebar } from './support/sidebar';

/**
 * Sibling-product menu in the rail footer. The daemon lists the other fleet
 * products running beside it; the menu links to each on the host the page was
 * loaded from, and draws nothing when none runs.
 */

test('lists a running sibling in the rail and links to it', async ({ page }) => {
  await page.route('**/api/v1/fleet/siblings', (route) =>
    route.fulfill({
      json: {
        siblings: [{ product: 'stem', displayName: 'Stem', port: 8444, version: 'v1.0.0' }],
      },
    }),
  );

  await page.goto('/');
  // The rail draws what an earlier page load heard, so that no button moves.
  await expect
    .poll(() => page.evaluate(() => localStorage.getItem('msn-fleet-siblings')))
    .toContain('stem');
  await page.reload();
  const rail = sidebar(page);
  const trigger = rail.getByTestId('rail-apps');
  await expect(trigger).toBeVisible();
  await trigger.click();

  const link = rail.getByTestId('rail-apps-stem');
  const hostname = new URL(page.url()).hostname;
  await expect(link).toHaveAttribute('href', `https://${hostname}:8444/`);
  await expect(link).toHaveAttribute('target', '_blank');
});

test('draws no menu when no sibling runs', async ({ page }) => {
  await page.route('**/api/v1/fleet/siblings', (route) =>
    route.fulfill({ json: { siblings: [] } }),
  );

  await page.goto('/');
  await expect(sidebar(page).getByTestId('rail-product-slot')).toBeVisible();
  await expect(sidebar(page).getByTestId('rail-apps')).toHaveCount(0);
});
