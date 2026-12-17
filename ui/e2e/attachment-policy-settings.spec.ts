import { type APIRequestContext, expect, type Page, test } from '@playwright/test';
import { TEST_CREDENTIALS } from './helpers/auth';
import { signInAsAdministrator, withIsolatedDaemon } from './isolated-daemon';

/**
 * D-NIAC-79 (owner §28/§29, #3378): an administrator manages the approved
 * interfaces in Settings > Interfaces with no terminal and no restart:
 * approve one, change it to another mode, remove it. Each asks for the
 * password again (ADR 0010) and the daemon applies it at once and keeps it
 * across a restart. An approval from an --attachment-policy flag is shown
 * without actions.
 *
 * Loopback is the interface: every host has it and no policy names it. These
 * daemons keep a policy file of their own (they run as this user, not root).
 */

const FLAG_POLICY = 'e2e-dry-run0=direct';

async function approved(request: APIRequestContext, baseURL: string): Promise<string[]> {
  const response = await request.get(`${baseURL}/api/v1/attachment-policies`);
  expect(response.ok()).toBe(true);
  const { policies } = (await response.json()) as {
    policies: { interface: string; mode: string; accessVlan?: number }[];
  };
  return policies.map((policy) =>
    policy.mode === 'access'
      ? `${policy.interface}=access:${policy.accessVlan}`
      : `${policy.interface}=${policy.mode}`,
  );
}

async function loopbackName(request: APIRequestContext, baseURL: string): Promise<string> {
  const response = await request.get(`${baseURL}/api/v1/interfaces`);
  const { interfaces } = (await response.json()) as { interfaces: { name: string }[] };
  const loopback = interfaces.find((iface) => iface.name === 'lo' || iface.name === 'lo0');
  if (!loopback) throw new Error('no loopback interface listed');
  return loopback.name;
}

async function openInterfacesSettings(page: Page) {
  await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
  await page.getByTestId('settings-drawer').getByRole('tab', { name: 'Interfaces' }).click();
  await expect(page.getByTestId('attachment-policies')).toBeVisible();
}

async function confirmWithPassword(page: Page, confirm: string) {
  await page.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
  await page.getByTestId(confirm).click();
}

test('an administrator approves, changes and removes an interface in Settings', async ({
  page,
  context,
  request,
}) => {
  await withIsolatedDaemon(
    request,
    async (baseURL, restart) => {
      await signInAsAdministrator(context, baseURL);
      const loopback = await loopbackName(request, baseURL);
      await page.goto(`${baseURL}/runtime`);
      await openInterfacesSettings(page);

      // Only the daemon's command line changes a flag's approval.
      const flagRow = page.getByTestId(`attachment-policy-${FLAG_POLICY}`);
      await expect(flagRow).toContainText("Set on the daemon's command line");
      await expect(flagRow.getByRole('button')).toHaveCount(0);

      await page.getByTestId('attachment-policy-approve').click();
      await page.getByTestId('approve-interface-name').selectOption(loopback);
      await expect(page.getByTestId('approve-interface-mode')).toHaveValue('direct');
      await confirmWithPassword(page, 'approve-interface-confirm');
      await expect(page.getByTestId(`attachment-policy-${loopback}=direct`)).toContainText(
        'Direct',
      );
      expect(await approved(request, baseURL)).toContain(`${loopback}=direct`);

      // A wrong password is refused inline and changes nothing.
      await page.getByTestId(`attachment-policy-change-${loopback}=direct`).click();
      await page.getByTestId('approve-interface-mode').selectOption('access');
      await page.getByTestId('approve-interface-vlans').fill('300');
      await page.getByTestId('step-up-password').fill('not the password at all');
      await page.getByTestId('approve-interface-confirm').click();
      // The refusal is shown on the password field, not as a failed action.
      await expect(page.getByTestId('step-up-password')).toHaveAccessibleDescription(
        /That password is not correct\./,
      );
      await expect(page.getByTestId('approve-interface-error')).toHaveCount(0);
      expect(await approved(request, baseURL)).toContain(`${loopback}=direct`);

      await confirmWithPassword(page, 'approve-interface-confirm');
      await expect(page.getByTestId(`attachment-policy-${loopback}=access:300`)).toContainText(
        'Access, VLAN 300',
      );
      await expect(page.getByTestId(`attachment-policy-${loopback}=direct`)).toHaveCount(0);

      // The change is in the policy file, not only in memory.
      await restart();
      expect(await approved(request, baseURL)).toEqual([FLAG_POLICY, `${loopback}=access:300`]);

      await signInAsAdministrator(context, baseURL);
      await page.goto(`${baseURL}/runtime`);
      await openInterfacesSettings(page);
      await page.getByTestId(`attachment-policy-remove-${loopback}=access:300`).click();
      await expect(page.getByTestId('remove-approval-dialog')).toContainText(
        `NIAC will no longer start scenarios on ${loopback}`,
      );
      await confirmWithPassword(page, 'remove-approval-confirm');
      await expect(page.getByTestId(`attachment-policy-${loopback}=access:300`)).toHaveCount(0);
      expect(await approved(request, baseURL)).toEqual([FLAG_POLICY]);
    },
    FLAG_POLICY,
    undefined,
    true,
    true,
    true,
  );
});

test('an operator sees the approved interfaces without the actions', async ({ page, request }) => {
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      // The scope the shell renders for; the daemon refuses the writes to
      // read-write tokens on its own (internal/api TestApproveAttachment).
      await page.route('**/api/v1/auth/scope', (route) =>
        route.fulfill({ json: { scope: 'read-write' } }),
      );
      await page.goto(`${baseURL}/runtime`);
      await openInterfacesSettings(page);
      await expect(page.getByTestId(`attachment-policy-${FLAG_POLICY}`)).toBeVisible();
      await expect(page.getByTestId('attachment-policy-approve')).toHaveCount(0);
      await expect(page.getByTestId('attachment-policies-admin-only')).toBeVisible();
    },
    FLAG_POLICY,
    undefined,
    true,
    true,
  );
});
