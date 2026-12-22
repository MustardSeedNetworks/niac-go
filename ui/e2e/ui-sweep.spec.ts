import { type APIRequestContext, expect, type Locator, type Page, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

/**
 * Every page, every control (owner, 2026-12-09: "check to make sure all items,
 * buttons, functions etc. work").
 *
 * Each test drives an isolated daemon, idle or running the hospital pack (310
 * devices or more, the scenario the owner reported View Devices broken on). Pages come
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
  'topology',
  'devices',
  'alerts',
  'packets',
  'debug',
  'segments',
  'traffic',
  'new-simulation',
  'device-config',
  'library/walks',
  'library/pcaps',
  'config-diff',
  'walk-validator',
  'walk-analyzer',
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
  /** Uncaught errors a page is known to report, matched on the message. */
  tolerate: (pattern: RegExp) => void;
  /** Responses a step expects to fail, matched on "<status> <METHOD> <path>". */
  allow: (pattern: RegExp) => void;
}

function guard(page: Page): Guard {
  const problems: string[] = [];
  const allowed: RegExp[] = [];
  const tolerated: RegExp[] = [];
  const where = () => new URL(page.url()).pathname;
  page.on('pageerror', (error) => {
    if (!tolerated.some((pattern) => pattern.test(error.message))) {
      problems.push(`uncaught on ${where()}: ${error.message}`);
    }
  });
  page.on('console', (message) => {
    // A failed response is reported once, by the response handler below.
    if (message.type() === 'error' && !message.text().startsWith('Failed to load resource')) {
      problems.push(`console on ${where()}: ${message.text()}`);
    }
  });
  page.on('response', (response) => {
    if (response.status() < 400) return;
    const { pathname } = new URL(response.url());
    const line = `${response.status()} ${response.request().method()} ${pathname}`;
    if (!allowed.some((pattern) => pattern.test(line))) problems.push(`response: ${line}`);
  });
  return {
    problems,
    allow: (pattern) => allowed.push(pattern),
    tolerate: (pattern) => tolerated.push(pattern),
  };
}

async function expectNoBoundary(page: Page, where: string) {
  const boundary = page
    .getByTestId('page-error-boundary')
    .or(page.getByTestId('page-error-boundary-fallback'))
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

/**
 * A stable name per kind of control: rows repeat one control per file or
 * device, so a hostname, file name or number does not make a new kind. Null
 * when the control went away while it was being read (a list re-rendered).
 */
async function controlKind(control: Locator): Promise<string | null> {
  try {
    const testId = (await control.getAttribute('data-testid', { timeout: 2000 })) ?? '';
    const name =
      (await control.getAttribute('aria-label', { timeout: 2000 })) ??
      (await control.textContent({ timeout: 2000 })) ??
      '';
    const generic = (text: string) =>
      text
        .replace(/\S+\.(walk|pcap|pcapng|yaml)/g, 'FILE')
        .replace(/\b[A-Z][A-Z0-9]*(-[A-Z0-9]+)+\b/g, 'HOST')
        .replace(/\d+/g, 'N')
        .trim();
    return `${generic(testId)}|${generic(name)}`;
  } catch {
    return null;
  }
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
  const pathname = new URL(path).pathname;
  const pressed = new Set<string>();
  for (let index = 0; index < total; index++) {
    if (new URL(page.url()).pathname !== pathname) {
      await page.goto(path);
      await expect(page.getByTestId('page-frame')).toBeVisible();
    }
    const control = frame.locator(CONTROLS).nth(index);
    if ((await control.count()) === 0) break;
    const kind = await controlKind(control);
    if (kind === null) continue;
    if (
      pressed.has(kind) ||
      NOT_CRAWLED.test(kind) ||
      (await control.isDisabled({ timeout: 2000 }))
    )
      continue;
    if ((await control.getAttribute('download', { timeout: 2000 })) !== null) continue;
    const href = await control.getAttribute('href', { timeout: 2000 });
    if (href && /^https?:/.test(href)) continue;
    pressed.add(kind);
    await control.click({ timeout: 10_000 });
    await expectNoBoundary(page, `${path} after "${kind}"`);
    await page.keyboard.press('Escape');
  }
}

async function railPages(page: Page): Promise<string[]> {
  const rail = page.getByTestId('sidebar-desktop');
  await expect(rail.getByTestId('nav-item-root')).toBeVisible();
  // A collapsible group lists its pages only once opened.
  for (const toggle of await rail.locator('[data-testid^="nav-group-toggle-"]').all()) {
    if ((await toggle.getAttribute('aria-expanded')) === 'false') await toggle.click();
  }
  const ids = await rail
    .locator('[data-testid^="nav-item-"]')
    .evaluateAll((items) => items.map((item) => item.getAttribute('data-testid') ?? ''));
  return ids.map((id) => id.replace(/^nav-item-/, ''));
}

const pathOf = (railId: string) => (railId === 'root' ? '/' : `/${railId}`);

test('the rail lists exactly the pages this sweep covers', async ({ page, request }) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    await page.goto(`${baseURL}/`);
    expect(await railPages(page)).toEqual(RAIL_PAGES);
  });
});

