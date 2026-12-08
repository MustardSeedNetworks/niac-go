import { mkdir, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { expect, type Locator, type Page, type Route, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

/**
 * Every primary action says why it failed, beside the control, until what it
 * was about changes (ADR 0006). Each case drives the real page and makes the
 * daemon refuse one request with a route interception, because the failures
 * under test (a busy session, a forbidden stop) cannot be produced on demand
 * against a healthy daemon. The two body shapes the daemon answers in, the
 * legacy `{error, details[{field, issue}]}` and apierr's `{code,
 * details[{field, reason}]}`, must render the same.
 */

const legacyBody = (message: string, hint: string, requestId: string) => ({
  error: 'precondition',
  message,
  hint,
  details: [
    { field: 'interface', issue: 'is busy' },
    { field: 'attachment', issue: 'is not approved' },
  ],
  requestId,
});

const apierrBody = (message: string, hint: string, requestId: string) => ({
  code: 'precondition',
  message,
  hint,
  details: [
    { field: 'interface', reason: 'is busy' },
    { field: 'attachment', reason: 'is not approved' },
  ],
  requestId,
});

const shapes = [
  { name: 'legacy body', body: legacyBody },
  { name: 'apierr body', body: apierrBody },
] as const;

function refuse(route: Route, status: number, body: unknown) {
  return route.fulfill({
    status,
    contentType: 'application/json',
    body: JSON.stringify(body),
  });
}

/** Message, both findings, the next step and the request ID, all on screen. */
async function expectFullFailure(failure: Locator, message: string, hint: string, id: string) {
  await expect(failure).toBeVisible();
  await expect(failure).toContainText(message);
  await expect(failure.getByTestId('action-error-details')).toContainText('interface is busy');
  await expect(failure.getByTestId('action-error-details')).toContainText(
    'attachment is not approved',
  );
  await expect(failure.getByTestId('action-error-hint')).toContainText(hint);
  await expect(failure.getByTestId('action-error-request-id')).toHaveText(id);
  await expect(failure.getByTestId('action-error-copy')).toBeVisible();
}

const basicNetwork = (page: Page) =>
  page
    .getByTestId('config-item-saved:basic-network')
    .getByRole('button', { name: 'Select', exact: true })
    .click();

async function startable(page: Page) {
  await page.getByTestId('runtime-interface').selectOption('e2e-dry-run0');
  await basicNetwork(page);
  await page.getByTestId('runtime-prepare').click();
  await expect(page.getByTestId('wizard-preflight-check')).toBeEnabled();
  await page.getByTestId('wizard-preflight-check').click();
  await expect(page.getByTestId('wizard-preflight-start')).toBeEnabled();
}

for (const { name, body } of shapes) {
  test.describe(`failed actions render inline (${name})`, () => {
    test('Start keeps its refusal beside the button until the binding changes', async ({
      page,
      request,
    }) => {
      await withIsolatedDaemon(request, async (baseURL) => {
        await page.route('**/api/v1/simulation', (route) =>
          route.request().method() === 'POST'
            ? refuse(
                route,
                422,
                body(
                  'The interface is busy.',
                  'Stop the other capture, then start again.',
                  'REQ-START',
                ),
              )
            : route.continue(),
        );
        await page.goto(`${baseURL}/runtime`);
        await startable(page);

        await page.getByTestId('wizard-preflight-start').click();

        await expectFullFailure(
          page.getByTestId('start-error'),
          'The interface is busy.',
          'Stop the other capture',
          'REQ-START',
        );
        // No toast stands in for it.
        await expect(
          page.getByRole('status').filter({ hasText: 'The interface is busy' }),
        ).toHaveCount(0);

        await page.getByTestId('wizard-attachment-mode').selectOption({ index: 0 });
        await expect(page.getByTestId('start-error')).toHaveCount(0);
      });
    });

    test('Stop says why the daemon refused and offers to try again', async ({ page, request }) => {
      await withIsolatedDaemon(request, async (baseURL) => {
        await page.goto(`${baseURL}/runtime`);
        await startable(page);
        await page.getByTestId('wizard-preflight-start').click();
        await expect(page.getByTestId('running-simulation-card')).toBeVisible();

        let refused = true;
        await page.route('**/api/v1/simulation**', (route) =>
          route.request().method() === 'DELETE' && refused
            ? refuse(
                route,
                409,
                body('The session is busy.', 'Wait, then stop it again.', 'REQ-STOP'),
              )
            : route.continue(),
        );
        await page.getByTestId('runtime-stop').click();
        await page.getByRole('dialog').getByRole('button', { name: 'Stop', exact: true }).click();

        await expectFullFailure(
          page.getByTestId('runtime-stop-error'),
          'The session is busy.',
          'Wait, then stop it again.',
          'REQ-STOP',
        );

        refused = false;
        await page.getByTestId('action-error-retry').click();
        await page.getByRole('dialog').getByRole('button', { name: 'Stop', exact: true }).click();
        await expect(page.getByTestId('running-simulation-card')).toHaveCount(0);
        await expect(page.getByTestId('runtime-stop-error')).toHaveCount(0);
      });
    });

    test('importing a Java DSL file lists what the daemon found wrong', async ({ page }) => {
      await page.route('**/api/v1/config/import', (route) =>
        refuse(
          route,
          400,
          body(
            'The Java DSL could not be converted.',
            'Fix the lines and upload again.',
            'REQ-IMPORT',
          ),
        ),
      );
      await page.goto('/runtime');
      await expect(page.getByTestId('config-upload')).toBeAttached();

      await page.getByTestId('config-upload').setInputFiles({
        name: 'lab.cfg',
        mimeType: 'text/plain',
        buffer: Buffer.from('device r1 {\n  type switch\n}\n'),
      });

      await expectFullFailure(
        page.getByTestId('config-convert-error'),
        'The Java DSL could not be converted.',
        'Fix the lines',
        'REQ-IMPORT',
      );
    });

    test('installing a content bundle shows the refusal beside Install', async ({ page }) => {
      await page.route('**/api/v1/library/install', (route) =>
        refuse(
          route,
          400,
          body('The bundle is corrupt.', 'Rebuild it and try again.', 'REQ-BUNDLE'),
        ),
      );
      await page.goto('/library/walks');

      await page.getByTestId('content-bundle-file-input').setInputFiles({
        name: 'bundle.tar.gz',
        mimeType: 'application/gzip',
        buffer: Buffer.from('not really a bundle'),
      });
      await page.getByTestId('content-bundle-install').click();

      await expectFullFailure(
        page.getByTestId('content-bundle-install-error'),
        'The bundle is corrupt.',
        'Rebuild it',
        'REQ-BUNDLE',
      );
    });

    test('saving a device shows the refusal and clears it on the next edit', async ({
      page,
      request,
    }) => {
      await withIsolatedDaemon(request, async (baseURL) => {
        // The editor works on the loaded scenario, so one has to be running.
        await page.goto(`${baseURL}/runtime`);
        await startable(page);
        await page.getByTestId('wizard-preflight-start').click();
        await expect(page.getByTestId('running-simulation-card')).toBeVisible();

        await page.route('**/api/v1/config/devices', (route) =>
          route.request().method() === 'POST'
            ? refuse(
                route,
                400,
                body('The device was refused.', 'Change the name and save again.', 'REQ-SAVE'),
              )
            : route.continue(),
        );
        await page.goto(`${baseURL}/device-config/new`);
        await page.getByRole('textbox', { name: /hostname/i }).fill('edge-sw-1');
        await page.getByRole('textbox', { name: /mac address/i }).fill('02:00:00:00:aa:01');

        await page.getByTestId('device-editor-save').click();

        const failure = page.getByTestId('device-save-error');
        await expectFullFailure(failure, 'The device was refused.', 'Change the name', 'REQ-SAVE');

        await page.getByRole('textbox', { name: /hostname/i }).fill('edge-sw-2');
        await expect(failure).toHaveCount(0);
      });
    });

    test('starting a standalone capture shows the refusal and offers Retry', async ({ page }) => {
      await page.route('**/api/v1/capture', (route) =>
        route.request().method() === 'POST'
          ? refuse(
              route,
              403,
              body('Capture is not permitted.', 'Run `niac setcap`, then retry.', 'REQ-CAP'),
            )
          : route.continue(),
      );
      await page.goto('/packets');

      await page.getByRole('button', { name: 'Start capture' }).click();

      const failure = page.getByTestId('capture-start-error');
      await expectFullFailure(failure, 'Capture is not permitted.', 'niac setcap', 'REQ-CAP');
      await expect(failure.getByTestId('action-error-retry')).toBeVisible();
    });

    test('a wizard draft that cannot be created says why on the step it failed', async ({
      page,
    }) => {
      await page.route('**/api/v1/library/drafts', (route) =>
        route.request().method() === 'POST'
          ? refuse(
              route,
              400,
              body('The draft was refused.', 'Pick another starting point.', 'REQ-DRAFT'),
            )
          : route.continue(),
      );
      await page.goto('/new-simulation');
      await expect(page.getByTestId('wizard-interface-select')).toBeEnabled();
      await page.getByTestId('wizard-interface-select').selectOption({ index: 1 });
      await page.getByTestId('wizard-start-empty').click();

      await page.getByTestId('wizard-next-button').click();

      await expectFullFailure(
        page.getByTestId('wizard-prepare-error'),
        'The draft was refused.',
        'Pick another starting point.',
        'REQ-DRAFT',
      );
    });
  });
}

test('an unreachable daemon is explained in Settings > Daemon, with a way to check again', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    await page.route('**/api/v1/version', (route) => route.abort('connectionrefused'));
    await page.goto(`${baseURL}/runtime`);
    await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
    const drawer = page.getByTestId('settings-drawer');
    await drawer.getByRole('tab', { name: 'Daemon' }).click();

    const failure = drawer.getByTestId('daemon-connection-error');
    await expect(failure).toContainText(/Could not reach the daemon|did not answer in time/);
    await expect(failure.getByTestId('action-error-hint')).toContainText('daemon is running');

    await page.unroute('**/api/v1/version');
    await failure.getByTestId('action-error-retry').click();
    await expect(failure).toHaveCount(0);
  });
});

