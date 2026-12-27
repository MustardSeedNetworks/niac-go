import { expect, type Page, test } from '@playwright/test';

/**
 * ADR 0012: Settings > About > Updates. The mode is Off, Check and notify, or
 * Install automatically; a newer release shows its version and notes, and an
 * administrator can install it, or roll the last update back.
 * The update API is mocked here: the browser must never reach a real release
 * server, and the daemon's side is covered by internal/api's update tests.
 */

interface MockState {
  settings: { mode: 'off' | 'check' | 'automatic'; source: string };
  availability: {
    checkedAt: string;
    running: string;
    latest: string;
    available: boolean;
    notesUrl: string;
  } | null;
  lastAttempt: null;
  requestPending: boolean;
  rollbackPending: boolean;
  rollback: { version: string; replacedBy: string; at: string } | null;
  runActive: boolean;
  updater?: { state: string; name: string; fix?: string; log?: string; shell?: string };
}

const NOTES = 'https://github.com/MustardSeedNetworks/niac-go/releases/tag/v99.0.0';
const AVAILABLE = {
  checkedAt: '2026-12-15T10:00:00Z',
  running: '1.0.0',
  latest: '99.0.0',
  available: true,
  notesUrl: NOTES,
};

/** Serve the update API from one in-memory state, as the daemon would. */
async function mockUpdates(page: Page, initial: MockState) {
  const state = structuredClone(initial);
  await page.route('**/api/v1/update', (route) => route.fulfill({ json: state }));
  await page.route('**/api/v1/update/settings', async (route) => {
    const body = route.request().postDataJSON() as { mode: MockState['settings']['mode'] };
    state.settings = { ...state.settings, mode: body.mode };
    if (body.mode === 'off') state.availability = null;
    await route.fulfill({ json: state });
  });
  await page.route('**/api/v1/update/check', async (route) => {
    state.availability = AVAILABLE;
    await route.fulfill({ json: state });
  });
  return state;
}

async function openUpdates(page: Page) {
  await page.goto('/runtime');
  await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
  await page.getByTestId('settings-drawer').getByRole('tab', { name: 'About' }).click();
  await expect(page.getByTestId('update-settings')).toBeVisible();
}

const OFF: MockState = {
  settings: { mode: 'off', source: 'github' },
  availability: null,
  lastAttempt: null,
  cutShort: false,
  waiting: false,
  requestPending: false,
  rollbackPending: false,
  rollback: null,
  runActive: false,
};

test('the update mode round-trips and survives a reload', async ({ page }) => {
  await page.route('**/api/v1/auth/scope', (route) => route.fulfill({ json: { scope: 'admin' } }));
  const state = await mockUpdates(page, OFF);
  await openUpdates(page);

  await expect(page.getByTestId('update-mode-off')).toBeChecked();

  // The radios are controlled: each shows checked once the daemon saved it.
  await page.getByTestId('update-mode-check').click();
  await expect(page.getByTestId('update-notice')).toContainText('NIAC 99.0.0 is available');
  await page.getByTestId('update-mode-automatic').click();
  await expect(page.getByTestId('update-mode-automatic')).toBeChecked();
  expect(state.settings.mode).toBe('automatic');

  await page.reload();
  await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
  await page.getByTestId('settings-drawer').getByRole('tab', { name: 'About' }).click();
  await expect(page.getByTestId('update-mode-automatic')).toBeChecked();

  await page.getByTestId('update-mode-off').click();
  await expect(page.getByTestId('update-mode-off')).toBeChecked();
  await expect(page.getByTestId('update-notice')).toHaveCount(0);
  expect(state.settings.mode).toBe('off');
});

test('an administrator sees the new version, its notes and Install', async ({ page }) => {
  await page.route('**/api/v1/auth/scope', (route) => route.fulfill({ json: { scope: 'admin' } }));
  await mockUpdates(page, {
    ...OFF,
    settings: { ...OFF.settings, mode: 'check' },
    availability: AVAILABLE,
  });
  await openUpdates(page);

  const notice = page.getByTestId('update-notice');
  await expect(notice).toContainText('NIAC 99.0.0 is available');
  await expect(page.getByTestId('update-notes-link')).toHaveAttribute('href', NOTES);
  await expect(page.getByTestId('update-install-open')).toBeVisible();
});

