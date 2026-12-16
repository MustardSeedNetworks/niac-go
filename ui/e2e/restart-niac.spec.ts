import { type APIRequestContext, expect, test } from '@playwright/test';
import { TEST_CREDENTIALS } from './helpers/auth';
import { signInAsAdministrator, withIsolatedDaemon } from './isolated-daemon';

/**
 * Owner decision 2026-12-09: an administrator restarts NIAC from Settings,
 * confirmed with the password. The daemon re-executes itself in place, so the
 * process ID does not change (the service manager counts no restart), every
 * session ends, and the browser waits for NIAC and then shows sign-in.
 *
 * The browser carries only what a person's browser does, the session cookies:
 * the E2E bearer would stand in for an expired access cookie and turn the
 * page into automation, which the step-up rightly refuses.
 */
test.use({ extraHTTPHeaders: {} });

async function startedAt(request: APIRequestContext, baseURL: string): Promise<string> {
  const body = (await (await request.get(`${baseURL}/__version`)).json()) as { startedAt: string };
  return body.startedAt;
}

test('an administrator restarts NIAC in place and is sent to sign in', async ({
  page,
  context,
  request,
}) => {
  test.skip(process.platform === 'win32', 'Windows restarts inside the service, not by exec');
  await withIsolatedDaemon(
    request,
    async (baseURL, _restart, pid) => {
      await signInAsAdministrator(context, baseURL);
      const before = await startedAt(request, baseURL);
      const pidBefore = pid();

      await page.goto(`${baseURL}/runtime`);
      await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
      const drawer = page.getByTestId('settings-drawer');
      await drawer.getByRole('tab', { name: 'Daemon' }).click();
      await drawer.getByTestId('restart-niac-open').click();

      const dialog = page.getByTestId('restart-niac-dialog');
      await expect(dialog).toContainText('Restarting signs everyone out, including you.');
      await page.getByTestId('step-up-password').fill('not the password at all');
      await page.getByTestId('restart-niac-confirm').click();
      // The refusal is shown on the password field, not as a failed action.
      await expect(page.getByTestId('step-up-password')).toHaveAccessibleDescription(
        /That password is not correct\./,
      );
      await expect(page.getByTestId('restart-niac-error')).toHaveCount(0);
      expect(await startedAt(request, baseURL)).toBe(before);

      await page.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
      await page.getByTestId('restart-niac-confirm').click();

      await expect(page.getByTestId('login-title')).toBeVisible({ timeout: 60_000 });
      await expect(page.getByTestId('login-notice')).toContainText(
        'NIAC restarted. Sign in again to continue.',
      );
      expect(await startedAt(request, baseURL)).not.toBe(before);
      expect(pid(), 'the restart re-executed in place').toBe(pidBefore);

      // The old session ended with the old process; signing in again works.
      await page.getByTestId('login-username').fill(TEST_CREDENTIALS.username);
      await page.getByTestId('login-password').fill(TEST_CREDENTIALS.password);
      await page.getByTestId('login-submit').click();
      await expect(page.getByTestId('sidebar-desktop')).toBeVisible();
    },
    'e2e-dry-run0=direct',
    undefined,
    true,
    false,
    true,
  );
});

test('a restart whose answer is lost on the way back still ends at sign-in', async ({
  page,
  context,
  request,
}) => {
  test.skip(process.platform === 'win32', 'Windows restarts inside the service, not by exec');
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      await signInAsAdministrator(context, baseURL);
      const before = await startedAt(request, baseURL);

      // NIAC accepts the restart, then the connection closes before the 202
      // reaches the browser: the same thing a fast re-exec does.
      await page.route('**/api/v1/service/restart', async (route) => {
        const response = await route.fetch();
        expect(response.status()).toBe(202);
        await route.abort('connectionreset');
      });

      await page.goto(`${baseURL}/runtime`);
      await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
      const drawer = page.getByTestId('settings-drawer');
      await drawer.getByRole('tab', { name: 'Daemon' }).click();
      await drawer.getByTestId('restart-niac-open').click();
      await page.getByTestId('step-up-password').fill(TEST_CREDENTIALS.password);
      await page.getByTestId('restart-niac-confirm').click();

      await expect(page.getByTestId('login-title')).toBeVisible({ timeout: 60_000 });
      await expect(page.getByTestId('login-notice')).toContainText(
        'NIAC restarted. Sign in again to continue.',
      );
      expect(await startedAt(request, baseURL)).not.toBe(before);
    },
    'e2e-dry-run0=direct',
    undefined,
    true,
    false,
    true,
  );
});