for (const state of ['idle', 'running'] as const) {
  test.describe(`with the daemon ${state}`, () => {
    for (const railId of RAIL_PAGES) {
      test(`every control on ${pathOf(railId)} works`, async ({ page, request }) => {
        test.setTimeout(5 * 60_000);
        await withIsolatedDaemon(request, async (baseURL) => {
          if (state === 'running') await startHospital(request, baseURL);
          const watch = guard(page);
          // Replay needs a capture source the dry-run daemon does not have;
          // the Traffic page reads its status and shows the daemon's reason.
          watch.allow(/^503 GET \/api\/v1\/replay$/);
          // WebKit reports xyflow's node measuring, while hundreds of nodes
          // mount, as a ResizeObserver loop: the spec's notice that a resize
          // was delivered a frame later, not a failure. Nothing on the page
          // changes; any other uncaught error still fails.
          if (railId === 'topology') {
            watch.tolerate(/^ResizeObserver loop completed with undelivered notifications\.$/);
          }
          await crawlPage(page, `${baseURL}${pathOf(railId)}`);
          expect(watch.problems).toEqual([]);
        });
      });
    }
  });
}

test('View Devices opens the running devices of the hospital pack', async ({ page, request }) => {
  test.setTimeout(3 * 60_000);
  await withIsolatedDaemon(request, async (baseURL) => {
    const deviceCount = await startHospital(request, baseURL);
    // The owner's report was on the full pack (310 devices then, more as it grows).
    expect(deviceCount).toBeGreaterThan(300);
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
    // Settings shows readiness, and a daemon with no configuration loaded answers 503.
    watch.allow(/^503 GET \/health\/ready$/);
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

test('the running Simulation page downloads its YAML, sets the debug level and stops', async ({
  page,
  request,
}) => {
  test.setTimeout(3 * 60_000);
  await withIsolatedDaemon(request, async (baseURL) => {
    await startHospital(request, baseURL);
    const watch = guard(page);
    await page.goto(`${baseURL}/runtime`);

    const download = page.waitForEvent('download');
    await page.getByTestId('runtime-download-yaml').click();
    const yaml = await (await download).createReadStream();
    let content = '';
    for await (const chunk of yaml) content += chunk;
    expect(content).toContain('MED-ACC-SW01');

    // The level lives on Logs; it applies to the running stack only.
    await page.goto(`${baseURL}/debug`);
    await page.getByTestId('debug-level-toggle').click();
    // The radio is visually hidden; the operator presses its label.
    await page.getByTestId('debug-level-control').getByText('Trace', { exact: true }).click();
    await expect(page.getByTestId('debug-level-trace')).toBeChecked();
    await expect
      .poll(async () => {
        const level = await request.get(`${baseURL}/api/v1/debug/level`);
        return ((await level.json()) as { level: string }).level;
      })
      .toBe('trace');

    await page.goto(`${baseURL}/runtime`);
    await page.getByTestId('runtime-stop').click();
    await page.getByRole('dialog').getByRole('button', { name: 'Stop', exact: true }).click();
    await expect(page.getByTestId('status-rollup')).toHaveAttribute('data-state', 'idle');
    const status = await request.get(`${baseURL}/api/v1/simulation`);
    expect(((await status.json()) as { running: boolean }).running).toBe(false);
    expect(watch.problems).toEqual([]);
  });
});
