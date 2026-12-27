import { type APIRequestContext, expect, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

// Started inline, a scenario exists nowhere but in the session.
const SCENARIO = `devices:
  - name: only-copy-router
    type: router
    mac: "02:00:00:00:19:05"
    ips: [192.0.2.95]
`;

async function startInline(request: APIRequestContext, baseURL: string) {
  const { token } = (await (await request.get(`${baseURL}/api/v1/csrf-token`)).json()) as {
    token: string;
  };
  const headers = { 'X-Csrf-Token': token };
  const started = await request.post(`${baseURL}/api/v1/simulation`, {
    headers,
    data: { interface: 'e2e-dry-run0', configData: SCENARIO },
  });
  expect(started.ok(), await started.text()).toBe(true);
  return headers;
}

async function isRunning(request: APIRequestContext, baseURL: string) {
  const status = await request.get(`${baseURL}/api/v1/simulation`);
  return ((await status.json()) as { running: boolean }).running;
}

test('stopping a scenario that is saved nowhere offers to save it first', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    const headers = await startInline(request, baseURL);

    // A script that does not say so loses nothing either.
    const refused = await request.delete(`${baseURL}/api/v1/simulation`, { headers });
    expect(refused.status()).toBe(409);
    expect(await isRunning(request, baseURL)).toBe(true);

    await page.goto(`${baseURL}/runtime`);
    await page.getByTestId('runtime-stop').click();
    const dialog = page.getByTestId('unsaved-scenario-dialog');
    await expect(dialog).toContainText('This scenario is not saved anywhere.');
    await page.getByTestId('unsaved-scenario-cancel').click();
    await expect(dialog).toHaveCount(0);
    expect(await isRunning(request, baseURL)).toBe(true);

    await page.getByTestId('runtime-stop').click();
    await page.getByTestId('unsaved-scenario-name').fill('kept-copy');
    await page.getByTestId('unsaved-scenario-save').click();
    await expect(page.getByTestId('running-simulation-card')).toHaveCount(0);
    expect(await isRunning(request, baseURL)).toBe(false);

    const saved = await request.get(`${baseURL}/api/v1/library/networks/kept-copy`);
    expect(saved.ok(), await saved.text()).toBe(true);
    expect(await saved.text()).toContain('only-copy-router');
  });
});

test('a name that is taken stops nothing, and giving the scenario up is a choice', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    const headers = await startInline(request, baseURL);
    const taken = await request.post(`${baseURL}/api/v1/library/networks`, {
      headers,
      data: { name: 'taken', content: SCENARIO.replace('192.0.2.95', '192.0.2.96') },
    });
    expect(taken.ok(), await taken.text()).toBe(true);

    await page.goto(`${baseURL}/runtime`);
    await page.getByTestId('runtime-stop').click();
    await page.getByTestId('unsaved-scenario-name').fill('taken');
    await page.getByTestId('unsaved-scenario-save').click();
    await expect(page.getByTestId('unsaved-scenario-error')).toContainText('taken');
    expect(await isRunning(request, baseURL)).toBe(true);

    await page.getByTestId('unsaved-scenario-discard').click();
    await expect(page.getByTestId('running-simulation-card')).toHaveCount(0);
    expect(await isRunning(request, baseURL)).toBe(false);
  });
});

test('an edit of a session from a saved file is in that file, so a stop asks nothing', async ({
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    const { token } = (await (await request.get(`${baseURL}/api/v1/csrf-token`)).json()) as {
      token: string;
    };
    const headers = { 'X-Csrf-Token': token };
    const saved = await request.post(`${baseURL}/api/v1/library/networks`, {
      headers,
      data: { name: 'edited', content: SCENARIO },
    });
    expect(saved.ok(), await saved.text()).toBe(true);
    const started = await request.post(`${baseURL}/api/v1/simulation`, {
      headers,
      data: { interface: 'e2e-dry-run0', scenarioName: 'edited' },
    });
    expect(started.ok(), await started.text()).toBe(true);

    const config = await request.get(`${baseURL}/api/v1/config`);
    const { revision } = (await config.json()) as { revision: string };
    const edited = await request.put(`${baseURL}/api/v1/config`, {
      headers: { ...headers, 'If-Match': `"${revision}"` },
      data: { content: SCENARIO.replace('192.0.2.95', '192.0.2.96') },
    });
    expect(edited.ok(), await edited.text()).toBe(true);

    expect((await request.delete(`${baseURL}/api/v1/simulation`, { headers })).status()).toBe(200);
    const kept = await request.get(`${baseURL}/api/v1/library/networks/edited`);
    expect(await kept.text()).toContain('192.0.2.96');
  });
});
