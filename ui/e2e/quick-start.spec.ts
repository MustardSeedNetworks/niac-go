import { expect, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

for (const viewport of [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
]) {
  test(`a first run starts from the Dashboard in one click at ${viewport.width} px`, async ({
    page,
    request,
  }) => {
    await page.setViewportSize(viewport);
    await withIsolatedDaemon(request, async (baseURL) => {
      await page.goto(baseURL);
      const quick = page.getByTestId('start-panel');
      await expect(quick).toBeVisible();
      // Nothing was used before, so the demo pack is the default. The run
      // below uses the two-device example so it starts in a moment.
      await expect(page.getByTestId('start-panel-scenario')).toHaveValue('hospital');
      // Reading the 310-device pack's attachments takes a moment on a busy host.
      const start = quick.getByTestId('wizard-preflight-start');
      await expect(start).toBeEnabled({ timeout: 30_000 });
      // Start is on the first screen, phone included.
      await expect(start).toBeInViewport();
      await page.getByTestId('start-panel-scenario').selectOption('basic-network');
      await page.getByTestId('runtime-interface').selectOption('e2e-dry-run0');

      await expect(start).toBeEnabled();
      await start.click();

      await expect(page.getByTestId('status-rollup')).toContainText(
        'basic-network: 2 simulated devices on e2e-dry-run0',
      );
      await expect(page.getByTestId('start-panel')).toHaveCount(0);
      await expect(page.getByTestId('dashboard-now')).toBeVisible();

      // Stopping brings the quick start back with the scenario just used.
      await page.getByTestId('dashboard-stop-simulation').click();
      await page.getByRole('dialog').getByRole('button', { name: 'Stop', exact: true }).click();
      await expect(page.getByTestId('start-panel-scenario')).toHaveValue('basic-network');
      await expect(
        page.getByTestId('start-panel').getByTestId('wizard-preflight-start'),
      ).toBeEnabled();
    });
  });
}

// Owner 2026-12-10 could not find Topology: on a laptop screen it sat below
// the sidebar's fold. Every running-scenario page has to be in view.
test('the running-scenario pages are in the sidebar without scrolling at 1322x876', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1322, height: 876 });
  await page.goto('/');
  const rail = page.getByTestId('sidebar-desktop');
  for (const item of ['root', 'runtime', 'topology', 'devices', 'alerts']) {
    await expect(rail.getByTestId(`nav-item-${item}`)).toBeInViewport();
  }
});
