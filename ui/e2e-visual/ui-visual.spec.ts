/**
 * Every story's controls and titles sit on the shared scale, and the key
 * pages match their screenshots, in both languages at desktop and phone width.
 */

import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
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
      offScale.sort((a, b) => a.localeCompare(b));
      // The ceiling: the off-scale controls niac still owes, one line each. A
      // new one fails, and so does one that is fixed until it is dropped from
      // the file, so the list only shrinks. --update-snapshots rewrites it.
      const ceilingPath = resolve(
        import.meta.dirname,
        `__screenshots__/off-scale-${lang}-${name}.json`,
      );
      if (
        test.info().config.updateSnapshots === 'all' ||
        test.info().config.updateSnapshots === 'changed'
      ) {
        // The first run comes before any screenshot has created the folder.
        mkdirSync(dirname(ceilingPath), { recursive: true });
        writeFileSync(ceilingPath, `${JSON.stringify(offScale, null, 2)}\n`);
      }
      const ceiling: string[] = existsSync(ceilingPath)
        ? JSON.parse(readFileSync(ceilingPath, 'utf8'))
        : [];
      expect(offScale).toEqual(ceiling);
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
