import { expect, test } from '@playwright/test';

const simulationInterface = process.env.E2E_SIM_INTERFACE ?? 'e2e-dry-run0';
const simulationConfig = `
devices:
  - name: sim-router-01
    type: router
    mac: "02:00:00:00:00:01"
    ips:
      - "192.0.2.10"
    icmp:
      enabled: true
  - name: sim-switch-01
    type: switch
    mac: "02:00:00:00:00:02"
    ips:
      - "192.0.2.20"
    lldp:
      enabled: true
`;
const generatedFleetConfig = `${simulationConfig}${'# generated fleet device metadata\n'.repeat(40_000)}`;

test.describe('daemon-served GUI', () => {
  test('serves the SPA and reads live API data from the Go daemon', async ({ page }) => {
    const apiResponses: Array<{ url: string; status: number }> = [];
    page.on('response', (response) => {
      if (response.url().includes('/api/v1/')) {
        apiResponses.push({ url: response.url(), status: response.status() });
      }
    });

    const version = await page.request.get('/api/v1/version');
    expect(version.ok()).toBe(true);

    await page.goto('/');

    await expect(page).toHaveTitle(/NIAC/i);
    await expect(page.getByTestId('sidebar-desktop')).toBeVisible();
    await expect(page.getByTestId('page-header-title')).toHaveText('Dashboard');

    await expect
      .poll(() =>
        apiResponses.some(
          (response) => response.url.includes('/api/v1/version') && response.status === 200,
        ),
      )
      .toBe(true);
  });

  test('accepts state-changing API calls with the browser CSRF token', async ({ request }) => {
    const csrf = await request.get('/api/v1/csrf-token');
    expect(csrf.ok()).toBe(true);
    const { token } = (await csrf.json()) as { token: string };
    expect(token).toBeTruthy();

    const update = await request.put('/api/v1/alerts', {
      headers: { 'X-Csrf-Token': token, 'If-Match': '*' },
      data: { packetsThreshold: 2500, webhookUrl: '' },
    });
    expect(update.ok()).toBe(true);

    const updated = (await update.json()) as { packetsThreshold: number };
    expect(updated.packetsThreshold).toBe(2500);
  });

  test('preflights a generated fleet larger than the ordinary API body limit', async ({
    request,
  }) => {
    expect(new TextEncoder().encode(generatedFleetConfig).length).toBeGreaterThan(1 << 20);
    const csrf = await request.get('/api/v1/csrf-token');
    const { token } = (await csrf.json()) as { token: string };

    const preflight = await request.post('/api/v1/simulation/preflight', {
      headers: { 'X-Csrf-Token': token },
      data: { interface: simulationInterface, configData: generatedFleetConfig },
    });

    expect(preflight.ok()).toBe(true);
  });

  test('shows seeded devices from a daemon simulation', async ({ page, request }) => {
    const csrf = await request.get('/api/v1/csrf-token');
    expect(csrf.ok()).toBe(true);
    const { token } = (await csrf.json()) as { token: string };
    const headers = { 'X-Csrf-Token': token };

    const start = await request.post('/api/v1/simulation', {
      headers,
      data: {
        interface: simulationInterface,
        configData: simulationConfig,
      },
    });
    expect(start.ok(), await start.text()).toBe(true);

    try {
      await expect
        .poll(async () => {
          const status = await request.get('/api/v1/simulation');
          const body = (await status.json()) as { running?: boolean; deviceCount?: number };
          return body.running === true && body.deviceCount === 2;
        })
        .toBe(true);

      await page.goto('/devices');
      await expect(page.getByRole('cell', { name: 'sim-router-01', exact: true })).toBeVisible();
      await expect(page.getByRole('cell', { name: 'sim-switch-01', exact: true })).toBeVisible();
      await expect(page.getByRole('textbox', { name: 'YAML editor', exact: true })).toBeVisible();
      await page.setViewportSize({ width: 390, height: 844 });
      await expect
        .poll(() =>
          page.evaluate(
            () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
          ),
        )
        .toBeLessThanOrEqual(0);
    } finally {
      await request.delete('/api/v1/simulation?discardUnsaved=true', { headers });
    }
  });
});
