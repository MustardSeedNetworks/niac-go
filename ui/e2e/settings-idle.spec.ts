import { expect, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

test('settings with nothing running shows Appearance, Daemon, Interfaces and About and raises no error', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    await page.goto(`${baseURL}/runtime`);
    await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
    const drawer = page.getByTestId('settings-drawer');
    await expect(drawer.getByRole('tab')).toHaveText([
      'Appearance',
      'Daemon',
      'Interfaces',
      'About',
    ]);
    await expect(drawer.getByRole('tab', { name: 'Appearance' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    await expect(drawer.getByRole('alert')).toHaveCount(0);

    await drawer.getByRole('tab', { name: 'Daemon' }).click();
    await expect(drawer.getByTestId('connection-status')).toBeVisible();
    await expect(drawer.getByRole('alert')).toHaveCount(0);

    await drawer.getByRole('tab', { name: 'Interfaces' }).click();
    await expect(drawer.getByTestId('attachment-policy-e2e-dry-run0=access:200')).toBeVisible();
    await expect(drawer.getByRole('alert')).toHaveCount(0);
    await page.getByTestId('settings-drawer-close').click();

    // The debug level needs a running stack: an idle daemon says so and what to
    // do next. The control lives on Logs, the one place it is set.
    await page.goto(`${baseURL}/debug`);
    await page.getByTestId('debug-level-toggle').click();
    await expect(page.getByTestId('debug-level-idle')).toContainText(
      'Start a scenario on the Simulation page',
    );
    await expect(page.getByRole('alert')).toHaveCount(0);
  });
});
