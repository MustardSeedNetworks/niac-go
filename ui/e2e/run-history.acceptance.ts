import { type APIRequestContext, type APIResponse, expect, test } from '@playwright/test';
import { ATTACHMENT, NETWORK_YAML, SIM_INTERFACE } from './fixtures/three-way-network';

/**
 * Sends a write, waiting out the daemon's per-client write limit (20/s, burst
 * 40) the way a well-behaved client does: forty runs are eighty writes.
 */
async function write(send: () => Promise<APIResponse>): Promise<APIResponse> {
  for (;;) {
    const response = await send();
    if (response.status() !== 429) return response;
    const seconds = Number(response.headers()['retry-after'] ?? '1');
    await new Promise((resolve) => setTimeout(resolve, seconds * 1000));
  }
}

async function recordRun(request: APIRequestContext) {
  const csrf = await request.get('/api/v1/csrf-token');
  expect(csrf.ok()).toBe(true);
  const { token } = (await csrf.json()) as { token: string };
  const headers = { 'X-Csrf-Token': token };
  const started = await write(() =>
    request.post('/api/v1/simulation', {
      headers,
      data: {
        sessionId: 'history-acceptance',
        interface: SIM_INTERFACE,
        configData: NETWORK_YAML,
        attachment: ATTACHMENT.name,
        attachmentMode: ATTACHMENT.mode,
        accessVlan: ATTACHMENT.accessVlan,
      },
    }),
  );
  expect(started.ok(), await started.text()).toBe(true);
  const stopped = await write(() =>
    request.delete('/api/v1/simulation?sessionId=history-acceptance&discardUnsaved=true', {
      headers,
    }),
  );
  expect(stopped.ok(), await stopped.text()).toBe(true);
}

// The forty runs are recorded through the daemon itself, the way an operator's
// runs are, so the suite needs no Go toolchain beside the shipped binary.
test('all forty persisted runs are reachable through the shipped UI and API', async ({
  page,
  request,
}) => {
  for (let run = 0; run < 40; run++) {
    await recordRun(request);
  }
  const first = await request.get('/api/v1/history');
  expect(first.ok()).toBe(true);
  expect((await first.json()).map((record: { id: number }) => record.id)).toEqual(
    Array.from({ length: 20 }, (_, i) => 40 - i),
  );
  await page.goto('/runtime#recent-runs');
  const rows = page.getByTestId('history-run');
  await expect(rows).toHaveCount(20);
  await expect(rows.first()).toHaveAttribute('data-run-id', '40');
  await expect(rows.first()).toContainText(/duration \d+ sec/);
  await expect(rows.last()).toHaveAttribute('data-run-id', '21');
  await recordRun(request);
  await page.getByTestId('history-older').click();
  await expect(rows).toHaveCount(20);
  await expect(rows.first()).toHaveAttribute('data-run-id', '20');
  await expect(rows.last()).toHaveAttribute('data-run-id', '1');
  await expect(page.getByTestId('history-older')).toBeDisabled();
  await page.getByTestId('history-newer').click();
  await expect(rows.first()).toHaveAttribute('data-run-id', '41');
  await expect(page.getByTestId('history-newer')).toBeDisabled();
});
