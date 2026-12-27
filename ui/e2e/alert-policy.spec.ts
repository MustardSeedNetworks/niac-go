import { setLanguage } from '@mustardseednetworks/ui-shared/e2e/languageLayout';
import { expect, test } from '@playwright/test';
import { withIsolatedDaemon } from './isolated-daemon';

/**
 * Saving an alert policy, against a daemon of the test's own: the policy is
 * one per daemon, so the shared one cannot be used by both browsers at once.
 *
 * Delivery is not driven here. The daemon refuses a loopback or private
 * webhook by design, so no receiver this suite could run would be reached;
 * internal/api's alert tests cover when an alert fires and what it sends.
 */
const WEBHOOK = 'https://hooks.example.com/niac';

test('refuses a private webhook, then saves a policy that survives a restart', async ({
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL, restart) => {
    const policy = async () =>
      (await (await request.get(`${baseURL}/api/v1/alerts`)).json()) as {
        packetsThreshold: number;
        webhookUrl: string;
      };
    await page.goto(`${baseURL}/alerts`);
    const threshold = page.getByTestId('alert-packet-threshold');
    const webhook = page.getByTestId('alert-webhook-url');
    const save = page.getByTestId('alert-save');
    await expect(save).toBeDisabled();

    await threshold.fill('5000');
    await webhook.fill('http://127.0.0.1/hook');
    const refused = page.waitForResponse(
      (r) => r.url().endsWith('/api/v1/alerts') && r.request().method() !== 'GET',
    );
    await save.click();
    expect((await refused).status()).toBe(400);
    await expect(page.getByTestId('alert-saved')).toHaveCount(0);
    // What was typed stays to be corrected, and none of it was kept.
    await expect(webhook).toHaveValue('http://127.0.0.1/hook');
    expect((await policy()).packetsThreshold).toBe(0);

    await webhook.fill(WEBHOOK);
    await save.click();
    await expect(page.getByTestId('alert-saved')).toBeVisible();
    expect(await policy()).toMatchObject({ packetsThreshold: 5000, webhookUrl: WEBHOOK });

    await restart();
    expect(await policy()).toMatchObject({ packetsThreshold: 5000, webhookUrl: WEBHOOK });
    await page.reload();
    await expect(threshold).toHaveValue('5000');
    await expect(webhook).toHaveValue(WEBHOOK);
    await expect(save).toBeDisabled();
  });
});

test('refuses a save from a tab that has an older policy open', async ({
  context,
  page,
  request,
}) => {
  await withIsolatedDaemon(request, async (baseURL) => {
    const other = await context.newPage();
    // The refusal is said in the language of its page, not in the daemon's.
    await setLanguage(other, 'niac-language', 'es');
    for (const tab of [page, other]) {
      await tab.goto(`${baseURL}/alerts`);
      await expect(tab.getByTestId('alert-packet-threshold')).toBeEditable();
    }
    await other.getByTestId('alert-packet-threshold').fill('7');
    await page.getByTestId('alert-packet-threshold').fill('5000');
    await page.getByTestId('alert-save').click();
    await expect(page.getByTestId('alert-saved')).toBeVisible();

    const refused = other.waitForResponse(
      (r) => r.url().endsWith('/api/v1/alerts') && r.request().method() === 'PUT',
    );
    await other.getByTestId('alert-save').click();
    expect((await refused).status()).toBe(409);
    await expect(other.getByText(/La política de alertas cambió después/)).toBeVisible();
    const kept = await (await request.get(`${baseURL}/api/v1/alerts`)).json();
    expect(kept).toMatchObject({ packetsThreshold: 5000 });

    // What is wrong with an entry is said in the same language.
    await other.getByTestId('alert-webhook-url').fill('ftp://10.0.0.5/hook');
    await other.getByTestId('alert-save').click();
    await expect(other.getByText('debe empezar por http:// o https://')).toBeVisible();
    await expect(other.getByText('no debe ser una dirección de red privada')).toBeVisible();

    // Reset shows the saved policy, and a save made from it is accepted.
    await other.getByTestId('alert-reset').click();
    await expect(other.getByTestId('alert-packet-threshold')).toHaveValue('5000');
    await other.getByTestId('alert-packet-threshold').fill('7');
    await other.getByTestId('alert-save').click();
    await expect(other.getByTestId('alert-saved')).toBeVisible();
  });
});
