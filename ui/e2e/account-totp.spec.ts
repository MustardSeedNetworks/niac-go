import { createHmac } from 'node:crypto';
import { expect, test } from '@playwright/test';
import { TEST_CREDENTIALS } from './helpers/auth';
import { signInAsAdministrator, withIsolatedDaemon } from './isolated-daemon';

/**
 * An administrator turns on the authenticator app in Settings, and the next
 * sign-in asks for its code. The browser carries only session cookies: the
 * E2E bearer would make the page automation, which the step-up refuses.
 */
test.use({ extraHTTPHeaders: {} });

const BASE32 = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';

/** RFC 6238 code (SHA-1, six digits, 30 s) for the step `offset` from now. */
function totpCode(secret: string, offset: number): string {
  let bits = '';
  for (const char of secret.replace(/=+$/, '').toUpperCase()) {
    bits += BASE32.indexOf(char).toString(2).padStart(5, '0');
  }
  const key = Buffer.from(bits.match(/.{8}/g)?.map((byte) => Number.parseInt(byte, 2)) ?? []);
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000) + offset));
  const mac = createHmac('sha1', key).update(counter).digest();
  const at = (mac.at(-1) ?? 0) & 0x0f;
  return String((mac.readUInt32BE(at) & 0x7fffffff) % 1_000_000).padStart(6, '0');
}

test('an administrator enrols an authenticator and signs in with its code', async ({
  page,
  context,
  request,
}) => {
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      await signInAsAdministrator(context, baseURL);
      await page.goto(`${baseURL}/runtime`);
      await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
      const drawer = page.getByTestId('settings-drawer');
      await drawer.getByRole('tab', { name: 'Account' }).click();
      await expect(page.getByTestId('account-totp-status')).toContainText('Off');

      await page.getByTestId('account-totp-set-up').click();
      await page.getByTestId('account-current-password').fill(TEST_CREDENTIALS.password);
      await page.getByTestId('account-confirm').click();
      const secret = (await page.getByTestId('account-totp-secret').textContent())?.trim() ?? '';
      expect(secret).toMatch(/^[A-Z2-7]+=*$/);

      // A wrong code is refused on the field and leaves the enrolment open.
      await page.getByTestId('account-totp-code').fill('000000');
      await page.getByTestId('account-confirm').click();
      await expect(page.getByTestId('account-totp-code')).toHaveAttribute('aria-invalid', 'true');

      // A code is accepted once, so the sign-in below uses the next step's. Both
      // stay in the server's window if a step ends before it checks them; the
      // previous step's code would not.
      await page.getByTestId('account-totp-code').fill(totpCode(secret, 0));
      await page.getByTestId('account-confirm').click();
      await expect(page.getByTestId('account-totp-status')).toContainText('On');

      await page.getByTestId('account-sign-out').click();
      await expect(page.getByTestId('login-title')).toBeVisible();
      await page.getByTestId('login-username').fill(TEST_CREDENTIALS.username);
      await page.getByTestId('login-password').fill(TEST_CREDENTIALS.password);
      await page.getByTestId('login-submit').click();

      // The password alone opens no session.
      await expect(page.getByTestId('login-totp-code')).toBeVisible();
      expect((await context.cookies()).some((c) => c.name === 'niac_access')).toBe(false);

      // One password buys one guess: a wrong code spends the challenge, so the
      // page asks for the password again.
      await page.getByTestId('login-totp-code').fill('000000');
      await page.getByTestId('login-totp-submit').click();
      await expect(page.getByTestId('login-error')).toBeVisible();
      await expect(page.getByTestId('login-totp-code')).toHaveCount(0);
      await page.getByTestId('login-password').fill(TEST_CREDENTIALS.password);
      await page.getByTestId('login-submit').click();

      await page.getByTestId('login-totp-code').fill(totpCode(secret, 1));
      await page.getByTestId('login-totp-submit').click();
      await expect(page.getByTestId('sidebar-desktop')).toBeVisible();
      await expect(page.getByTestId('login-title')).toHaveCount(0);
    },
    undefined,
    undefined,
    true,
    false,
    true,
  );
});
