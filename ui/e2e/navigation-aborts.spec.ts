import { expect, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

/**
 * Leaving a page while its requests are still in flight must not surface as an
 * uncaught error. WebKit reports each such request as "Fetch API cannot load
 * ... due to access control checks", whatever the app does with the rejection,
 * unless the app aborted the request itself as the page went away. This is the
 * flake that ejected ui-sweep from the merge queue (#3450): a navigation that
 * commits a moment after the page started loading, repeated until the race
 * lands.
 */
test('navigating away mid-load raises no uncaught error', async ({ page, request }) => {
  test.setTimeout(3 * 60_000);
  await withIsolatedDaemon(request, async (baseURL) => {
    const uncaught: string[] = [];
    page.on('pageerror', (error) => uncaught.push(error.message));
    for (let attempt = 0; attempt < 100; attempt++) {
      await page.goto(`${baseURL}/`, { waitUntil: 'commit' });
      await page.waitForTimeout(20 + (attempt % 12) * 25);
      await page.goto(`${baseURL}/runtime`, { waitUntil: 'commit' });
      await page.waitForTimeout(20 + ((attempt * 5) % 12) * 25);
    }
    await page.goto(`${baseURL}/runtime`);
    await expect(page.getByTestId('page-frame')).toBeVisible();
    expect(uncaught).toEqual([]);
  });
});
