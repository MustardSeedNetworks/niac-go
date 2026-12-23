import { expect, type Page, test } from '@playwright/test';

/**
 * ADR 0012: Settings > About > Updates. The mode is Off, Check and notify, or
 * Install automatically; a newer release shows its version and notes, and an
 * administrator can install it.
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
  runActive: boolean;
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
  requestPending: false,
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
