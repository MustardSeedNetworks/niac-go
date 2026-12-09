import { expect, type Page, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

/**
 * Owner report 2026-11-30: Start "just flashed review configuration", and the
 * CLI got a bare 500 when the interface did not exist. Each case here drives
 * the Simulation page against a real daemon and asserts what the operator
 * reads: what happened, and what to do about it.
 */

async function prepare(page: Page, iface: string, pick: (page: Page) => Promise<void>) {
  await page.getByTestId('runtime-interface').selectOption(iface);
  await pick(page);
  await expect(page.getByTestId('wizard-preflight-check')).toBeEnabled();
  await page.getByTestId('wizard-preflight-check').click();
}

const basicNetwork = (page: Page) =>
  page
    .getByTestId('config-item-saved:basic-network')
    .getByRole('button', { name: 'Select', exact: true })
    .click();

test('Start on an approved interface runs the simulation', async ({ page, request }) => {
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      await page.goto(`${baseURL}/runtime`);
      await expect(page.getByTestId('interface-e2e-dry-run0')).toContainText('approved (direct)');
      await prepare(page, 'e2e-dry-run0', basicNetwork);
      await page.getByTestId('wizard-preflight-start').click();

      await expect(page.getByTestId('running-simulation-card')).toBeVisible();
      await expect(page.getByTestId('start-error')).toHaveCount(0);
    },
    'e2e-dry-run0=direct',
  );
});

test('an interface the host does not have says so and lists the ones it has', async ({
  page,
  request,
}) => {
  // Not a dry run: the dry run skips the very host check under test. The
  // start is refused before capture opens, so nothing is captured.
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      await page.goto(`${baseURL}/runtime`);
      await expect(page.getByTestId('interface-e2e-missing0')).toContainText(
        'not found on this host',
      );
      await page.getByTestId('runtime-interface').selectOption('e2e-missing0');
      await expect(page.getByTestId('runtime-interface-hint')).toContainText(
        'does not exist on this host',
      );

      await prepare(page, 'e2e-missing0', basicNetwork);

      await expect(page.getByTestId('preflight-diagnostic')).toContainText(
        'Interface e2e-missing0 does not exist on this host.',
      );
      await expect(page.getByTestId('preflight-diagnostic-hint')).toContainText(
        "Pick one of this host's interfaces:",
      );
      // Start preflights again and starts nothing while preflight fails.
      await page.getByTestId('wizard-preflight-start').click();
      await expect(page.getByTestId('preflight-diagnostic')).toBeVisible();
      await expect(page.getByTestId('running-simulation-card')).toHaveCount(0);
    },
    'e2e-missing0=direct',
    undefined,
    false,
  );
});

// Owner decision 2026-12-08: a start never replaces a running scenario. It is
// refused beside Start, naming the scenario and how to stop it. The page hides
// Start while it knows a scenario runs, so this is the race it cannot see:
// another client starts the same scenario after this page last polled.
test('starting a scenario that is already running says which and how to stop it', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      const idle: unknown = await (await request.get(`${baseURL}/api/v1/simulation`)).json();
      await page.route(`${baseURL}/api/v1/simulation`, (route) =>
        route.request().method() === 'GET' ? route.fulfill({ json: idle }) : route.continue(),
      );
      await page.goto(`${baseURL}/runtime`);
      await prepare(page, 'e2e-dry-run0', basicNetwork);
      await expect(page.getByTestId('wizard-preflight-start')).toBeEnabled();

      const { token } = (await (await request.get(`${baseURL}/api/v1/csrf-token`)).json()) as {
        token: string;
      };
      const first = await request.post(`${baseURL}/api/v1/simulation`, {
        headers: { 'X-Csrf-Token': token },
        data: { interface: 'e2e-dry-run0', scenarioName: 'basic-network' },
      });
      expect(first.status(), await first.text()).toBe(201);

      const refused = page.waitForResponse(
        (response) =>
          response.url().endsWith('/api/v1/simulation') && response.request().method() === 'POST',
      );
      await page.getByTestId('wizard-preflight-start').click();
      expect((await refused).status()).toBe(409);

      const refusal = page.getByTestId('start-error');
      await expect(refusal).toContainText('Scenario "default" is already running.');
      await expect(refusal).toContainText('niac simulation stop default');
      const status = (await (await request.get(`${baseURL}/api/v1/simulation`)).json()) as {
        running: boolean;
        sessionId: string;
      };
      expect(status.running).toBe(true);
      expect(status.sessionId).toBe('default');
    },
    'e2e-dry-run0=direct',
  );
});
