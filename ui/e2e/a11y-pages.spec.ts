import { axeViolations, keyboardReport } from '@mustardseednetworks/ui-shared/e2e/a11y';
import { disableAnimations } from '@mustardseednetworks/ui-shared/e2e/auth';
import { findHorizontalOverflow } from '@mustardseednetworks/ui-shared/e2e/density';
import { expect, type Page, test } from '@playwright/test';
import axe from 'axe-core';
import { startHospital } from './helpers/hospital';
import { withIsolatedDaemon } from './isolated-daemon';

/**
 * Every page passes WCAG 2.2 AA in a real browser (FR-A11Y): axe with contrast
 * in both themes, a layout that holds at 200% zoom, and every control reached
 * by Tab with a visible focus ring. Storybook checks each component alone;
 * this checks the pages an operator uses, assembled. Setup and sign-in are
 * a11y-setup.spec.ts's.
 */

const ROUTES = [
  '/',
  '/runtime',
  '/devices',
  '/segments',
  '/device-config',
  '/topology',
  '/alerts',
  '/traffic',
  '/debug',
  '/packets',
  '/config-diff',
  '/walk-validator',
  '/walk-analyzer',
  '/library/walks',
  '/library/pcaps',
] as const;

test.beforeEach(async ({ page }) => {
  await disableAnimations(page);
  await page.addInitScript({ content: axe.source });
});

async function gotoRoute(page: Page, route: string): Promise<void> {
  await page.goto(route);
  await expect(page.getByTestId('page-header-title')).toBeVisible();
  // The debug console streams, so its page never goes idle.
  if (route !== '/debug') await page.waitForLoadState('networkidle');
}

for (const colorScheme of ['light', 'dark'] as const) {
  test.describe(`${colorScheme} theme`, () => {
    test.use({ colorScheme });

    for (const route of ROUTES) {
      test(`${route} has no axe violations`, async ({ page }) => {
        await gotoRoute(page, route);
        expect(await axeViolations(page)).toEqual([]);
      });
    }

    test('the settings and help drawers have no axe violations', async ({ page }) => {
      await gotoRoute(page, '/');
      await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
      const drawer = page.getByTestId('settings-drawer');
      await expect(drawer).toBeVisible();
      for (const tab of await drawer.getByRole('tab').all()) {
        await tab.click();
        expect(await axeViolations(page), (await tab.textContent()) ?? undefined).toEqual([]);
      }
      await page.keyboard.press('Escape');
      await expect(drawer).toBeHidden();
      await page.getByTestId('page-header-help-button').click();
      await expect(page.getByTestId('help-drawer')).toBeVisible();
      expect(await axeViolations(page)).toEqual([]);
    });
  });
}

test('the pages of a running network have no axe violations', async ({ page, request }) => {
  test.setTimeout(3 * 60_000);
  await withIsolatedDaemon(request, async (baseURL) => {
    await startHospital(request, baseURL);
    for (const route of ['/runtime', '/devices', '/segments', '/topology', '/alerts']) {
      await page.goto(`${baseURL}${route}`);
      await expect(page.getByTestId('page-header-title')).toBeVisible();
      expect(await axeViolations(page), route).toEqual([]);
    }
  });
});

test('a comparison of two files with long lines has no axe violations', async ({ page }) => {
  await gotoRoute(page, '/config-diff');
  const network = (name: string) => ({
    name: `${name}.yaml`,
    mimeType: 'application/yaml',
    buffer: Buffer.from(`devices:\n  - name: ${name.repeat(40)}\n`),
  });
  await page.locator('input[type="file"]').first().setInputFiles(network('before'));
  await page.locator('input[type="file"]').last().setInputFiles(network('after'));
  await expect(page.getByRole('group', { name: 'Original File' }).first()).toBeVisible();
  expect(await axeViolations(page)).toEqual([]);
});

test.describe('200% zoom', () => {
  // Browser zoom halves the CSS viewport: this is a 1280×800 window at 200%.
  test.use({ viewport: { width: 640, height: 400 } });

  for (const route of ROUTES) {
    test(`${route} clips nothing`, async ({ page }) => {
      await gotoRoute(page, route);
      expect(await findHorizontalOverflow(page)).toEqual([]);
    });
  }
});

test.describe('keyboard', () => {
  test.skip(({ browserName }) => browserName === 'webkit', 'Safari tabs to links only by setting');

  for (const route of ROUTES) {
    test(`${route} reaches every control with a visible focus ring`, async ({ page }) => {
      // Each log line has a copy button, so the log must not grow during the
      // walk: the page gets one line, and its reconnects get no answer.
      let answered = false;
      await page.route('**/api/v1/stream/logs', async (stream) => {
        if (answered) return;
        answered = true;
        await stream.fulfill({
          contentType: 'text/event-stream',
          body: 'data: {"level":"info","message":"one line"}\n\n',
        });
      });
      await gotoRoute(page, route);
      if (route === '/debug') await expect(page.getByText('one line')).toBeVisible();
      const { reached, ...problems } = await keyboardReport(page);
      expect(problems).toEqual({ withoutRing: [], unreached: [] });
      expect(reached).toBeGreaterThan(5);
    });
  }
});
