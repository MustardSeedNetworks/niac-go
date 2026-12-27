import { expect, test } from '@playwright/test';
import { sidebar } from './support/sidebar';

/**
 * The password field is disabled while the password is checked, and a browser
 * takes the focus away from a disabled field. After a refusal the dialog must
 * have it back, or Escape and Tab no longer reach it (roots#792). jsdom keeps
 * the focus on a disabled field, so only a browser can show this. The refusal
 * is stubbed: a real one counts towards the lockout on the shared daemon.
 */
test('Escape and Tab still work in the update dialog after a refused password', async ({
  page,
}) => {
  const state = {
    settings: { mode: 'check', source: 'github' },
    availability: {
      checkedAt: '2026-12-15T10:00:00Z',
      running: '1.0.0',
      latest: '99.0.0',
      available: true,
      notesUrl: 'https://github.com/MustardSeedNetworks/niac-go/releases/tag/v99.0.0',
    },
    lastAttempt: null,
    cutShort: false,
    waiting: false,
    requestPending: false,
    runActive: false,
  };
  await page.route('**/api/v1/auth/scope', (route) => route.fulfill({ json: { scope: 'admin' } }));
  await page.route('**/api/v1/update', (route) => route.fulfill({ json: state }));
  const password = page.getByTestId('step-up-password');
  await page.route('**/api/v1/auth/step-up', async (route) => {
    // The focus is lost once the disabled field is drawn, so answer after that.
    await expect(password).toBeDisabled();
    await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => setTimeout(done))));
    await route.fulfill({
      status: 403,
      json: { code: 'forbidden', message: 'The password is not correct.', field: 'password' },
    });
  });
  await page.goto('/runtime');
  await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
  await page.getByTestId('settings-drawer').getByRole('tab', { name: 'About' }).click();
  const dialog = page.getByTestId('update-install-dialog');
  const refuse = async () => {
    await page.getByTestId('update-install-open').click();
    await password.fill('not the password');
    await page.keyboard.press('Enter');
    await expect(dialog).toContainText('The password is not correct.');
  };

  await refuse();
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();

  await refuse();
  await page.keyboard.press('Tab');
  await expect(dialog.locator(':focus')).toHaveCount(1);
});

/**
 * Closing a toast removes the button that had the focus. The dialog under it
 * must have the focus again, or Escape and Tab no longer reach it. The failed
 * request is held until help is open, so the toast appears over it.
 */
test('Escape and Tab still work in help after a toast over it is closed', async ({ page }) => {
  const help = page.getByRole('dialog');
  const closeToast = page.getByTestId('toast-viewport').getByRole('button').first();
  const helpWithClosedToast = async () => {
    const held = Promise.withResolvers<void>();
    await page.unrouteAll({ behavior: 'wait' });
    await page.route('**/api/v1/alerts', async (route) => {
      await held.promise;
      await route.fulfill({ status: 500, json: { error: 'The daemon is busy.' } });
    });
    await page.goto('/alerts');
    await sidebar(page).getByTestId('rail-help').click();
    await expect(help).toBeVisible();
    held.resolve();
    await closeToast.click();
    await expect(closeToast).toHaveCount(0);
  };

  await helpWithClosedToast();
  await page.keyboard.press('Tab');
  await expect(help.locator(':focus')).toHaveCount(1);

  await helpWithClosedToast();
  await page.keyboard.press('Escape');
  await expect(help).toBeHidden();
});
