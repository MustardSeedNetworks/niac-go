import {
  findHorizontalOverflow,
  measureHeaderFootprint,
} from '@mustardseednetworks/ui-shared/e2e/density';
import { expect, test } from '@playwright/test';

/**
 * Desktop clarity and density (UI-NIAC-19, niac-go#2227).
 *
 * The fleet directive "clear, concise, easy — everywhere" makes two properties
 * measurable on a wide monitor, and this spec is the ratchet for both. It is
 * the sibling of stem's `desktop-density.spec.ts` (UI-STEM-18); the two are
 * kept the same shape deliberately, so a finding in one transfers.
 *
 *   1. Content fits its container. No element scrolls sideways at 1280 or
 *      1440 px unless it declares itself a deliberate horizontal region.
 *   2. Chrome is proportionate. The page header's own footprint is held at
 *      the height the density pass left it, so a later change that loosens
 *      the page fails instead of drifting.
 *
 * The overflow walk is PER ELEMENT, never `document.scrollWidth`. A shell with
 * `overflow-hidden` clips an over-wide child, so the document measures exactly
 * the viewport width while the card is unreadable — that is how the fleet's
 * earlier "no horizontal scroll" acceptances passed on the defect
 * (support-plan UI-FLEET-2, finding 1; trellis UI-TRL-2).
 *
 * The exemptions are authored, never inferred. CSS forces `overflow-x` to
 * `auto` whenever `overflow-y` is set, so every `overflow-y` page body computes
 * as a horizontal scroller and a style-derived exemption would make the whole
 * walk vacuous (UI-FLEET-2, finding 2).
 */

const DESKTOP_WIDTHS = [1280, 1440] as const;
const VIEWPORT_HEIGHT = 900;

/** The routes in `pageRegistry.ts` that render without a prior selection. */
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

/**
 * Ceiling measured at 1440×900 after the UI-NIAC-19 density pass, chosen so
 * that the tree before it fails. Measured on `origin/main` at c77d273d, then
 * on this branch:
 *
 *   page header footprint   83 px (/ and /runtime) / 64 px (the other 13)
 *                        -> 76 px                  / 57 px
 *
 * stem landed on exactly the same two figures under UI-STEM-18, which is the
 * point: one page-title scale and one header footprint across the fleet.
 * A ratchet: tightening further is welcome, loosening needs a reason.
 */
const MAX_PAGE_HEADER_FOOTPRINT_PX = 80;

test.describe('Desktop clarity and density', () => {
  for (const width of DESKTOP_WIDTHS) {
    test(`content fits its container at ${width}px on every route`, async ({ page }) => {
      test.slow();
      await page.setViewportSize({ width, height: VIEWPORT_HEIGHT });

      const offenders: string[] = [];
      for (const route of ROUTES) {
        await page.goto(route);
        await expect(page.getByTestId('page-header-title')).toBeVisible();

        for (const overflow of await findHorizontalOverflow(page)) {
          offenders.push(
            `${route} → ${overflow.selector} (content ${overflow.scrollWidth}px in ${overflow.clientWidth}px)`,
          );
        }
      }

      expect(
        offenders,
        `no element may scroll sideways at ${width}px without data-phone-width-exempt`,
      ).toEqual([]);
    });
  }

  test('page chrome stays within its density budget at 1440px', async ({ page }, testInfo) => {
    test.slow();
    await page.setViewportSize({ width: 1440, height: VIEWPORT_HEIGHT });

    const measured: Record<string, { headerFootprint: number; documentHeight: number }> = {};
    const tooTall: string[] = [];

    for (const route of ROUTES) {
      await page.goto(route);
      await expect(page.getByTestId('page-header-title')).toBeVisible();

      // The budget is the title block (kicker, title, subtitle). The breadcrumb
      // trail above it is its own row, with the 4px that separates them.
      const density = {
        headerFootprint: await measureHeaderFootprint(page, {
          trailSelector: '[data-testid="breadcrumbs"]',
          trailGapPx: 4,
        }),
        // The full scroll height: the before/after density figure in the attachment.
        documentHeight: await page.evaluate(() => document.documentElement.scrollHeight),
      };
      measured[route] = density;

      expect(density.headerFootprint, `${route} should render a page header`).toBeGreaterThan(0);
      if (density.headerFootprint > MAX_PAGE_HEADER_FOOTPRINT_PX) {
        tooTall.push(`${route} → page header ${density.headerFootprint}px`);
      }
    }

    await testInfo.attach('density-1440.json', {
      body: JSON.stringify(measured, null, 2),
      contentType: 'application/json',
    });

    expect(
      tooTall,
      `page header must stay within ${MAX_PAGE_HEADER_FOOTPRINT_PX}px (UI-NIAC-19 ratchet)`,
    ).toEqual([]);
  });
});
