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
