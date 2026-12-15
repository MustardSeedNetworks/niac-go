import { expect, type Page, test } from '@playwright/test';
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
/**
 * Resolves once the page has issued `count` more API requests. Leaving at that
 * moment leaves those requests, and whatever the page starts next, in flight.
 */
function apiRequests(page: Page, count: number): Promise<unknown> {
  let seen = 0;
  return page.waitForRequest((request) => {
    if (new URL(request.url()).pathname.startsWith('/api/v1/')) seen += 1;
    return seen >= count;
  });
}

test('navigating away mid-load raises no uncaught error', async ({ page, request }) => {
  test.setTimeout(2 * 60_000);
  await withIsolatedDaemon(request, async (baseURL) => {
    const uncaught: string[] = [];
    page.on('pageerror', (error) => uncaught.push(error.message));
    // Leave after one to four of each page's reads have gone out, so the race
    // lands at a different point of the load each time.
    for (let attempt = 0; attempt < 40; attempt++) {
      const dashboardLoading = apiRequests(page, 1 + (attempt % 4));
      await page.goto(`${baseURL}/`, { waitUntil: 'commit' });
      await dashboardLoading;
      const runtimeLoading = apiRequests(page, 1 + ((attempt * 3) % 4));
      await page.goto(`${baseURL}/runtime`, { waitUntil: 'commit' });
      await runtimeLoading;
    }
    await page.goto(`${baseURL}/runtime`);
    await expect(page.getByTestId('page-frame')).toBeVisible();
    expect(uncaught).toEqual([]);
  });
});
