import { expect, test } from '@playwright/test';
import { sidebar } from './support/sidebar';

/**
 * Sibling-product menu in the rail footer. The daemon lists the other fleet
 * products running beside it; the menu links to each on the host the page was
 * loaded from, and draws nothing when none runs.
 */

test('lists a running sibling on the first load, with the pointer on the pages above', async ({
  page,
}) => {
  let answer = () => {};
  const asked = new Promise<void>((resolve) => {
    answer = resolve;
  });
  await page.route('**/api/v1/fleet/siblings', async (route) => {
    await asked;
    await route.fulfill({
      json: {
        siblings: [{ product: 'stem', displayName: 'Stem', port: 8444, version: 'v1.0.0' }],
      },
    });
  });

  await page.goto('/');
  const rail = sidebar(page);
  await rail.getByRole('link').first().hover();
  answer();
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
