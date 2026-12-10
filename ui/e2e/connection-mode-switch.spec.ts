import { execFile } from 'node:child_process';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { promisify } from 'node:util';
import { expect, test } from '@playwright/test';
import { TEST_CREDENTIALS } from './helpers/auth';
import { signInAsAdministrator, withIsolatedDaemon } from './isolated-daemon';

/**
 * D-NIAC-86 (owner 2026-12-10, §30): with an interface approved for direct,
 * Physical connection offered only Direct cable. Every mode is offered now;
 * picking one the interface is not approved for asks for the approval in the
 * same dialog, behind the password step-up, and the daemon applies it at once.
 *
 * Loopback stands in for the owner's en10: every host has it, and this daemon
 * approves it in a policy file of its own (not by flag), so an approval can
 * replace it. The pack is the hospital the owner used, with its cyberscope
 * attachment.
 */

const run = promisify(execFile);
let policyFile = '';

async function seed(root: string) {
  const networks = resolve(root, 'library', 'networks');
  await mkdir(networks, { recursive: true });
  await run(resolve('../niac'), [
    'scenario',
    'generate',
    'hospital',
    '-o',
    resolve(networks, 'hospital.yaml'),
  ]);
  policyFile = resolve(root, 'attachment-policy.conf');
  await writeFile(policyFile, 'lo=direct\nlo0=direct\n', { mode: 0o644 });
}

test('an interface approved for direct switches to an access VLAN at start, live', async ({
  page,
  context,
  request,
}) => {
  test.setTimeout(120_000);
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      await signInAsAdministrator(context, baseURL);
      await page.goto(`${baseURL}/runtime`);
      // Loopback sits behind Show all interfaces, with the tunnels and bridges.
      await page.getByTestId('start-panel-show-all-interfaces').check();
      await expect(page.getByTestId('interface-e2e-dry-run0')).toBeAttached();
      const loopback = await page
        .getByTestId('runtime-interface')
        .locator('option')
        .evaluateAll(
          (options) =>
            options
              .map((option) => option as HTMLOptionElement)
              .find(
                (option) =>
                  (option.value === 'lo' || option.value === 'lo0') &&
                  !option.text.includes('not found'),
              )?.value,
        );
      if (!loopback) throw new Error('no loopback interface listed');
      await page.getByTestId('runtime-interface').selectOption(loopback);
      await page.getByTestId('start-panel-scenario').selectOption('hospital');

      // The hospital pack declares one attachment, cyberscope, so the compact
      // Start panel shows no picker for it; the start request names it below.
      const mode = page.getByTestId('wizard-attachment-mode');
      await expect(mode).toHaveValue('direct', { timeout: 60_000 });
      expect(
        await mode
          .locator('option')
          .evaluateAll((o) => o.map((x) => (x as HTMLOptionElement).value)),
      ).toEqual(['direct', 'access', 'trunk']);

      await mode.selectOption('access');
      await page.getByTestId('wizard-access-vlan').fill('200');
      await page.getByTestId('wizard-preflight-start').click();

      await expect(page.getByTestId('approve-interface-replaces')).toContainText(
        `${loopback}=direct`,
      );
      await expect(page.getByTestId('approve-interface-mode')).toHaveValue('access');
      await page.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
      const started = page.waitForRequest(
        (sent) => sent.url().endsWith('/api/v1/simulation') && sent.method() === 'POST',
        { timeout: 60_000 },
      );
      await page.getByTestId('approve-interface-confirm').click();
      expect((await started).postDataJSON()).toMatchObject({
        attachment: 'cyberscope',
        attachmentMode: 'access',
        accessVlan: 200,
      });

      await expect(page.getByTestId('running-simulation-card')).toBeVisible({ timeout: 60_000 });
      await expect(page.getByTestId('start-error')).toHaveCount(0);

      const approved = await request.get(`${baseURL}/api/v1/attachment-policies`);
      const { policies } = (await approved.json()) as {
        policies: { interface: string; mode: string; accessVlan?: number }[];
      };
      expect(policies).toContainEqual({ interface: loopback, mode: 'access', accessVlan: 200 });
      expect(policies).not.toContainEqual({ interface: loopback, mode: 'direct' });
      expect(await readFile(policyFile, 'utf8')).toContain(`${loopback}=access:200`);
    },
    'e2e-dry-run0=direct',
    seed,
    true,
    true,
    true,
  );
});
