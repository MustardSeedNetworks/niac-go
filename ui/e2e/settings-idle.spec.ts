import { expect, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

test('settings with nothing running explains itself and raises no error', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    await page.goto(`${baseURL}/runtime`);
    await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
    const drawer = page.getByTestId('settings-drawer');
    await expect(drawer.getByTestId('simulation-settings-intro')).toContainText(
      'Nothing runs from here',
    );
    await expect(drawer.getByRole('alert')).toHaveCount(0);

    // Picking a configuration here is what the Simulation page starts from.
    await drawer.getByRole('button', { name: /basic-network/ }).click();
    await expect(drawer.getByText('Selected configuration:')).toBeVisible();
    await page.getByTestId('settings-drawer-close').click();
    await expect(page.getByText(/basic-network \(/)).toBeVisible();

    // The debug level needs a running stack: an idle daemon says so and what to do next.
    await page.getByText('Advanced', { exact: true }).click();
    await expect(page.getByTestId('debug-level-idle')).toContainText(
      'Start a scenario on the Simulation page',
    );
    await expect(page.getByRole('alert')).toHaveCount(0);
  });
});
