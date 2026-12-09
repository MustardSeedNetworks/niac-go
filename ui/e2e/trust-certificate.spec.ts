import { readFile } from 'node:fs/promises';
import { expect, request as playwrightRequest, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

/**
 * Owner decision 2026-12-09: trusting NIAC's certificate is a download the
 * browser's own computer installs, with no sudo on the NIAC host, so it works
 * from a remote browser too. Settings > Daemon offers a macOS profile and a
 * .crt, each with one sentence of steps.
 */

test('Settings downloads the certificate as a macOS profile and a .crt', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    await page.goto(`${baseURL}/runtime`);
    await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
    const drawer = page.getByTestId('settings-drawer');
    await drawer.getByRole('tab', { name: 'Daemon' }).click();
    const trust = drawer.getByTestId('trust-certificate');
    await expect(trust).toContainText('stops warning that the connection is not private');
    await expect(trust).toContainText('System Settings > Privacy & Security > Profiles');
    await expect(trust).toContainText('Trusted Root Certification Authorities');

    const profile = page.waitForEvent('download');
    await trust.getByTestId('trust-certificate-macos').click();
    const profileFile = await profile;
    expect(profileFile.suggestedFilename()).toBe('niac.mobileconfig');
    const profileText = await readFile(await profileFile.path(), 'utf8');
    expect(profileText).toContain('com.apple.security.root');

    const crt = page.waitForEvent('download');
    await trust.getByTestId('trust-certificate-crt').click();
    const crtFile = await crt;
    expect(crtFile.suggestedFilename()).toBe('niac.crt');
    expect(await readFile(await crtFile.path(), 'utf8')).toContain('-----BEGIN CERTIFICATE-----');
    await expect(trust.getByTestId('trust-certificate-error')).toHaveCount(0);
  });
});

test('the certificate downloads without signing in', async ({ request }) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    // No bearer, no cookie: the warning comes before anyone can sign in.
    const anonymous = await playwrightRequest.newContext({ ignoreHTTPSErrors: true });
    try {
      const response = await anonymous.get(`${baseURL}/api/v1/certificate?format=crt`);
      expect(response.status()).toBe(200);
      expect(response.headers()['content-disposition']).toContain('niac.crt');
      expect(await response.text()).toContain('-----BEGIN CERTIFICATE-----');
    } finally {
      await anonymous.dispose();
    }
  });
});
