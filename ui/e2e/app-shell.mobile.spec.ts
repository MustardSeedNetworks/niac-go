import { expect, test } from '@playwright/test';
import { checkLongHistoryLayout } from './support/history-layout';
import { openMobileSidebar, sidebar } from './support/sidebar';

/**
 * The narrow-viewport smoke subset.
 *
 * Runs on the two policy engines at a phone-width viewport (owner 2026-09-15:
 * everything works at 390×844). It covers the three things a viewport can
 * break that nothing else here would notice: the shell renders, the primary
 * navigation is reachable and operable, and the main journey completes.
 *
 * A viewport, not a device project: E2E_CONVENTIONS.md covers the narrow
 * layout obligation on the engines already tested and bans phone/tablet
 * presets. Before #2247 this file ran on three device projects that the
 * desktop projects ignored, and it was the reason those projects existed.
 */
test.describe('app shell on small screens', () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test('long run names preserve layout and mobile navigation', async ({ page }) => {
    await checkLongHistoryLayout(page);
  });

  test.beforeEach(async ({ page }) => {
    await page.goto('/');
    await page.waitForLoadState('domcontentloaded');
  });

  test('renders the shell without overflowing horizontally', async ({ page }) => {
    await expect(page.getByTestId('page-header-title')).toBeVisible();

    // A layout that overflows sideways is the classic mobile-only regression:
    // it looks fine on desktop, and on a phone it strands content off-screen
    // with no way to reach it.
    const overflow = await page.evaluate(() => {
      const doc = document.documentElement;
      return { scrollWidth: doc.scrollWidth, clientWidth: doc.clientWidth };
    });
    expect(
      overflow.scrollWidth,
      `page scrolls horizontally: ${overflow.scrollWidth}px of content in a ${overflow.clientWidth}px viewport`,
    ).toBeLessThanOrEqual(overflow.clientWidth + 1);
  });

  test('the menu keeps Tab inside, and Escape closes it', async ({ page }) => {
    const menu = await openMobileSidebar(page);
    for (const key of ['Shift+Tab', 'Tab', 'Tab']) {
      await page.keyboard.press(key);
      expect(await menu.evaluate((el) => el.contains(document.activeElement)), key).toBe(true);
    }
    await page.keyboard.press('Escape');
    await expect(menu).toBeHidden();
    await expect(page.getByTestId('mobile-menu-toggle')).toBeFocused();
  });

  for (const [action, drawer] of [
    ['rail-help', 'help-drawer'],
    ['rail-settings', 'settings-drawer'],
  ] as const) {
    test(`the menu closes when ${action} opens its drawer`, async ({ page }) => {
      const menu = await openMobileSidebar(page);
      await menu.getByTestId(action).click();
      await expect(page.getByTestId(drawer)).toBeVisible();
      await expect(menu).toBeHidden();
    });
  }

  test('the menu closes on browser back', async ({ page }) => {
    // Reached by a link, so going back stays in the app instead of reloading it.
    await (await openMobileSidebar(page)).getByTestId('nav-item-devices').click();
    await expect(page).toHaveURL(/\/devices$/);
    const menu = await openMobileSidebar(page);
    await page.goBack();
    await expect(page).toHaveURL(/\/$/);
    await expect(menu).toBeHidden();
  });

  test('primary navigation is reachable and operable', async ({ page }) => {
    const isPhone = (page.viewportSize()?.width ?? 0) < 1024;

    // Below the lg breakpoint the rail is replaced by a drawer behind a toggle.
    // The drawer had no test hooks at all before #1320, so nothing could open
    // it and no test could reach any mobile layout.
    const nav = isPhone ? await openMobileSidebar(page) : sidebar(page, 'desktop');

    const devices = nav.getByTestId('nav-item-devices');
    await expect(devices).toBeVisible();

    // A control covered by the drawer's overlay or pushed off a 390px layout
    // fails here and nowhere else.
    await devices.click();
    await expect(page).toHaveURL(/\/devices$/);
    await expect(page.getByTestId('page-header-title')).toBeVisible();
  });

  test('completes the main journey: dashboard to a device list', async ({ page }) => {
    const isPhone = (page.viewportSize()?.width ?? 0) < 1024;

    const nav = isPhone ? await openMobileSidebar(page) : sidebar(page, 'desktop');
    await nav.getByTestId('nav-item-runtime').click();
    await expect(page).toHaveURL(/\/runtime$/);
    await expect(page.getByTestId('page-header-title')).toBeVisible();

    const backToDevices = isPhone ? await openMobileSidebar(page) : sidebar(page, 'desktop');
    await backToDevices.getByTestId('nav-item-devices').click();
    await expect(page).toHaveURL(/\/devices$/);
    await expect(page.getByTestId('page-header-title')).toBeVisible();
  });
});
