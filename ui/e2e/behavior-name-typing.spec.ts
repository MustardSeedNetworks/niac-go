import { expect, test } from '@playwright/test';
import { parse } from 'yaml';
import type { ScenarioDraft } from '../src/api/library-client';

const config = `devices:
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
    name: 'typing.yaml',
    mimeType: 'application/yaml',
    buffer: Buffer.from(config),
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
