import { expect, type Page, test } from '@playwright/test';

// Scoped API tokens are automation credentials, so the browser presents one the
// way a script would: as a bearer on every request. A human session is always
// admin; these specs pin what the narrower token scopes may do.
async function connect(page: Page, scope: string) {
  await page.setExtraHTTPHeaders({ Authorization: `Bearer niac-scope-test-${scope}` });
  await page.goto('/');
  await expect(page.getByTestId('page-header-title')).toHaveText('Dashboard');
  const response = await page.request.get('/api/v1/auth/scope', {
    headers: { Authorization: `Bearer niac-scope-test-${scope}` },
  });
  expect(await response.json()).toEqual({ scope });
}

test('viewer can filter and navigate but cannot prepare or start a simulation', async ({
  page,
}) => {
  await connect(page, 'read-only');
  await page.getByTestId('sidebar-desktop').getByTestId('nav-item-runtime').click();
  await expect(page.getByTestId('page-header-title')).toHaveText('Simulation');
  const search = page.getByTestId('config-picker-search');
  await search.fill('office');
  await expect(search).toHaveValue('office');
  const prepare = page.getByTestId('runtime-prepare');
  await expect(prepare).toBeDisabled();
  await prepare.focus();
  await expect(prepare).toBeFocused();
  await expect(prepare).toHaveAccessibleDescription(/token does not allow/);
  await expect(page.getByRole('tooltip')).toHaveText(/token does not allow/);
  await page.keyboard.press('Enter');
  await page.keyboard.press('Space');
  await expect(page.getByTestId('wizard-preflight-check')).toHaveCount(0);
});

test('operator can start while a viewer can inspect and export but not stop', async ({
  page,
  browser,
  baseURL,
}) => {
  await connect(page, 'read-write');
  await page.getByTestId('sidebar-desktop').getByTestId('nav-item-runtime').click();
  await page.getByTestId('config-picker-search').fill('');
  await page.getByRole('button', { name: 'Select', exact: true }).first().click();
  await page.getByTestId('runtime-interface').selectOption('e2e-dry-run0');
  const prepare = page.getByTestId('runtime-prepare');
  await expect(prepare).toBeEnabled();
  await prepare.click();
  await expect(page.getByTestId('wizard-preflight-check')).toBeEnabled();
  await page.getByTestId('wizard-attachment-mode').selectOption('direct');
  await page.getByTestId('wizard-preflight-check').click();
  await expect(page.getByTestId('wizard-preflight-start')).toBeEnabled();
  const started = page.waitForResponse(
    (response) =>
      response.url().endsWith('/api/v1/simulation') && response.request().method() === 'POST',
  );
  await page.getByTestId('wizard-preflight-start').click();
  expect((await started).ok()).toBe(true);
  const viewer = await browser.newPage({ baseURL, ignoreHTTPSErrors: true });
  try {
    await connect(viewer, 'read-only');
    await viewer.getByTestId('sidebar-desktop').getByTestId('nav-item-runtime').click();
    await expect(viewer.getByTestId('runtime-stop')).toBeDisabled();
    const download = viewer.waitForEvent('download');
    await viewer.getByTestId('runtime-download-yaml').click();
    expect((await download).suggestedFilename()).toMatch(/\.ya?ml$/);
  } finally {
    await viewer.close();
    await page.getByTestId('runtime-stop').click();
    await page.getByRole('dialog').getByRole('button', { name: /stop/i }).click();
  }
});
