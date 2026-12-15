import { expect, test } from '@playwright/test';
import { expectPageFirst } from './support/shell-layout';

/**
 * The dashboard boots in each stored theme at desktop and phone width with its
 * page header first in the frame. `expectPageFirst` measures a bounding box, so
 * it needs a real layout engine; the stored-theme-to-<html> mapping is also
 * unit-tested in src/hooks/useTheme.stored.test.ts. This spec used to write a
 * full-page screenshot and attach it per theme and width with no comparison —
 * evidence nobody asserted on, so it was dropped.
 */

for (const viewport of [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
]) {
  for (const theme of ['dark', 'light']) {
    test(`dashboard shell ${theme} at ${viewport.width}px`, async ({ page }) => {
      await page.setViewportSize(viewport);
      await page.addInitScript((value) => localStorage.setItem('niac-theme', value), theme);
      await page.goto('/');
      await expect(page).toHaveTitle('Dashboard · NIAC');
      await expectPageFirst(page);
      await expect(page.locator('html')).toHaveClass(theme === 'dark' ? /dark/ : /^(?!.*dark)/);
    });
  }
}
