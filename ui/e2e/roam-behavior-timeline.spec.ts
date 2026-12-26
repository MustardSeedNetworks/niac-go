import { expect, type Page, test } from '@playwright/test';
import { parse, stringify } from 'yaml';
import type { ScenarioDraft } from '../src/api/library-client';

// Two APs on clinic-corp with the station authored on AP-01, the only one
// serving SNMP, and AP-03 serving only clinic-guest (internal/api
// draftRoamScenario).
const config = `devices:
  - name: AP-01
    type: ap
    mac: "00:0c:ce:88:23:c0"
    ips: [10.20.220.11]
    snmp_agent: {community: public, sysname: AP-01}
    interfaces:
      - {name: Dot11Radio0, type: ieee80211}
    wifi:
      radios:
        - interface: Dot11Radio0
          ssid: clinic-corp
          bssid: "00:0c:ce:88:23:c7"
          band: 2.4GHz
          channel: 6
          tx_power_dbm: 17
          clients:
            - {mac: "02:c0:17:a4:03:6b", ip_address: 10.20.220.51, associated_seconds: 600, signal_dbm: -55, signal_quality_pct: 83}
  - name: AP-02
    type: ap
    mac: "00:0c:ce:88:24:c0"
    ips: [10.20.220.12]
    interfaces:
      - {name: Dot11Radio0, type: ieee80211}
    wifi:
      radios:
        - {interface: Dot11Radio0, ssid: clinic-corp, bssid: "00:0c:ce:88:24:c7", band: 5GHz, channel: 149, tx_power_dbm: 20}
  - name: AP-03
    type: ap
    mac: "00:0c:ce:88:25:c0"
    ips: [10.20.220.13]
    interfaces:
      - {name: Dot11Radio0, type: ieee80211}
    wifi:
      radios:
        - {interface: Dot11Radio0, ssid: clinic-guest, bssid: "00:0c:ce:88:25:c7", band: 2.4GHz, channel: 1, tx_power_dbm: 17}
`;

const station = '02:c0:17:a4:03:6b';

const withTimeline = `${config}behavior_timelines:
  - name: Rounds
    repeat_count: 1
    phases:
      - name: Walk
        duration_ms: 30000
        reset: true
        roams:
          - {station: "${station}", from: AP-01, to: AP-02, cause: radio_down}
`;

async function importRoamDraft(
  page: Page,
  content: string,
  openBehaviors = () => page.getByTestId('wizard-view-behaviors').click(),
): Promise<ScenarioDraft> {
  await page.goto('/new-simulation');
  await page.getByTestId('wizard-interface-select').selectOption({ index: 1 });
  await page.getByTestId('wizard-source-tab-library').click();
  await page.getByLabel('Upload local file').setInputFiles({
    name: 'roams.yaml',
    mimeType: 'application/yaml',
    buffer: Buffer.from(content),
  });
  const created = page.waitForResponse(
    (response) =>
      response.url().endsWith('/library/drafts') && response.request().method() === 'POST',
  );
  await page.getByTestId('wizard-next-button').click();
  const response = await created;
  expect(response.ok(), await response.text()).toBe(true);
  const draft: ScenarioDraft = await response.json();
  await openBehaviors();
  return draft;
}

async function saveBehaviors(page: Page): Promise<ScenarioDraft> {
  const saving = page.waitForResponse(
    (response) => response.url().endsWith('/behaviors') && response.request().method() === 'PUT',
  );
  await page.getByTestId('save-behaviors').click();
  const response = await saving;
  expect(response.ok(), await response.text()).toBe(true);
  return response.json();
}

test('authors a station roam with a cause through save and reimport', async ({ page }) => {
  const original = await importRoamDraft(page, config);
  await page.getByTestId('add-timeline').click();
  const composer = page.getByTestId('behavior-composer');
  // The seeded traffic row needs an interface the APs do have; drop it so the
  // phase is the roam alone.
  await composer.getByRole('button', { name: 'Remove traffic' }).click();
  await page.getByTestId('add-roam').click();
  const roam = page.getByTestId('behavior-roam');
  await expect(roam.getByLabel('Station', { exact: true })).toHaveValue(station);
  await expect(roam.getByLabel('From access point', { exact: true })).toHaveValue('AP-01');
  // AP-03 does not serve the station's SSID, so it is never offered.
  await expect(roam.getByLabel('To access point', { exact: true }).locator('option')).toHaveText([
    'AP-02',
  ]);
  await roam.getByLabel('Cause', { exact: true }).selectOption('tx_power_drop');
  const power = roam.getByLabel('Lowered transmit power (1–16 dBm)', { exact: true });
  await power.fill('17');
  await expect(roam.getByTestId('roam-problem')).toBeVisible();
  await expect(page.getByTestId('save-behaviors')).toBeDisabled();
  await power.fill('8');
  await expect(roam.getByTestId('roam-problem')).toHaveCount(0);

  const saved = await saveBehaviors(page);
  const { behavior_timelines: timelines, ...inventory } = parse(saved.content) as Record<
    string,
    unknown
  >;
  expect(inventory).toEqual(parse(original.content));
  expect(timelines).toEqual([
    {
      name: 'Business day',
      repeat_count: 1,
      phases: [
        {
          name: 'Busy period',
          duration_ms: 30000,
          reset: true,
          roams: [
            {
              station,
              from: 'AP-01',
              to: 'AP-02',
              cause: 'tx_power_drop',
              tx_power_dbm: 8,
            },
          ],
        },
      ],
    },
  ]);

  await importRoamDraft(page, saved.content);
  const reopened = page.getByTestId('behavior-roam');
  await expect(reopened.getByLabel('Cause', { exact: true })).toHaveValue('tx_power_drop');
  await expect(
    reopened.getByLabel('Lowered transmit power (1–16 dBm)', { exact: true }),
  ).toHaveValue('8');
});

