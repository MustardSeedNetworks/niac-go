import { expect, test } from '@playwright/test';
import { sidebar } from './support/sidebar';

/**
 * Error Scenario Tests
 *
 * Every test here used to assert only `expect(page.locator('#root')).toBeAttached()`.
 * `#root` is the mount point in index.html — it is attached before React runs and
 * stays attached whether the app renders, renders an error, or renders nothing at
 * all. So all seven passed regardless of how the failure was handled, and none
 * could fail if error handling regressed.
 *
 * The scenarios themselves were worth keeping; only the assertions were empty.
 * Each now asserts the specific outcome that scenario actually produces, and in
 * no case is the ErrorBoundary fallback shown — a bad daemon degrades, it does
 * not white-screen the operator.
 *
 * Note the split, which the old assertion made invisible: an unreachable daemon
 * and 4xx/5xx responses land on the AuthGate connect screen with an error line,
 * because the token probe fails; a slow or malformed-JSON response still boots
 * the full shell. Both are correct, and they are different — asserting "either"
 * is what let these tests pass for years without checking anything.
 */

/** The app shell rendered, and no render-crash fallback replaced it. */
async function expectShellSurvives(page: import('@playwright/test').Page): Promise<void> {
  await expect(sidebar(page).getByTestId('rail-settings')).toBeVisible({
    timeout: 15000,
  });
  await expect(page.getByTestId('error-boundary-fallback')).toHaveCount(0);
}

/**
 * The AuthGate's unreachable notice — what the app correctly shows when it
 * cannot reach the daemon or the daemon fails. Asserted per-scenario rather
 * than as a shell-or-gate alternative, because an either/or assertion is how
 * these tests became unfalsifiable the first time.
 */
async function expectConnectGateWithError(page: import('@playwright/test').Page): Promise<void> {
  await expect(page.getByTestId('auth-unreachable')).toBeVisible({ timeout: 15000 });
  await expect(page.getByTestId('error-boundary-fallback')).toHaveCount(0);
}

test.describe('Error Scenarios', () => {
  test('shows the connect gate with an error when the daemon refuses every connection', async ({
    page,
  }) => {
    await page.route('**/api/v1/**', (route) => route.abort('failed'));

    await page.goto('/');

    await expectConnectGateWithError(page);
  });

  test('survives a daemon that responds slowly', async ({ page }) => {
    await page.route('**/api/v1/**', async (route) => {
      await new Promise((resolve) => setTimeout(resolve, 2000));
      await route.continue();
    });

    await page.goto('/');

    await expectShellSurvives(page);
  });

  test('shows a not-found panel for an unknown route and links home', async ({ page }) => {
    await page.goto('/nonexistent-page-12345');

    await expect(page).toHaveURL(/nonexistent-page-12345$/);
    await expect(page.getByTestId('not-found')).toContainText('NIAC has no page');
    await expectShellSurvives(page);

    await page.getByRole('link', { name: 'Back to the dashboard' }).click();
    await expect(page).toHaveURL(/\/$/);
  });

  test('shows the connect gate with an error on HTTP 500', async ({ page }) => {
    await page.route('**/api/v1/**', (route) =>
      route.fulfill({
        status: 500,
        contentType: 'application/json',
        body: JSON.stringify({
          code: 'internal',
          message: 'The action failed on an internal fault.',
          requestId: 'E2E-500',
        }),
      }),
    );

    await page.goto('/');

    await expectConnectGateWithError(page);
  });

  test('survives malformed JSON from every endpoint', async ({ page }) => {
    await page.route('**/api/v1/**', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: 'invalid json{{{',
      }),
    );

    await page.goto('/');

    // A JSON parse error thrown during render is exactly what would trip the
    // ErrorBoundary, so this is the scenario the fallback assertion is for.
    await expectShellSurvives(page);
  });

  test('renders the devices empty state when the daemon returns no devices', async ({ page }) => {
    await page.route('**/api/v1/simulation', (route) =>
      route.fulfill({
        json: { running: true, sessionId: 'empty-scenario', interface: 'test0', deviceCount: 0 },
      }),
    );
    await page.route('**/api/v1/sessions/empty-scenario/devices', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify([]),
      }),
    );

    const devicesResponse = page.waitForResponse(
      (response) => new URL(response.url()).pathname === '/api/v1/sessions/empty-scenario/devices',
    );
    await page.goto('/devices');
    const response = await devicesResponse;
    expect(response.status()).toBe(200);
    expect(await response.json()).toEqual([]);

    await expectShellSurvives(page);
    // An empty response renders DeviceTable's empty state; BaseCard's null state
    // would pass without any device request when no session was selected.
    await expect(page.getByTestId('device-table-empty')).toBeVisible();
    await expect(page.getByTestId('devices-card-empty')).toHaveCount(0);
  });

  test('shows the connect gate with an error on HTTP 400', async ({ page }) => {
    await page.route('**/api/v1/**', (route) =>
      route.fulfill({
        status: 400,
        contentType: 'application/json',
        body: JSON.stringify({
          code: 'invalid_input',
          message: 'The request has invalid fields.',
          requestId: 'E2E-400',
        }),
      }),
    );

    await page.goto('/');

    await expectConnectGateWithError(page);
  });
});
