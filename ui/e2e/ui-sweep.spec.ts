import { type APIRequestContext, expect, type Locator, type Page, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

/**
 * Every page, every control (owner, 2026-12-09: "check to make sure all items,
 * buttons, functions etc. work").
 *
 * Each test drives an isolated daemon, idle or running the hospital pack (310
 * devices, the scenario the owner reported View Devices broken on). Pages come
 * from the rail, not a list kept here, so a page added without coverage fails
 * the count below. On each page every visible control is clicked once per kind,
 * and the guard fails the test on a page boundary, an uncaught exception, a
 * console error, or any 4xx/5xx not listed as expected.
 *
 * The crawl proves "nothing breaks"; the named tests below it prove the
 * controls the owner listed do what their label says.
 */

/** Every route in the rail. A new page fails here until the sweep covers it. */
const RAIL_PAGES = [
  'root',
  'runtime',
  'new-simulation',
  'device-config',
  'library/walks',
  'library/pcaps',
  'segments',
  'devices',
  'topology',
  'packets',
  'debug',
  'config-diff',
  'walk-validator',
  'walk-analyzer',
  'traffic',
  'alerts',
];

/**
 * Controls the crawl does not press: they end the run, sign out, delete,
 * save a file, or replace configuration. Each has its own named test or spec.
 */
const NOT_CRAWLED =
  /\b(stop|sign out|delete|remove|forget|discard|revoke|uninstall|replace|restore|export|download|install|apply|inject|start|send|save|run)\b/i;

const SIM_INTERFACE = 'e2e-dry-run0';

interface Guard {
  problems: string[];
  /** Responses a step expects to fail, matched on "<status> <METHOD> <path>". */
  allow: (pattern: RegExp) => void;
}

function guard(page: Page): Guard {
  const problems: string[] = [];
  const allowed: RegExp[] = [];
  page.on('pageerror', (error) => problems.push(`uncaught: ${error.message}`));
  page.on('console', (message) => {
    // A failed response is reported once, by the response handler below.
    if (message.type() === 'error' && !message.text().startsWith('Failed to load resource')) {
      problems.push(`console: ${message.text()}`);
    }
  });
  page.on('response', (response) => {
    if (response.status() < 400) return;
    const { pathname } = new URL(response.url());
    const line = `${response.status()} ${response.request().method()} ${pathname}`;
    if (!allowed.some((pattern) => pattern.test(line))) problems.push(`response: ${line}`);
  });
  return { problems, allow: (pattern) => allowed.push(pattern) };
}

async function expectNoBoundary(page: Page, where: string) {
  const boundary = page
    .getByTestId('page-error-boundary')
    .or(page.getByTestId('error-boundary-fallback'));
  await expect(boundary, `error boundary on ${where}`).toHaveCount(0);
}

async function startHospital(request: APIRequestContext, baseURL: string): Promise<number> {
  const packs = (await (await request.get(`${baseURL}/api/v1/scenario/packs`)).json()) as {
    id: string;
    request: { attachmentName: string };
  }[];
  const hospital = packs.find((pack) => pack.id === 'hospital');
  if (!hospital) throw new Error('the hospital pack is no longer shipped');
  const { token } = (await (await request.get(`${baseURL}/api/v1/csrf-token`)).json()) as {
    token: string;
  };
  const generated = await request.post(`${baseURL}/api/v1/scenario/generate`, {
    headers: { 'X-Csrf-Token': token },
    data: hospital.request,
  });
  expect(generated.ok(), await generated.text()).toBe(true);
  const { content } = (await generated.json()) as { content: string };
  const start = await request.post(`${baseURL}/api/v1/simulation`, {
    headers: { 'X-Csrf-Token': token },
    data: {
      interface: SIM_INTERFACE,
      attachment: hospital.request.attachmentName,
      attachmentMode: 'access',
      accessVlan: 200,
      configData: content,
    },
  });
  expect(start.ok(), await start.text()).toBe(true);
  return ((await start.json()) as { deviceCount: number }).deviceCount;
}

/** A stable name per kind of control: rows repeat one control per file or device. */
async function controlKind(control: Locator): Promise<string> {
  const testId = (await control.getAttribute('data-testid')) ?? '';
  const name = (await control.getAttribute('aria-label')) ?? (await control.textContent()) ?? '';
  return `${testId.replace(/-[^-]*\.(walk|pcap|pcapng|yaml)$/, '')}|${name
    .replace(/\S+\.(walk|pcap|pcapng|yaml)/g, 'FILE')
    .replace(/\d+/g, 'N')
    .trim()}`;
}

const CONTROLS =
  'button:visible, [role="tab"]:visible, a[href]:visible, [role="switch"]:visible, summary:visible';

/** Click each kind of control on the page once and check the page survives it. */
async function crawlPage(page: Page, path: string) {
  await page.goto(path);
  await expect(page.getByTestId('page-frame')).toBeVisible();
  await expectNoBoundary(page, `${path} load`);
  const frame = page.getByTestId('page-frame');
  const total = await frame.locator(CONTROLS).count();
  const pressed = new Set<string>();
  for (let index = 0; index < total; index++) {
    if (new URL(page.url()).pathname !== path) {
      await page.goto(path);
      await expect(page.getByTestId('page-frame')).toBeVisible();
    }
    const control = frame.locator(CONTROLS).nth(index);
    if ((await control.count()) === 0) break;
    const kind = await controlKind(control);
    if (pressed.has(kind) || NOT_CRAWLED.test(kind) || (await control.isDisabled())) continue;
    if ((await control.getAttribute('download')) !== null) continue;
    const href = await control.getAttribute('href');
    if (href && /^https?:/.test(href)) continue;
    pressed.add(kind);
    await control.click();
    await expectNoBoundary(page, `${path} after "${kind}"`);
    await page.keyboard.press('Escape');
  }
}

async function railPages(page: Page): Promise<string[]> {
  const rail = page.getByTestId('sidebar-desktop');
  await expect(rail.getByTestId('nav-item-root')).toBeVisible();
  const ids = await rail
    .locator('[data-testid^="nav-item-"]')
    .evaluateAll((items) => items.map((item) => item.getAttribute('data-testid') ?? ''));
  return ids.map((id) => id.replace(/^nav-item-/, ''));
}

const pathOf = (railId: string) => (railId === 'root' ? '/' : `/${railId}`);

for (const state of ['idle', 'running'] as const) {
  test(`every page and control works with the daemon ${state}`, async ({ page, request }) => {
    test.setTimeout(15 * 60_000);
    await withIsolatedDaemon(request, async (baseURL) => {
      if (state === 'running') await startHospital(request, baseURL);
      const watch = guard(page);
      // Replay needs a capture source the dry-run daemon does not have; the
      // Traffic page reads its status and shows the daemon's reason.
      watch.allow(/^503 GET \/api\/v1\/replay$/);
      await page.goto(`${baseURL}/`);
      expect(await railPages(page)).toEqual(RAIL_PAGES);
      for (const railId of RAIL_PAGES) {
        await crawlPage(page, `${baseURL}${pathOf(railId)}`);
      }
      expect(watch.problems).toEqual([]);
    });
  });
}

test('View Devices opens the running devices of the hospital pack', async ({ page, request }) => {
  test.setTimeout(3 * 60_000);
  await withIsolatedDaemon(request, async (baseURL) => {
    const deviceCount = await startHospital(request, baseURL);
    expect(deviceCount).toBe(310);
    const watch = guard(page);
    await page.goto(`${baseURL}/runtime`);
    await page.getByTestId('runtime-view-devices').click();
    await expect(page).toHaveURL(/\/devices$/);
    await expect(page.getByTestId('devices-card')).toBeVisible();
    await expect(page.getByTestId('config-editor-card')).toBeVisible();
    await expectNoBoundary(page, '/devices');
    expect(watch.problems).toEqual([]);
  });
});

test('the rail controls do what they say', async ({ page, request }) => {
  // Sign-out is driven by auth.e2e.ts, which signs a person in; these daemons
  // authenticate with the automation token.
  await withIsolatedDaemon(request, async (baseURL) => {
    const watch = guard(page);
    await page.goto(`${baseURL}/runtime`);
    const rail = page.getByTestId('sidebar-desktop');

    await rail.getByTestId('rail-help').click();
    await expect(page.getByTestId('help-drawer')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('help-drawer')).toBeHidden();

    await rail.getByTestId('rail-settings').click();
    const settings = page.getByTestId('settings-drawer');
    for (const tab of await settings.getByRole('tab').all()) {
      await tab.click();
      await expect(tab).toHaveAttribute('aria-selected', 'true');
      await expect(settings.getByRole('alert')).toHaveCount(0);
    }
    await page.getByTestId('settings-drawer-close').click();
    await expect(settings).toBeHidden();

    // The toggle names the side it switches to, so pressing it flips its name.
    const themeToggle = rail.getByTestId('rail-theme');
    const before = await themeToggle.getAttribute('aria-label');
    await themeToggle.click();
    await expect(themeToggle).not.toHaveAttribute('aria-label', before ?? '');

    const wide = (await rail.boundingBox())?.width ?? 0;
    await rail.getByTestId('rail-collapse').click();
    await expect.poll(async () => (await rail.boundingBox())?.width ?? 0).toBeLessThan(wide);
    await rail.getByTestId('rail-collapse').click();
    await expect.poll(async () => (await rail.boundingBox())?.width ?? 0).toBe(wide);
    expect(watch.problems).toEqual([]);
  });
});