test('keeps an authored roam when the timeline is saved for another edit', async ({ page }) => {
  await importRoamDraft(page, withTimeline);
  await page.getByLabel('Repetitions', { exact: true }).fill('3');
  const saved = await saveBehaviors(page);
  const timelines = (parse(saved.content) as { behavior_timelines: unknown }).behavior_timelines;
  expect(timelines).toEqual([
    {
      name: 'Rounds',
      repeat_count: 3,
      phases: [
        {
          name: 'Walk',
          duration_ms: 30000,
          reset: true,
          roams: [{ station, from: 'AP-01', to: 'AP-02', cause: 'radio_down' }],
        },
      ],
    },
  ]);
});

// The form once filled itself again right after it appeared. That replaced the
// field under the cursor, and the number typed next went nowhere. A pointer
// click on the view's label is no way in here: WebKit focuses the radio once
// that click is done, and takes the cursor along. Nobody is that fast.
test('keeps the cursor in a field from the moment it appears', async ({ page }) => {
  await page.addInitScript(() => {
    new MutationObserver((_, observer) => {
      const label = [...document.querySelectorAll('label')].find(
        ({ textContent }) => textContent?.trim() === 'Repetitions',
      );
      const field = label && document.getElementById(label.htmlFor);
      if (!(field instanceof HTMLInputElement)) return;
      observer.disconnect();
      field.focus();
      field.select();
      const cursor = { placed: document.activeElement === field, lost: false };
      field.addEventListener('blur', () => {
        cursor.lost = true;
      });
      requestAnimationFrame(() =>
        requestAnimationFrame(() => Object.assign(window, { cursor, cursorField: field })),
      );
    }).observe(document, { childList: true, subtree: true });
  });
  await importRoamDraft(page, withTimeline, () =>
    page.getByRole('radio', { name: 'Behaviors' }).dispatchEvent('click'),
  );
  const cursor = await page.waitForFunction(() => {
    const { cursor, cursorField: field } = window as unknown as {
      cursor?: object;
      cursorField?: Element;
    };
    return (
      cursor && {
        ...cursor,
        replaced: !field?.isConnected,
        still: document.activeElement === field,
      }
    );
  });
  expect(await cursor.jsonValue()).toEqual({
    placed: true,
    lost: false,
    replaced: false,
    still: true,
  });
  await page.keyboard.insertText('3');
  await expect(page.getByLabel('Repetitions', { exact: true })).toHaveValue('3');
});

test('saves the behaviors with the buttons of the wizard', async ({ page }) => {
  await importRoamDraft(page, withTimeline);
  const repetitions = page.getByLabel('Repetitions', { exact: true });
  await repetitions.fill('3');
  await page.getByTestId('wizard-next-button').click();
  await expect(repetitions).toHaveCount(0);
  await page.getByTestId('wizard-back-button').click();
  await page.getByTestId('wizard-view-behaviors').click();
  await expect(repetitions).toHaveValue('3');

  await repetitions.fill('4');
  await page.getByTestId('wizard-view-visual').click();
  await expect(repetitions).toHaveCount(0);
  await page.getByTestId('wizard-view-behaviors').click();
  await expect(repetitions).toHaveValue('4');

  // What cannot be saved keeps the step open and says so.
  await repetitions.fill('');
  await page.getByTestId('wizard-next-button').click();
  await expect(page.getByTestId('behavior-save-error')).toContainText('A timeline is not complete');
  await expect(repetitions).toBeVisible();
});

test('keeps the cursor in its field when an answer adds and removes timelines', async ({
  page,
}) => {
  await importRoamDraft(page, withTimeline);
  const typed = Promise.withResolvers<void>();
  await page.route('**/api/v1/library/drafts/*/behaviors', async (route) => {
    const response = await route.fetch();
    const draft: ScenarioDraft = await response.json();
    const scenario = parse(draft.content) as { behavior_timelines: { name: string }[] };
    const [rounds] = scenario.behavior_timelines;
    await typed.promise;
    await route.fulfill({
      response,
      json: {
        ...draft,
        content: stringify({
          ...scenario,
          behavior_timelines: [{ ...rounds, name: 'Night' }, rounds],
        }),
      },
    });
  });
  await page.getByTestId('add-timeline').click();
  const repetitions = page.getByLabel('Repetitions', { exact: true });
  await repetitions.first().fill('3');
  await page.getByTestId('save-behaviors').click();
  await repetitions.first().focus();
  typed.resolve();

  await expect(page.getByLabel('Timeline name', { exact: true }).first()).toHaveValue('Night');
  await expect(repetitions.nth(1)).toBeFocused();
  await page.keyboard.press('End');
  await page.keyboard.insertText('0');
  await expect(repetitions.nth(1)).toHaveValue('30');
  await expect(page.getByText('Unsaved Changes', { exact: true })).toBeVisible();
});

test('fits a phone-width screen', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await importRoamDraft(page, config);
  await page.getByTestId('add-timeline').click();
  await page.getByTestId('add-roam').click();
  await page
    .getByTestId('behavior-roam')
    .getByLabel('Cause', { exact: true })
    .selectOption('tx_power_drop');
  await expect(page.getByTestId('behavior-roam')).toBeVisible();
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBe(0);
});
