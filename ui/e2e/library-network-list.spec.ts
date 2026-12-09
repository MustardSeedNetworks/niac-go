import { expect, type Page, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

/**
 * The Simulation page cannot start anything until the network list loads
 * (#3207). On an installed daemon with saved pack copies the list loaded every
 * multi-megabyte file on every request, outran the API write timeout, and the
 * picker then said "Nothing matches" as if the library were empty.
 */

// Saved copies of the largest packs: the files a list used to load each time.
const PACK_COPIES = ['enterprise-scale', 'warehouse', 'hospital'];

// Generous for a cached list, which answers in about a millisecond; a list
// that loads these three copies takes seconds.
const CACHED_LIST_BUDGET_MS = 2000;

const isNetworkList = (url: URL) => url.pathname === '/api/v1/library/networks';

async function openSimulationPage(page: Page, baseURL: string) {
  await page.goto(`${baseURL}/runtime`);
  await expect(page.getByTestId('page-header-title')).toBeVisible();
  // The full list is folded under the Start panel.
  await page.getByTestId('runtime-browse-scenarios').locator('summary').click();
}

test('the Simulation page lists the shipped packs and saved copies without reloading them', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    const csrf = await request.get(`${baseURL}/api/v1/csrf-token`);
    expect(csrf.ok()).toBe(true);
    const { token } = (await csrf.json()) as { token: string };
    for (const pack of PACK_COPIES) {
      const copied = await request.post(`${baseURL}/api/v1/library/networks`, {
        headers: { 'X-Csrf-Token': token },
        data: { copyFrom: pack },
        timeout: 60_000,
      });
      expect(copied.status(), await copied.text()).toBe(201);
    }
    // The first list after the copies loads them once.
    expect((await request.get(`${baseURL}/api/v1/library/networks`)).ok()).toBe(true);

    const started = Date.now();
    const listed = await request.get(`${baseURL}/api/v1/library/networks`);
    const elapsed = Date.now() - started;
    expect(listed.ok()).toBe(true);
    expect(elapsed, `a repeat list took ${elapsed} ms`).toBeLessThan(CACHED_LIST_BUDGET_MS);

    await openSimulationPage(page, baseURL);
    for (const pack of PACK_COPIES) {
      await expect(page.getByTestId(`config-item-saved:${pack}`)).toBeVisible();
      await expect(page.getByTestId(`config-item-saved:${pack}-copy`)).toBeVisible();
    }
    await expect(page.getByTestId('config-picker-load-error')).toHaveCount(0);
  });
});

test('a list that fails says so and retries, instead of reading as an empty library', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    // A 503 is the one failure the client does not retry with backoff, so the
    // page reports it straight away.
    await page.route(isNetworkList, (route) =>
      route.fulfill({
        status: 503,
        json: {
          code: 'unavailable',
          message: 'The content library failed to open when the daemon started.',
          requestId: 'E2E-LIST-FAILED',
        },
      }),
    );
    await openSimulationPage(page, baseURL);

    const failure = page.getByTestId('config-picker-load-error');
    await expect(failure).toBeVisible();
    await expect(failure).toContainText("Couldn't load the scenario list.");
    await expect(failure).toContainText(
      'The content library failed to open when the daemon started.',
    );
    await expect(failure.getByTestId('action-error-request-id')).toHaveText('E2E-LIST-FAILED');
    await expect(page.getByTestId('config-picker-empty')).toHaveCount(0);
    await expect(page.getByText(/Nothing matches/)).toHaveCount(0);

    await page.unroute(isNetworkList);
    await failure.getByTestId('action-error-retry').click();
    await expect(page.getByTestId('config-item-saved:hospital')).toBeVisible();
    await expect(failure).toHaveCount(0);
  });
});