test('forgetting a saved session that the daemon refuses stays on screen', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(
    request,
    async (baseURL) => {
      await page.route('**/api/v1/simulation/recovery**', (route) =>
        refuse(
          route,
          403,
          apierrBody(
            'Forgetting needs an admin token.',
            'Sign in with an admin token.',
            'REQ-FORGET',
          ),
        ),
      );
      await page.goto(`${baseURL}/runtime`);
      await page.getByTestId('forget-saved-session-stale').click();
      await page.getByRole('dialog').getByRole('button', { name: 'Forget' }).click();

      await expectFullFailure(
        page.getByTestId('forget-saved-session-error'),
        'Forgetting needs an admin token.',
        'Sign in with an admin token.',
        'REQ-FORGET',
      );
      await expect(page.getByTestId('saved-session-stale')).toBeVisible();
    },
    undefined,
    async (root) => {
      const state = resolve(root, 'state');
      await mkdir(state, { recursive: true, mode: 0o700 });
      await writeFile(
        resolve(state, 'active-simulation.json'),
        JSON.stringify({
          schemaVersion: 3,
          savedAt: '2026-11-22T00:00:00Z',
          sessions: [
            {
              request: {
                sessionId: 'stale',
                interface: 'en16',
                configPath: resolve(root, 'configs', 'modern-hospital.yaml'),
              },
              generation: '00000000000000000000000000000001',
            },
          ],
        }),
        { mode: 0o600 },
      );
    },
  );
});

