import { type APIRequestContext, expect, type Page, test } from '@playwright/test';
import { TEST_CREDENTIALS } from './helpers/auth';
import { signInAsAdministrator, withIsolatedDaemon } from './isolated-daemon';

/**
 * Owner decision 2026-12-09 (msn-owner-decisions §28): every host interface is
 * selectable on the Simulation page, and starting on one no attachment policy
 * names asks an administrator once. The daemon records the approval in its
 * policy file, so it holds across a restart. Anyone else is told the interface
 * needs an administrator.
 *
 * Loopback is the interface: every host has it and no policy names it. These
 * daemons record approvals in a policy file of their own (they run as this
 * user, not root), which is what --attachment-policy-file is for.
 *
 * Approving changes the host, so the dialog asks for the administrator's
 * password again (ADR 0010); these specs sign a person in for it, since an
 * API token cannot confirm with a password.
 */

async function loopbackOf(page: Page): Promise<string> {
  // Loopback sits behind Show all interfaces, with the tunnels and bridges.
  await page.getByTestId('start-panel-show-all-interfaces').check();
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
  return loopback;
}

async function prepareBasicNetwork(page: Page, iface: string) {
  await page.getByTestId('runtime-interface').selectOption(iface);
  await page.getByTestId('start-panel-scenario').selectOption('basic-network');
  await expect(page.getByTestId('wizard-preflight-check')).toBeEnabled();
}

async function approvedInterfaces(request: APIRequestContext, baseURL: string) {
  const response = await request.get(`${baseURL}/api/v1/attachment-policies`);
  expect(response.ok()).toBe(true);
  return ((await response.json()) as { policies: { interface: string; mode: string }[] }).policies;
}

test('an administrator approves a new interface once and the scenario starts', async ({
  page,
  context,
  request,
}) => {
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      await signInAsAdministrator(context, baseURL);
      await page.goto(`${baseURL}/runtime`);
      const loopback = await loopbackOf(page);
      await expect(page.getByTestId(`interface-${loopback}`)).toContainText(
        'asks for approval at start',
      );

      await prepareBasicNetwork(page, loopback);
      await expect(page.getByTestId('wizard-no-policy-notice')).toBeVisible();
      await page.getByTestId('wizard-preflight-start').click();

      const dialog = page.getByTestId('approve-interface-dialog');
      await expect(dialog).toContainText(
        `Allow NIAC to send simulated traffic on ${loopback}? This puts simulated devices on that network.`,
      );
      await expect(page.getByTestId('approve-interface-mode')).toHaveValue('direct');
      await expect(page.getByTestId('approve-interface-confirm')).toBeDisabled();

      // A wrong password is refused inline; the session and the dialog stay.
      await page.getByTestId('step-up-password').fill('not the password at all');
      await page.getByTestId('approve-interface-confirm').click();
      // The refusal is shown on the password field, not as a failed action.
      await expect(page.getByTestId('step-up-password')).toHaveAccessibleDescription(
        /That password is not correct\./,
      );
      await expect(page.getByTestId('approve-interface-error')).toHaveCount(0);
      await expect(dialog).toBeVisible();
      expect(await approvedInterfaces(request, baseURL)).not.toContainEqual(
        expect.objectContaining({ interface: loopback }),
      );

      await page.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
      await page.getByTestId('approve-interface-confirm').click();

      await expect(page.getByTestId('running-simulation-card')).toBeVisible();
      await expect(page.getByTestId('start-error')).toHaveCount(0);
      expect(await approvedInterfaces(request, baseURL)).toContainEqual({
        interface: loopback,
        mode: 'direct',
      });
    },
    'e2e-dry-run0=direct',
    undefined,
    true,
    true,
    true,
  );
});

test('an admin API token cannot approve an interface without a person', async ({ request }) => {
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      const csrf = await request.get(`${baseURL}/api/v1/csrf-token`);
      const { token } = (await csrf.json()) as { token: string };
      const response = await request.post(`${baseURL}/api/v1/attachment-policies`, {
        headers: { 'X-CSRF-Token': token },
        data: { interface: 'lo', mode: 'direct' },
      });
      expect(response.status()).toBe(403);
      expect(await response.json()).toMatchObject({ code: 'permission_denied' });
    },
    'e2e-dry-run0=direct',
    undefined,
    true,
    true,
  );
});

test('an approved interface stays approved across a daemon restart', async ({
  page,
  context,
  request,
}) => {
  await withIsolatedDaemon(
    request,
    async (baseURL, restart) => {
      await signInAsAdministrator(context, baseURL);
      await page.goto(`${baseURL}/runtime`);
      const loopback = await loopbackOf(page);
      await prepareBasicNetwork(page, loopback);
      await page.getByTestId('wizard-preflight-start').click();
      await page.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
      await page.getByTestId('approve-interface-confirm').click();
      await expect(page.getByTestId('running-simulation-card')).toBeVisible();

      await restart();

      expect(await approvedInterfaces(request, baseURL)).toContainEqual({
        interface: loopback,
        mode: 'direct',
      });
      // The saved scenario comes back on its own, which recovery refuses for an
      // interface the restarted daemon does not approve.
      await page.goto(`${baseURL}/runtime`);
      await expect(page.getByTestId('running-simulation-card')).toBeVisible();
      await expect(page.getByTestId('saved-session-recovery-card')).toHaveCount(0);
    },
    'e2e-dry-run0=direct',
    undefined,
    true,
    true,
    true,
  );
});

test('an operator sees that a new interface needs administrator approval', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      // The scope the shell renders for; the daemon refuses the approval route
      // to read-write tokens on its own (internal/api TestApproveAttachment).
      await page.route('**/api/v1/auth/scope', (route) =>
        route.fulfill({ json: { scope: 'read-write' } }),
      );
      await page.goto(`${baseURL}/runtime`);
      const loopback = await loopbackOf(page);
      await expect(page.getByTestId(`interface-${loopback}`)).toContainText(
        'needs administrator approval',
      );

      await prepareBasicNetwork(page, loopback);
      await expect(page.getByTestId('interface-needs-approval')).toContainText(
        `${loopback} needs administrator approval`,
      );
      await expect(page.getByTestId('wizard-preflight-start')).toBeDisabled();
      expect(await approvedInterfaces(request, baseURL)).not.toContainEqual(
        expect.objectContaining({ interface: loopback }),
      );
    },
    'e2e-dry-run0=direct',
    undefined,
    true,
    true,
  );
});
