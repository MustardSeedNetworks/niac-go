import { expect, test } from '@playwright/test';
import { sidebar } from './support/sidebar';

/**
 * Tooltip keyboard: the 390px fit. The tooltips themselves (named controls,
 * descriptions by hover and focus, Escape, the read-only reason, the collapsed
 * rail's labels, Help's tooltip clearing on activation) are Vitest:
 * pages/WalkAnalyzerPage.tooltip.test.tsx,
 * components/debug/DebugLevelControl.tooltip.test.tsx,
 * components/simulation/ConfigPicker.tooltip.test.tsx, App.rail.test.tsx and
 * App.drawers.test.tsx; placement inside the viewport is
 * shared/Tooltip.test.tsx. What stays needs a real layout engine.
 */

test.beforeEach(async ({ page }) => {
  await page.route('**/api/v1/auth/scope', (route) => route.fulfill({ json: { scope: 'admin' } }));
  await page.route('**/api/v1/simulation', (route) =>
    route.fulfill({ json: { running: false, interface: '', deviceCount: 0 } }),
  );
});

test('the scenario list and Help fit at 390px', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/runtime');
  // A local file is picked from the scenario list folded under the Start panel.
  await page.getByTestId('runtime-browse-scenarios').locator('summary').click();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.getByTestId('mobile-menu-toggle').click();
  await sidebar(page, 'mobile').getByTestId('rail-help').click();
  const drawer = page.getByTestId('help-drawer');
  await expect(drawer).toBeInViewport({ ratio: 1 });
  const drawerBounds = await drawer.boundingBox();
  expect(drawerBounds).not.toBeNull();
  expect(drawerBounds?.x).toBeGreaterThanOrEqual(0);
  expect((drawerBounds?.x ?? 0) + (drawerBounds?.width ?? 0)).toBeLessThanOrEqual(390);
  await expect(page.getByTestId('help-drawer-close')).toBeInViewport();
  await page.screenshot({ path: test.info().outputPath('tooltip-390.png') });
  await page.getByTestId('help-drawer-close').click();
  await expect(drawer).toBeHidden();
});
