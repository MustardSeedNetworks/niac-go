import {
  expectNoClippedText,
  expectNoHorizontalScroll,
  setLanguage,
} from '@mustardseednetworks/ui-shared/e2e/languageLayout';
import { test } from '@playwright/test';

/**
 * Language layout sanity (ES overflow detection)
 *
 * Spanish UI strings run on average ~30% longer than English. The
 * unit tests, key-resolution tests, and language-switch.spec only
 * verify that ES text RENDERS — they don't catch when "Inyección de
 * errores" overflows a button sized for "Error Injection", or when
 * "Verificaciones de salud" clips the column header.
 *
 * This spec exercises a small fixed set of high-traffic views in ES
 * and asserts that key text containers don't overflow their parents
 * (causing clipping, mid-word wrap, or horizontal scrollbars). It's
 * an alternative to full visual-regression snapshots — much lighter
 * to maintain (no per-route PNG baselines that bit-rot on CSS
 * tweaks) and catches the specific class of bug that ES introduces.
 *
 * For full pixel-diff regression we'd need:
 * - `expect(page).toHaveScreenshot()` calls + per-route .png
 *   baselines committed to the repo
 * - `playwright test --update-snapshots` workflow in CI
 * - Snapshot storage for the inevitable churn as components evolve
 *
 * That's queued for a separate workstream when the UI shape settles
 * past the current rapid-iteration phase.
 */

const LOCAL_STORAGE_KEY = 'niac-language';

test.describe('Language layout sanity', () => {
  for (const lang of ['en', 'es'] as const) {
    test.describe(`${lang.toUpperCase()} dashboard`, () => {
      test.beforeEach(async ({ page }) => {
        await setLanguage(page, LOCAL_STORAGE_KEY, lang);
        await page.goto('/');
        await page.waitForLoadState('domcontentloaded');
      });

      test('no horizontal scrollbar on dashboard', async ({ page }) => {
        await expectNoHorizontalScroll(page);
      });

      test("sidebar nav labels don't get clipped", async ({ page }) => {
        // Nav labels are the highest-risk surface for ES overflow:
        // "Fix SNMP walks" → "Corregir walks de SNMP" (~45% wider),
        // "Walks" → "Recorridos" (~70% wider).
        await expectNoClippedText(page, 'nav a, aside a, [role="navigation"] a');
      });

      test("page header h1/h2 don't get clipped", async ({ page }) => {
        await expectNoClippedText(page, 'h1, h2');
      });
    });
  }
});
