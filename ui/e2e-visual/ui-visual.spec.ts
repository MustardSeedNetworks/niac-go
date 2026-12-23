/**
 * Every story's controls and titles sit on the shared scale, and the key
 * pages match their screenshots, in both languages at desktop and phone width.
 */

import {
  findOffScaleControls,
  findOffScaleTitles,
} from '@mustardseednetworks/ui-shared/e2e/controlScale';
import { expect, type Page, test } from '@playwright/test';

interface StoryIndex {
  entries: Record<string, { id: string; title: string; type: string }>;
}

/** The pages an operator builds, starts and watches a simulation on. */
const SCREENSHOT_STORIES = [
  'pages-dashboardpage--loaded',
  'pages-devicespage--loaded',
  'pages-deviceeditorpage--loaded',
  'pages-newsimulationwizardpage--loaded',
  'pages-runtimecontrolpage--loaded',
  'pages-librarywalkspage--loaded',
  'pages-alertspage--loaded',
];

const VARIANTS = ['en', 'es'].flatMap((lang) => [
  { lang, name: 'desktop', width: 1280, height: 800 },
  { lang, name: 'phone', width: 390, height: 844 },
]);

/** Just after the fixtures' timestamps, so relative times never move. */
const NOW = new Date('2026-09-07T10:05:00Z');

async function openStory(page: Page, id: string): Promise<void> {
  await page.goto(`/iframe.html?id=${id}&viewMode=story`);
  // A page story's play function waits for its reads to settle. Until it is
  // done the story may still be a skeleton.
  await page.waitForFunction(() => {
    const preview = (
      globalThis as unknown as {
        __STORYBOOK_PREVIEW__?: { currentRender?: { phase?: string } };
      }
    ).__STORYBOOK_PREVIEW__;
    return ['completed', 'finished', 'errored'].includes(preview?.currentRender?.phase ?? '');
  });
  await page.evaluate(() => document.fonts.ready);
}

for (const { lang, name, width, height } of VARIANTS) {
  test.describe(`${lang} ${name}`, () => {
    test.use({ viewport: { width, height } });

    test.beforeEach(async ({ page }) => {
      await page.clock.install({ time: NOW });
      await page.addInitScript((lng) => localStorage.setItem('niac-language', lng), lang);
    });

    test('every story keeps its controls and titles on the shared scale', async ({
      page,
      request,
    }) => {
      test.setTimeout(10 * 60_000);
      const index = (await (await request.get('/index.json')).json()) as StoryIndex;
      const stories = Object.values(index.entries).filter((e) => e.type === 'story');
      expect(stories.length).toBeGreaterThan(0);

      const offScale: string[] = [];
      for (const story of stories) {
        await openStory(page, story.id);
        for (const c of await findOffScaleControls(page)) {
          offScale.push(`${story.id}: ${c.selector} is ${c.height}px`);
        }
        for (const t of await findOffScaleTitles(page)) {
          offScale.push(`${story.id}: ${t.selector} is ${t.fontSize}/${t.fontWeight}`);
        }
      }
      expect(offScale).toEqual([]);
    });

    test('key pages match their screenshots', async ({ page }) => {
      test.setTimeout(2 * 60_000);
      for (const id of SCREENSHOT_STORIES) {
        await openStory(page, id);
        await expect(page).toHaveScreenshot(`${id}-${lang}-${name}.png`, { fullPage: true });
      }
    });
  });
}
