import { expect, type Locator, type Page, test } from '@playwright/test';
import { chooseSession, openMobileSidebar } from './support/sidebar';

/**
 * Shell top: what only a real browser can judge. The theme, scenario switcher,
 * connection status and the phone drawer's contents are asserted in Vitest
 * (App.rail.test.tsx); what stays here is the real Tab order through the page,
 * control sizes and containment inside the rail, and the native `color-scheme`
 * the stylesheet sets.
 */

async function tabTo(page: Page, target: Locator): Promise<void> {
  await expect(target).toBeVisible();
  for (let step = 0; step < 60; step += 1) {
    await page.keyboard.press('Tab');
    if (await target.evaluate((node) => node === document.activeElement)) break;
  }
  await expect(target).toBeFocused();
  await expect(target).toBeInViewport({ ratio: 1 });
}

/**
 * 40 is the shared footer's `h-10`, in both rail states. The footer's buttons
 * share its width, so that is held to the WCAG 2.5.8 floor.
 */
async function expectControlFits(control: Locator, minHeight = 40): Promise<void> {
  const bounds = await control.evaluate((node) => {
    const box = node.getBoundingClientRect();
    const rail = node.closest('aside')?.getBoundingClientRect();
    return {
      width: box.width,
      height: box.height,
      contained: !!rail && box.left >= rail.left && box.right <= rail.right,
    };
  });
  expect(bounds.width).toBeGreaterThanOrEqual(24);
  expect(bounds.height).toBeGreaterThanOrEqual(minHeight);
  expect(bounds.contained).toBe(true);
}

test.beforeEach(async ({ page }) => {
  await page.route('**/api/v1/simulation', (route) =>
    route.fulfill({
      json: {
        running: true,
        sessionId: 'hospital',
        deviceCount: 0,
        uptimeSeconds: 1,
        sessions: ['hospital', 'warehouse'].map((sessionId) => ({
          running: true,
          sessionId,
          deviceCount: 0,
          uptimeSeconds: 1,
        })),
      },
    }),
  );
  await page.route('**/api/v1/sessions/*/**', (route) => route.fulfill({ json: [] }));
  // The switcher shows when the machine has another product; with it, the
  // footer is at its fullest.
  await page.route('**/api/v1/fleet/siblings', (route) =>
    route.fulfill({
      json: {
        siblings: [{ product: 'stem', displayName: 'Stem', port: 8444, version: 'v1.0.0' }],
      },
    }),
  );
});

test('the theme sets the native color-scheme, so select and scrollbars follow it', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/devices');
  const rail = page.getByTestId('sidebar-desktop');
  await rail.getByTestId('rail-settings').click();
  const drawer = page.getByTestId('settings-drawer');
  await drawer.getByRole('tab', { name: 'Appearance', exact: true }).click();
  await drawer.getByRole('radio', { name: 'Light', exact: true }).check({ force: true });
  await page.getByTestId('settings-drawer-close').click();
  await expect(page.locator('html')).toHaveCSS('color-scheme', 'light');
  await rail.getByTestId('rail-theme').click();
  // Native controls (select, scrollbars) follow color-scheme, not the tokens.
  await expect(page.locator('html')).toHaveCSS('color-scheme', 'dark');
});

for (const collapsed of [false, true]) {
  test(`desktop rail controls are keyboard reachable and fit, collapsed=${collapsed}`, async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.addInitScript(
      (value) => localStorage.setItem('msn-rail-collapsed', String(value)),
      collapsed,
    );
    await page.goto('/devices');
    await expect(page.getByTestId('page-header-title')).toBeVisible();
    const rail = page.getByTestId('sidebar-desktop');
    await expect(rail.getByTestId('rail-status')).toBeVisible();
    const switcher = rail.getByTestId('rail-product-slot');
    await tabTo(page, switcher);
    await expectControlFits(switcher);
    const theme = rail.getByTestId('rail-theme');
    await tabTo(page, theme);
    await expectControlFits(theme);
    // Activating it dismisses its tooltip, which would otherwise cover the
    // scenario switcher the flow clicks next.
    await page.keyboard.press('Enter');
    if (collapsed) {
      await tabTo(page, rail.getByTestId('rail-collapse'));
      await page.keyboard.press('Enter');
    }
    await chooseSession(rail, 'warehouse');
    await expect(rail).toHaveJSProperty(
      'scrollWidth',
      await rail.evaluate((node) => node.clientWidth),
    );
  });
}

test('phone drawer keeps its controls reachable after the desktop rail collapsed', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.addInitScript(() => localStorage.setItem('msn-rail-collapsed', 'true'));
  await page.goto('/devices');
  await page.setViewportSize({ width: 390, height: 844 });
  const rail = await openMobileSidebar(page);
  await tabTo(page, rail.getByTestId('rail-product-slot'));
  await tabTo(page, rail.getByTestId('rail-theme'));
});