// The failure is the tallest thing a form gets, so the layout is checked with
// all of it showing: message, two findings, next step and request ID.
const layouts = [
  { width: 1440, height: 900 },
  { width: 390, height: 844 },
] as const;

for (const { width, height } of layouts) {
  for (const colorScheme of ['light', 'dark'] as const) {
    test(`a full failure fits ${width}x${height} in ${colorScheme}`, async ({ page }, testInfo) => {
      await page.setViewportSize({ width, height });
      await page.emulateMedia({ colorScheme });
      await page.route('**/api/v1/library/install', (route) =>
        refuse(
          route,
          400,
          apierrBody(
            'The bundle is corrupt and the daemon could not read its manifest, so nothing was installed.',
            'Rebuild the bundle with `niac library pack ./networks ./walks bundle.tar.gz`, then install it again.',
            'REQ-0123456789ABCDEF0123456789ABCDEF',
          ),
        ),
      );
      await page.goto('/library/walks');
      await page.getByTestId('content-bundle-file-input').setInputFiles({
        name: 'bundle.tar.gz',
        mimeType: 'application/gzip',
        buffer: Buffer.from('x'),
      });
      await page.getByTestId('content-bundle-install').click();
      await expect(page.getByTestId('content-bundle-install-error')).toBeVisible();

      await page.screenshot({
        path: testInfo.outputPath(`action-error-${width}x${height}-${colorScheme}.png`),
      });
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      );
      expect(overflow).toBeLessThanOrEqual(0);
    });
  }
}
