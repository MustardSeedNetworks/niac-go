import { expect, test } from '@playwright/test';
import type { ScenarioDraft, ScenarioPack } from '../src/api/scenario-client';
import { parseNetworkModel } from '../src/components/wizard/network-addressing';

/**
 * Wizard and Help closeout. The Hospital journey drives the real daemon end to end
 * and stays whole. The Help drawer's keyboard flow and Spanish copy, and the
 * library tabs, moved to Vitest (App.drawers.test.tsx,
 * components/wizard/StartingPointStep.library.test.tsx); what remains of them needs
 * computed styles or a layout engine.
 */

test('Hospital pack preserves its AP uplinks through Networks and Review', async ({ page }) => {
  // The pack builds and addresses 253 devices before Review, and rendering that
  // many addressing rows and protocol editors is the cost: chromium 30.3s,
  // webkit 45.1s with both engines running at once, on P-PACK-1's two-building
  // hospital. The 30s default is too tight and 90s was not enough either — on
  // the old matrix firefox took ~66s under contention, hit exactly 90s on a CI
  // runner and passed only on retry, which the job's zero flake budget fails.
  // Held at 4-5x the measured cost, because what broke the budget last time was
  // runner contention, not the work itself.
  test.setTimeout(200000);
  await page.goto('/new-simulation');
  await page.getByTestId('wizard-interface-select').selectOption({ index: 1 });
  const packs: ScenarioPack[] = await (await page.request.get('/api/v1/scenario/packs')).json();
  const hospital = packs.find((pack) => pack.id === 'hospital');
  expect(hospital).toBeDefined();
  if (!hospital) throw new Error('Hospital pack missing');
  const expectedAPs =
    hospital.request.sites.length *
    hospital.request.counts.accessSwitches *
    hospital.request.counts.accessPointsPerAccess;
  await page.getByTestId('scenario-pack-hospital').click();
  const created = page.waitForResponse(
    (response) =>
      response.url().endsWith('/api/v1/library/drafts') && response.request().method() === 'POST',
  );
  await page.getByTestId('wizard-next-button').click();
  const response = await created;
  expect(response.ok()).toBe(true);
  const draft: ScenarioDraft = await response.json();
  const model = parseNetworkModel(draft.content);
  const accessPoints = model.devices.filter(
    (device) => device.interfaceName === 'mGigabitEthernet0',
  );
  expect(expectedAPs).toBeGreaterThan(0);
  expect(accessPoints).toHaveLength(expectedAPs);
  await expect(page.getByTestId('wizard-step-devices')).toHaveAttribute('data-status', 'active');
  await page.getByTestId('wizard-next-button').click();
  await expect(page.getByTestId('wizard-step-networks')).toHaveAttribute('data-status', 'active');
  const addresses = page.getByTestId(/^addressing-address-/);
  await expect(addresses).toHaveCount(model.devices.length);
  for (const device of model.devices) expect(device.address).toBeTruthy();
  expect(await addresses.allTextContents()).toEqual(model.devices.map((device) => device.address));
  await expect(page.getByTestId('addressing-assign-all')).toBeDisabled();
  // Read the uplinks in one pass, the same way the addresses above are read.
  // The per-AP loop this replaces made two awaited round trips per device; the
  // batch covers every device rather than only the APs. It was not what fixed
  // the flake that prompted it — the engine measured 59s with the loop and
  // 49-53s without, so the cost is rendering the rows, not the assertions.
  // Kept because asserting more in fewer round trips is the better test anyway.
  const networks = page.getByTestId(/^addressing-network-/);
  await expect(networks).toHaveCount(model.devices.length);
  expect(
    await networks.evaluateAll((elements) =>
      elements.map((element) => (element as HTMLInputElement | HTMLSelectElement).value),
    ),
  ).toEqual(model.devices.map((device) => device.network ?? ''));
  for (const device of accessPoints) expect(device.address).toBeTruthy();
  await page.getByTestId('wizard-next-button').click();
  await expect(page.getByTestId('wizard-step-protocols')).toHaveAttribute('data-status', 'active');
  await page.getByTestId('wizard-next-button').click();
  await expect(page.getByTestId('wizard-step-review')).toHaveAttribute('data-status', 'active');
  const saved = await page.request.get(`/api/v1/library/drafts/${encodeURIComponent(draft.name)}`);
  expect(saved.ok()).toBe(true);
  const reviewed: ScenarioDraft = await saved.json();
  expect(reviewed.content).toBe(draft.content);
});

// The drawer's keyboard flow (focus in, one close stop, focus back to the
// trigger) and its Spanish page help and glossary are Vitest (App.drawers.test.tsx).
// A visible focus ring is a computed style, so it stays here.
for (const theme of ['light', 'dark']) {
  test(`Help search shows a visible keyboard focus ring in ${theme}`, async ({ page }) => {
    await page.addInitScript((value) => localStorage.setItem('niac-theme', value), theme);
    await page.goto('/');
    const drawer = page.getByTestId('help-drawer');
    await page.getByTestId('sidebar-desktop').getByTestId('rail-help').click();
    await expect(drawer).toBeVisible();
    await page.getByTestId('help-drawer-close').focus();
    await page.keyboard.press('Tab');
    const search = drawer.getByRole('searchbox');
    await expect(search).toBeFocused();
    await search.evaluate(async (element) => {
      await Promise.all(element.getAnimations().map((animation) => animation.finished));
    });
    const visibleFocus = await search.evaluate((element) => {
      const style = getComputedStyle(element);
      const canvas = document.createElement('canvas');
      const context = canvas.getContext('2d');
      if (!context) throw new Error('Canvas color inspection unavailable');
      const visible = (color: string) => {
        context.clearRect(0, 0, 1, 1);
        context.fillStyle = color;
        context.fillRect(0, 0, 1, 1);
        return context.getImageData(0, 0, 1, 1).data[3] > 0;
      };
      const outline =
        style.outlineStyle !== 'none' &&
        Number.parseFloat(style.outlineWidth) >= 2 &&
        visible(style.outlineColor);
      const shadowColors =
        style.boxShadow.match(/(?:rgba?|hsla?|oklch|oklab|color)\([^)]*\)/g) ?? [];
      const shadow = /[2-9]\d*px/.test(style.boxShadow) && shadowColors.some(visible);
      return { visible: outline || shadow, outline: style.outline, shadow: style.boxShadow };
    });
    expect(visibleFocus.visible, JSON.stringify(visibleFocus)).toBe(true);
  });
}

// The tab keys and the library list are Vitest
// (components/wizard/StartingPointStep.library.test.tsx); the page height needs a layout engine.
test('the starting point stays compact', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/new-simulation');
  await expect(page.getByTestId('wizard-source-tab-start')).toHaveAttribute(
    'aria-selected',
    'true',
  );
  await expect(page.getByTestId('scenario-pack-hospital')).toBeVisible();
  await expect(page.getByTestId('fleet-domain')).toBeHidden();
  const height = await page
    .getByTestId('wizard-next-button')
    .evaluate((element) => element.getBoundingClientRect().bottom + window.scrollY);
  expect(height).toBeLessThanOrEqual(1800);
  await page.screenshot({ path: test.info().outputPath('wizard-start-1440.png'), fullPage: true });
});

test('wizard starting points and library fit a 390px viewport', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/new-simulation');
  await expect(page.getByTestId('scenario-pack-hospital')).toBeVisible();
  await page.screenshot({ path: test.info().outputPath('wizard-start-390.png'), fullPage: true });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.getByTestId('wizard-source-tab-library').click();
  await expect(page.getByTestId('config-item-saved:basic-network')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
});