test('anyone else sees the notice but no Install', async ({ page }) => {
  await page.route('**/api/v1/auth/scope', (route) =>
    route.fulfill({ json: { scope: 'read-write' } }),
  );
  await mockUpdates(page, {
    ...OFF,
    settings: { ...OFF.settings, mode: 'check' },
    availability: AVAILABLE,
  });
  await openUpdates(page);

  await expect(page.getByTestId('update-notice')).toContainText('NIAC 99.0.0 is available');
  await expect(page.getByTestId('update-install-open')).toHaveCount(0);
  await expect(page.getByTestId('update-install-admin-only')).toBeVisible();
  await expect(page.getByTestId('update-mode-check')).toBeDisabled();
});

test('an administrator rolls the last update back with the password', async ({ page }) => {
  await page.route('**/api/v1/auth/scope', (route) => route.fulfill({ json: { scope: 'admin' } }));
  const state = await mockUpdates(page, {
    ...OFF,
    rollback: { version: '0.9.0', replacedBy: '1.0.0', at: '2026-12-14T03:00:00Z' },
  });
  await page.route('**/api/v1/auth/step-up', (route) =>
    route.fulfill({ json: { token: 'step-up', expiresAt: '2026-12-15T11:00:00Z' } }),
  );
  await page.route('**/api/v1/update/rollback', async (route) => {
    expect(route.request().headers()['x-niac-step-up']).toBe('step-up');
    expect(route.request().postDataJSON()).toEqual({ version: '0.9.0' });
    Object.assign(state, { requestPending: true, rollbackPending: true });
    await route.fulfill({ status: 202, json: state });
  });
  await openUpdates(page);

  await page.getByTestId('update-rollback-open').click();
  const dialog = page.getByTestId('update-rollback-dialog');
  await expect(dialog.getByTestId('update-rollback-warning')).toContainText('discarded');
  await dialog.getByTestId('step-up-password').fill('correct horse battery staple 42');
  await dialog.getByTestId('update-rollback-confirm').click();
  await expect(page.getByTestId('update-rollback-requested')).toBeVisible();
});

test('an install the updater would not take is refused on the page, and works after', async ({
  page,
}) => {
  await page.route('**/api/v1/auth/scope', (route) => route.fulfill({ json: { scope: 'admin' } }));
  const state = await mockUpdates(page, {
    ...OFF,
    settings: { ...OFF.settings, mode: 'check' },
    availability: AVAILABLE,
  });
  await page.route('**/api/v1/auth/step-up', (route) =>
    route.fulfill({ json: { token: 'step-up', expiresAt: '2026-12-15T11:00:00Z' } }),
  );
  let on = false;
  await page.route('**/api/v1/update/install', async (route) => {
    if (on) {
      Object.assign(state, { requestPending: true, updater: undefined });
      return route.fulfill({ status: 202, json: state });
    }
    state.updater = {
      state: 'off',
      name: 'niac-update.path',
      fix: 'sudo systemctl enable --now niac-update.path',
      shell: 'posix',
    };
    return route.fulfill({
      status: 409,
      json: { code: 'conflict', message: 'The updater is switched off on this computer.' },
    });
  });
  await openUpdates(page);

  const install = async () => {
    await page.getByTestId('update-install-open').click();
    await page.getByTestId('step-up-password').fill('correct horse battery staple 42');
    await page.getByTestId('update-install-confirm').click();
  };
  await install();
  const notice = page.getByTestId('updater-down');
  await expect(notice).toContainText('switched off (niac-update.path)');
  await expect(page.getByTestId('updater-fix')).toHaveText(
    'sudo systemctl enable --now niac-update.path',
  );
  await expect(page.getByTestId('update-install-dialog')).toHaveCount(0);
  await expect(page.getByTestId('update-requested')).toHaveCount(0);

  on = true;
  await install();
  await expect(page.getByTestId('update-requested')).toBeVisible();
  await expect(notice).toHaveCount(0);
});
