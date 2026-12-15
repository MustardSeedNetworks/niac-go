import { expect, test } from '@playwright/test';
import { parse } from 'yaml';
import type { ScenarioDraft } from '../src/api/library-client';

const content = `devices:
  - name: access-1
    type: switch
    mac: 02:00:00:00:00:01
    interfaces:
      - name: Gi1/0/1
        type: ethernet
        speed: 1000000000
`;

test('authors and saves a deterministic behavior timeline', async ({ page }) => {
  let draftMethod: string | undefined;
  let behaviorRequest: { method: string; ifMatch?: string; body: unknown } | undefined;
  await page.route('**/api/v1/simulation', async (route) => {
    if (route.request().method() === 'GET') {
      await route.fulfill({ json: { running: false, interface: '', deviceCount: 0 } });
      return;
    }
    await route.fallback();
  });
  await page.route('**/api/v1/interfaces?filter=usable', (route) =>
    route.fulfill({
      json: {
        interfaces: [
          {
            name: 'lo0',
            description: '',
            addresses: ['127.0.0.1'],
            approved: [],
            present: true,
            up: true,
            link: true,
          },
        ],
      },
    }),
  );
  await page.route('**/api/v1/library/networks', (route) => route.fulfill({ json: [] }));
  await page.route('**/api/v1/library/drafts', async (route) => {
    const request = route.request();
    draftMethod = request.method();
    const body = request.postDataJSON() as { name: string };
    await route.fulfill({
      status: 201,
      json: {
        name: body.name,
        content,
        format: 'yaml',
        revision: 'revision-1',
        modifiedAt: '2026-07-29T12:00:00Z',
        sizeBytes: content.length,
      },
    });
  });
  await page.route('**/api/v1/library/drafts/*/behaviors', async (route) => {
    const request = route.request();
    // Capture only. Asserting in here used to hang the test: a failed expect()
    // throws before route.fulfill(), so the request the app is awaiting never
    // gets a response, and the test dies on the 30s timeout with no diff to
    // read instead of failing fast on the mismatch. Assertions live after the
    // await below, where a failure prints what actually differed.
    behaviorRequest = {
      method: request.method(),
      ifMatch: request.headers()['if-match'],
      body: request.postDataJSON() as unknown,
    };
    await route.fulfill({
      json: {
        name: 'browser-behavior-draft',
        content,
        format: 'yaml',
        revision: 'revision-2',
        modifiedAt: '2026-07-29T12:01:00Z',
        sizeBytes: content.length,
      },
    });
  });

  await page.goto('/new-simulation');
  await page.getByTestId('wizard-interface-select').selectOption('lo0');
  await page.getByTestId('wizard-start-empty').click();
  // The Behaviors tab is disabled until the draft POST resolves -- the step
  // derives visualSupported from draft.content, which does not exist until
  // then. Clicking straight after Next therefore raced the response: Playwright
  // waited for the button to become enabled and on WebKit that wait ran past
  // the 30s timeout, while Chromium usually won. Arm the wait before the click
  // so a fast response cannot be missed, then require the tab to be enabled
  // before clicking it.
  const draftSaved = page.waitForResponse(
    (response) =>
      response.url().includes('/api/v1/library/drafts') && response.request().method() === 'POST',
  );
  await page.getByTestId('wizard-next-button').click();
  await draftSaved;

  const behaviorsTab = page.getByTestId('wizard-view-behaviors');
  await expect(behaviorsTab).toBeEnabled();
  await behaviorsTab.click();
  await expect(behaviorsTab).toHaveAttribute('aria-selected', 'true');
  await page.getByTestId('add-timeline').click();
  await page.getByTestId('add-device-fault').click();
  await page.getByLabel('Latency (milliseconds)').fill('60001');
  await expect(page.getByTestId('save-behaviors')).toBeDisabled();
  await page.getByLabel('Latency (milliseconds)').fill('60000');
  await page.getByTestId('add-interface-fault').click();
  await page.getByLabel('Fault', { exact: true }).last().selectOption('link_down');
  await expect(page.getByText('Forces the selected interface link down.')).toBeVisible();
  await expect(page.getByLabel('Rate (%)', { exact: true })).toHaveCount(0);
  await expect(page.getByTestId('save-behaviors')).toBeEnabled();
  // Wait on the response itself rather than polling a closure flag: the wait is
  // armed before the click, so it cannot miss a fast response, and a failure
  // names the request that never arrived.
  const behaviorsSaved = page.waitForResponse(
    (response) => response.url().includes('/behaviors') && response.request().method() === 'PUT',
  );
  await page.getByTestId('save-behaviors').click();
  await behaviorsSaved;

  expect(draftMethod).toBe('POST');
  expect(behaviorRequest?.method).toBe('PUT');
  expect(behaviorRequest?.ifMatch).toBe('"revision-1"');
  expect(behaviorRequest?.body).toEqual({
    timelines: [
      {
        name: 'Business day',
        startOffsetMs: 0,
        repeatCount: 1,
        phases: [
          {
            name: 'Busy period',
            startOffsetMs: 0,
            durationMs: 30000,
            reset: true,
            traffic: [{ device: 'access-1', interface: 'Gi1/0/1', utilization: 75 }],
            faults: [
              { device: 'access-1', type: 'latency', value: 60000 },
              { device: 'access-1', interface: 'Gi1/0/1', type: 'link_down', value: 1 },
            ],
            actions: [],
            roams: [],
          },
        ],
      },
    ],
  });
});

