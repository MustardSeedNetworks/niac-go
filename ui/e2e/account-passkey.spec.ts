import { type BrowserContext, expect, type Page, test } from '@playwright/test';
import { TEST_CREDENTIALS } from './helpers/auth';
import { signInAsAdministrator, withIsolatedDaemon } from './isolated-daemon';

/**
 * Passkeys are bound to one origin: with no --public-origin, the daemon's
 * https://localhost on its port. The browser carries only session cookies: the
 * E2E bearer would make the page automation, which the step-up refuses.
 */
test.use({ extraHTTPHeaders: {} });

const atLocalhost = (baseURL: string) => {
  const url = new URL(baseURL);
  url.hostname = 'localhost';
  return url.origin;
};

test('a page at another address says where passkeys work and offers none', async ({
  page,
  context,
  request,
}) => {
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      const origin = atLocalhost(baseURL);
      await page.goto(`${baseURL}/`);
      await expect(page.getByTestId('login-passkey-wrong-origin')).toContainText(origin);
      await expect(page.getByTestId('login-passkey')).toHaveCount(0);

      await signInAsAdministrator(context, baseURL);
      await page.goto(`${baseURL}/runtime`);
      await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
      await page.getByTestId('settings-drawer').getByRole('tab', { name: 'Account' }).click();
      await expect(page.getByTestId('account-passkey-wrong-origin')).toContainText(origin);
      await expect(page.getByTestId('account-passkey-add')).toHaveCount(0);
    },
    undefined,
    undefined,
    true,
    false,
    true,
  );
});

/** Signs in at the daemon's passkey origin and adds a passkey in Settings. */
async function addPasskey(page: Page, context: BrowserContext, origin: string) {
  const cdp = await context.newCDPSession(page);
  await cdp.send('WebAuthn.enable');
  await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: {
      protocol: 'ctap2',
      transport: 'internal',
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
    },
  });

  await signInAsAdministrator(context, origin);
  await page.goto(`${origin}/runtime`);
  await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
  await page.getByTestId('settings-drawer').getByRole('tab', { name: 'Account' }).click();
  await page.getByTestId('account-passkey-add').click();
  await page.getByTestId('account-current-password').fill(TEST_CREDENTIALS.password);
  await page.getByTestId('account-confirm').click();
  await expect(page.getByTestId('account-success')).toBeVisible();
  await expect(page.getByTestId('account-passkeys')).toContainText('My passkey');
}

test('an administrator adds a passkey and signs in with it', async ({
  page,
  context,
  request,
  browserName,
}) => {
  test.skip(browserName !== 'chromium', 'WebKit has no virtual authenticator to answer the prompt');
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      const origin = atLocalhost(baseURL);
      await addPasskey(page, context, origin);

      await page.getByTestId('account-sign-out').click();
      await expect(page.getByTestId('login-title')).toBeVisible();
      await page.getByTestId('login-passkey').click();
      await expect(page.getByTestId('sidebar-desktop')).toBeVisible();
    },
    undefined,
    undefined,
    true,
    false,
    true,
  );
});

test('an administrator resets a forgotten password with a passkey', async ({
  page,
  context,
  request,
  browserName,
}) => {
  test.skip(browserName !== 'chromium', 'WebKit has no virtual authenticator to answer the prompt');
  const newPassword = 'violet umbrella marching sideways 7';
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      const origin = atLocalhost(baseURL);
      await addPasskey(page, context, origin);
      await page.getByTestId('account-sign-out').click();

      await page.getByTestId('login-forgot').click();
      await page.getByTestId('passkey-recovery-start').click();
      await page.getByTestId('passkey-recovery-password').fill(newPassword);
      await page.getByTestId('passkey-recovery-submit').click();
      await expect(page.getByTestId('passkey-recovery-done')).toContainText(
        '1 API token still works.',
      );
      // Recovery opens no session: the new password signs in.
      await page.getByTestId('passkey-recovery-sign-in').click();
      await page.getByTestId('login-username').fill(TEST_CREDENTIALS.username);
      await page.getByTestId('login-password').fill(newPassword);
      await page.getByTestId('login-submit').click();
      await expect(page.getByTestId('sidebar-desktop')).toBeVisible();
    },
    undefined,
    undefined,
    true,
    false,
    true,
  );
});
