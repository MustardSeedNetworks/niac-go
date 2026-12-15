import { expect, test } from '@playwright/test';

/**
 * Debug Console Page (/debug) E2E
 *
 * The heading, the route and the live-status role are Vitest
 * (App.primaryAction.test.tsx, pages/DebugConsolePage.status.test.tsx). What
 * stays is the layout-shift check, which needs a real layout engine.
 */

// niac-go#2298: the first streamed line used to grow the log viewer and push
// the debug-level panel out from under a hovering pointer.
test('the first log line does not move the debug-level panel', async ({ page }) => {
  let release = () => {};
  const firstLine = new Promise<void>((resolve) => {
    release = resolve;
  });
  let streams = 0;
  let subscribed = () => {};
  const streamOpened = new Promise<void>((resolve) => {
    subscribed = resolve;
  });
  await page.route('**/api/v1/stream/logs', async (route) => {
    streams += 1;
    subscribed();
    // Later reconnects stay pending so only one line ever arrives.
    if (streams > 1) return;
    await firstLine;
    await route.fulfill({
      contentType: 'text/event-stream',
      body: 'data: {"level":"info","message":"first streamed line"}\n\n',
    });
  });
  await page.goto('/debug');
  await page.getByTestId('debug-level-toggle').click();
  const panel = page.getByTestId('debug-level-control');
  await expect(panel).toBeVisible();
  await streamOpened;
  const before = await panel.boundingBox();

  release();
  await expect(page.getByRole('log').getByText('first streamed line')).toBeVisible();
  expect(await panel.boundingBox()).toEqual(before);
});
