import { readFile } from 'node:fs/promises';
import { isSetupStatus } from '@mustardseednetworks/auth-ui/firstrun';
import { axeViolations, tabTo } from '@mustardseednetworks/ui-shared/e2e/a11y';
import { disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { expect, test } from '@playwright/test';
import axe from 'axe-core';
import { withIsolatedDaemon } from './isolated-daemon';

/**
 * First-run setup with no pointer, and axe on each of its steps and on sign-in
 * (FR-A11Y). The browser carries no credential, as a new operator's does not.
 */
test.use({ extraHTTPHeaders: {}, storageState: { cookies: [], origins: [] } });

test('sets NIAC up from the keyboard alone', async ({ page, request, browserName }) => {
  test.skip(browserName === 'webkit', 'Safari tabs to buttons only by setting');
  await disableAnimations(page);
  await page.addInitScript({ content: axe.source });
  await withIsolatedDaemon(request, async (baseURL) => {
    await page.goto(`${baseURL}/`);
    const status: unknown = await (await page.request.get(`${baseURL}/api/v1/setup/status`)).json();
    if (!isSetupStatus(status) || !status.setupCodeStep) throw new Error('no setup code step');
    const code = (await readFile(status.setupCodeStep.file, 'utf8')).trim();

    const control = (id: string) => page.getByTestId(id);
    await tabTo(page, control('setup-code'));
    await page.keyboard.type(code);
    await tabTo(page, control('setup-password'));
    await page.keyboard.type(`${crypto.randomUUID()}-Aa1`);
    expect(await axeViolations(page), 'account').toEqual([]);
    await tabTo(page, control('setup-continue'));
    await page.keyboard.press('Enter');

    // Arrow keys move the choice within the radio group.
    await tabTo(page, control('setup-updates-on'));
    await page.keyboard.press('ArrowDown');
    await expect(control('setup-updates-off')).toBeChecked();
    expect(await axeViolations(page), 'updates').toEqual([]);
    await tabTo(page, control('setup-submit'));
    await page.keyboard.press('Enter');

    await expect(control('setup-secure-skip')).toBeVisible({ timeout: 30_000 });
    expect(await axeViolations(page), 'secure').toEqual([]);
    await tabTo(page, control('setup-secure-skip'));
    await page.keyboard.press('Enter');

    await expect(control('setup-readiness-continue')).toBeVisible();
    expect(await axeViolations(page), 'readiness').toEqual([]);
    await tabTo(page, control('setup-readiness-continue'));
    await page.keyboard.press('Enter');

    await expect(control('page-header-title')).toBeVisible();
    await tabTo(page, control('sidebar-desktop').getByTestId('rail-sign-out'));
    await page.keyboard.press('Enter');
    await expect(control('login-title')).toBeVisible();
    for (const colorScheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme });
      expect(await axeViolations(page), `sign-in, ${colorScheme}`).toEqual([]);
    }
  });
});
