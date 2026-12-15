import { expect, test } from '@playwright/test';
import { sidebar } from './support/sidebar';

/**
 * Browser Back inside the app returns to the page the operator came from.
 *
 * The second page is reached through the rail, the way an operator gets there,
 * so Back pops the router's own history entry. This test used to load both
 * pages with page.goto: two document loads whose second could arrive while
 * WebKit was still settling the first document's initial router history entry
 * (React Router replaces it as it starts), which is what made it flake (#3451)
 * and is not the contract under test. Whether the rail is present on every
 * page is ui-sweep.spec.ts's job.
 */
test('browser back returns to the previous page', async ({ page }) => {
  const title = page.getByTestId('page-header-title');
  await page.goto('/devices');
  await expect(title).toHaveText(/devices$/i);

  await sidebar(page, 'desktop').getByTestId('nav-item-topology').click();
  await expect(page).toHaveURL(/\/topology$/);
  await expect(title).toHaveText(/topology/i);

  await page.goBack();
  await expect(page).toHaveURL(/\/devices$/);
  await expect(title).toHaveText(/devices$/i);
});