const typingConfig = `devices:
  - name: access-1
    type: switch
    mac: "02:00:00:00:00:01"
    interfaces:
      - name: Gi1/0/1
        type: ethernet
        speed: 1000000000
`;

// #3320: the composer keyed each section on its own name, so the first
// keystroke remounted it and the rest of the name was typed into nothing.
// fill() sets the whole value at once and never saw it; type key by key here.
test('types multi-character timeline and phase names and saves them', async ({ page }) => {
  await page.goto('/new-simulation');
  await page.getByTestId('wizard-interface-select').selectOption({ index: 1 });
  await page.getByTestId('wizard-source-tab-library').click();
  await page.getByLabel('Upload local file').setInputFiles({
    // A draft is keyed by the uploaded file's name and a second create is a
    // 409, so repeats and parallel workers each need their own.
    name: `typing-${Date.now()}-w${test.info().workerIndex}.yaml`,
    mimeType: 'application/yaml',
    buffer: Buffer.from(typingConfig),
  });
  await page.getByTestId('wizard-next-button').click();
  await page.getByTestId('wizard-view-behaviors').click();
  await page.getByTestId('add-timeline').click();

  const timelineName = page.getByLabel('Timeline name', { exact: true });
  await timelineName.selectText();
  await page.keyboard.type('Night shift');
  await expect(timelineName).toHaveValue('Night shift');
  await expect(timelineName).toBeFocused();

  const phaseName = page.getByLabel('Phase name', { exact: true });
  await phaseName.selectText();
  await page.keyboard.type('Backup window');
  await expect(phaseName).toHaveValue('Backup window');
  await expect(phaseName).toBeFocused();

  const saving = page.waitForResponse(
    (response) => response.url().endsWith('/behaviors') && response.request().method() === 'PUT',
  );
  await page.getByTestId('save-behaviors').click();
  const response = await saving;
  expect(response.ok(), await response.text()).toBe(true);
  const saved: ScenarioDraft = await response.json();
  const { behavior_timelines: timelines } = parse(saved.content) as {
    behavior_timelines: { name: string; phases: { name: string }[] }[];
  };
  expect(timelines.map((timeline) => timeline.name)).toEqual(['Night shift']);
  expect(timelines[0]?.phases.map((phase) => phase.name)).toEqual(['Backup window']);
});
