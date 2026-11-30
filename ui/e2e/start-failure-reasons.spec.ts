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
  await page.getByTestId('runtime-prepare').click();
  await expect(page.getByTestId('wizard-preflight-check')).toBeEnabled();
  await page.getByTestId('wizard-preflight-check').click();
}

const basicNetwork = (page: Page) =>
  page
    .getByTestId('config-item-saved:basic-network')
    .getByRole('button', { name: 'Select', exact: true })
    .click();

const routedNetwork = `networks:
  - name: lab-transit
    subnet: 10.10.200.0/24
attachments:
  - name: tester
    connect: lab-transit
devices:
  - name: CORE-SW01
    type: switch
    mac: 02:00:00:00:00:01
`;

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
      await expect(page.getByTestId('wizard-preflight-start')).toBeDisabled();
    },
    'e2e-missing0=direct',
    undefined,
    false,
  );
});

test('an interface the attachment policy does not approve gives the exact command', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      await page.goto(`${baseURL}/runtime`);
      // The list loads after the page; read it once it has.
      await expect(page.getByTestId('interface-e2e-dry-run0')).toBeAttached();
      const loopback = await page
        .getByTestId('runtime-interface')
        .locator('option')
        .evaluateAll((options) =>
          options
            .map((option) => (option as HTMLOptionElement).value)
            .find((value) => value === 'lo' || value === 'lo0'),
        );
      if (!loopback) throw new Error('no loopback interface listed');
      await expect(page.getByTestId(`interface-${loopback}`)).toContainText('not approved');

      await prepare(page, loopback, async (current) => {
        await current.getByTestId('config-upload').setInputFiles({
          name: 'routed.yaml',
          mimeType: 'application/yaml',
          buffer: Buffer.from(routedNetwork),
        });
      });

      await expect(page.getByTestId('preflight-diagnostic').first()).toContainText(
        `interface "${loopback}" is not approved`,
      );
      await expect(page.getByTestId('preflight-diagnostic-hint').first()).toContainText(
        `niac attachment-policy add ${loopback}=`,
      );
      await expect(page.getByTestId('wizard-preflight-start')).toBeDisabled();
    },
    'e2e-dry-run0=direct',
  );
});
