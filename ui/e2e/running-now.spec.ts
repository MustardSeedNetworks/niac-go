import { type APIRequestContext, expect, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

async function startExample(request: APIRequestContext, baseURL: string) {
  const csrf = await request.get(`${baseURL}/api/v1/csrf-token`);
  const { token } = (await csrf.json()) as { token: string };
  const started = await request.post(`${baseURL}/api/v1/simulation`, {
    headers: { 'X-Csrf-Token': token },
    data: { interface: 'e2e-dry-run0', scenarioName: 'basic-network' },
  });
  expect(started.ok(), await started.text()).toBe(true);
}

for (const viewport of [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
]) {
  test(`the Dashboard names the running scenario and stops it at ${viewport.width} px`, async ({
    page,
    request,
  }) => {
    await page.setViewportSize(viewport);
    await withIsolatedDaemon(request, async (baseURL) => {
      await startExample(request, baseURL);

      await page.goto(baseURL);
      const rollup = page.getByTestId('status-rollup');
      await expect(rollup).toContainText('basic-network: 2 simulated devices on e2e-dry-run0');
      await expect(rollup).toContainText(
        'A tester plugged into the port on e2e-dry-run0 sees them.',
      );
      await expect(page.getByTestId('dashboard-now')).toContainText('From the tester');
      await expect(page.getByTestId('dashboard-now')).toContainText('Interface e2e-dry-run0');

      const stop = page.getByTestId('dashboard-stop-simulation');
      await expect(stop).toBeInViewport();
      await stop.click();
      const dialog = page.getByRole('dialog');
      await expect(dialog).toContainText(
        'The 2 simulated devices leave e2e-dry-run0, and a tester there stops seeing them.',
      );
      await dialog.getByRole('button', { name: 'Stop', exact: true }).click();

      await expect(rollup).toHaveAttribute('data-state', 'idle');
      await expect(page.getByTestId('dashboard-now')).toHaveCount(0);
      // Idle, the quick start is back and ready to start again; reading the
      // 310-device demo pack's attachments takes a moment on a busy host.
      await expect(
        page.getByTestId('start-panel').getByTestId('wizard-preflight-start'),
      ).toBeEnabled({ timeout: 30_000 });
      const status = await request.get(`${baseURL}/api/v1/simulation`);
      expect(((await status.json()) as { running: boolean }).running).toBe(false);
    });
  });

  test(`the Simulation page keeps Stop above the folded routes at ${viewport.width} px`, async ({
    page,
    request,
  }) => {
    await page.setViewportSize(viewport);
    await withIsolatedDaemon(request, async (baseURL) => {
      await startExample(request, baseURL);

      await page.goto(`${baseURL}/runtime`);
      await expect(page.getByTestId('status-rollup')).toContainText(
        'basic-network: 2 simulated devices',
      );
      await expect(page.getByTestId('runtime-stop')).toBeInViewport();
      await expect(page.getByTestId('running-simulation-card')).not.toContainText('.inline.yaml');
    });
  });
}
