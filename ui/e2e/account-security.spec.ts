import { readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { type BrowserContext, expect, type Page, test } from '@playwright/test';
import { TEST_CREDENTIALS } from './helpers/auth';
import { signInAsAdministrator, withIsolatedDaemon } from './isolated-daemon';

/**
 * What ends a session, and what must not: a lock against password guessing, a
 * session that ran out, a changed password and one reset from the host. Each
 * test has a daemon of its own, since each changes the one account for good.
 * The browser carries only session cookies, as an operator's does.
 */
test.use({ extraHTTPHeaders: {} });

const NEW_PASSWORD = 'violet umbrella marching sideways 7';
const WRONG_ATTEMPTS = 5;
/** A second browser, with nothing of the first one's. */
const FRESH = {
  ignoreHTTPSErrors: true,
  storageState: { cookies: [], origins: [] },
  extraHTTPHeaders: {},
};

function withAdministrator(
  request: Parameters<typeof withIsolatedDaemon>[0],
  check: (baseURL: string, root: string) => Promise<void>,
) {
  let root = '';
  return withIsolatedDaemon(
    request,
    (baseURL) => check(baseURL, root),
    undefined,
    async (dir) => {
      root = dir;
    },
    true,
    false,
    true,
  );
}

/** Submits the sign-in form and resolves with the daemon's status. */
async function submit(page: Page, password: string): Promise<number> {
  await page.getByTestId('login-username').fill(TEST_CREDENTIALS.username);
  await page.getByTestId('login-password').fill(password);
  const answer = page.waitForResponse((r) => r.url().endsWith('/api/v1/auth/login'));
  await page.getByTestId('login-submit').click();
  return (await answer).status();
}

async function sessionStatus(context: BrowserContext, baseURL: string): Promise<number> {
  return (await context.request.get(`${baseURL}/api/v1/auth/scope`)).status();
}

test('five wrong passwords refuse the right one and leave an open session alone', async ({
  page,
  context,
  browser,
  request,
}) => {
  await withAdministrator(request, async (baseURL) => {
    await signInAsAdministrator(context, baseURL);
    await page.goto(`${baseURL}/runtime`);
    await expect(page.getByTestId('sidebar-desktop')).toBeVisible();

    const intruder = await browser.newContext(FRESH);
    const form = await intruder.newPage();
    await form.goto(baseURL);
    const refusal = form.getByTestId('login-error');
    for (let attempt = 1; attempt <= WRONG_ATTEMPTS; attempt++) {
      expect(await submit(form, `wrong-password-${attempt}`)).toBe(401);
      await expect(refusal).toBeVisible();
    }
    await expect(refusal).toContainText('Repeated failures lock sign-in for a while.');
    const wrong = await refusal.textContent();
    // A locked account answers as a wrong password does, so nobody learns from
    // it which username exists (ADR 0006).
    expect(await submit(form, TEST_CREDENTIALS.password)).toBe(401);
    await expect(refusal).toHaveText(wrong ?? '');
    expect(await sessionStatus(intruder, baseURL)).toBe(401);
    await intruder.close();

    await page.reload();
    await expect(page.getByTestId('sidebar-desktop')).toBeVisible();
  });
});

test('a session that ran out returns to sign-in, and a save without one is refused', async ({
  page,
  context,
  request,
}) => {
  await withAdministrator(request, async (baseURL) => {
    await signInAsAdministrator(context, baseURL);
    await page.goto(`${baseURL}/alerts`);
    const threshold = page.getByTestId('alert-packet-threshold');
    await expect(threshold).toBeEditable();
    const before = await threshold.inputValue();
    const alerts = await context.request.get(`${baseURL}/api/v1/alerts`);
    const etag = alerts.headers().etag;

    // A browser drops both cookies once the session's own end has passed. The
    // page polls, so it finds out without the operator doing anything.
    await context.clearCookies({ name: /^niac_(access|refresh)$/ });
    await expect(page.getByTestId('login-notice')).toBeVisible();
    const save = await context.request.put(`${baseURL}/api/v1/alerts`, {
      headers: etag ? { 'If-Match': etag } : {},
      data: { ...(await alerts.json()), packetsThreshold: 4242 },
    });
    expect(save.status(), await save.text()).toBe(401);

    expect(await submit(page, TEST_CREDENTIALS.password)).toBe(200);
    await page.goto(`${baseURL}/alerts`);
    await expect(threshold).toHaveValue(before);
  });
});

test('two tabs that renew one session at the same moment both stay signed in', async ({
  page,
  context,
  request,
}) => {
  await withAdministrator(request, async (baseURL) => {
    await signInAsAdministrator(context, baseURL);
    const tabs = [page, await context.newPage()];
    await Promise.all(tabs.map((tab) => tab.goto(`${baseURL}/runtime`)));
    for (const tab of tabs) await expect(tab.getByTestId('sidebar-desktop')).toBeVisible();

    // Neither renewal leaves until both tabs have sent one, so both carry the
    // same refresh token and only one of them can be given a session for it.
    const held: (() => void)[] = [];
    await context.route('**/api/v1/auth/refresh', async (route) => {
      await new Promise<void>((go) => {
        held.push(go);
        if (held.length >= tabs.length) for (const release of held) release();
      });
      await route.continue();
    });
    await context.clearCookies({ name: 'niac_access' });
    await Promise.all(tabs.map((tab) => tab.reload()));
    for (const tab of tabs) await expect(tab.getByTestId('sidebar-desktop')).toBeVisible();
    await context.unroute('**/api/v1/auth/refresh');

    // The session itself survived, not only what the tabs show.
    await page.reload();
    await expect(page.getByTestId('sidebar-desktop')).toBeVisible();
    expect(await sessionStatus(context, baseURL)).toBe(200);
  });
});

/** Opens Settings > Account on the password form, filled in with a password the policy refuses. */
async function fillRefusedPassword(page: Page): Promise<void> {
  await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
  await page.getByTestId('settings-drawer').getByRole('tab', { name: 'Account' }).click();
  await page.getByTestId('account-password-change').click();
  await page.getByTestId('account-current-password').fill(TEST_CREDENTIALS.password);
  await page.getByTestId('account-new-password').fill('too-short');
}

/** Sends the form and resolves once the daemon has answered about the password itself. */
async function passwordRefused(page: Page): Promise<void> {
  const answered = page.waitForResponse(
    (r) => r.url().endsWith('/api/v1/auth/password') && r.status() === 400,
  );
  await page.getByTestId('account-confirm').click();
  await answered;
}

test('an account action after an idle spell renews the session first', async ({
  page,
  context,
  request,
}) => {
  await withAdministrator(request, async (baseURL) => {
    await signInAsAdministrator(context, baseURL);
    await page.goto(`${baseURL}/runtime`);
    await fillRefusedPassword(page);
    await context.clearCookies({ name: 'niac_access' });
    await passwordRefused(page);
    await expect(page.getByTestId('login-title')).toHaveCount(0);
  });
});

test('a tab goes on after another tab renewed the session', async ({ page, context, request }) => {
  await withAdministrator(request, async (baseURL) => {
    await signInAsAdministrator(context, baseURL);
    await page.goto(`${baseURL}/runtime`);
    await fillRefusedPassword(page);
    await passwordRefused(page);

    // The other tab renews the session for both while this one is quiet, so
    // this one still holds the CSRF token of the session that was replaced.
    await page.route('**/api/**', (route) => route.abort());
    await context.clearCookies({ name: 'niac_access' });
    const other = await context.newPage();
    await other.goto(`${baseURL}/runtime`);
    await expect(other.getByTestId('sidebar-desktop')).toBeVisible();
    await page.unroute('**/api/**');

    await passwordRefused(page);
    await expect(page.getByTestId('login-title')).toHaveCount(0);
  });
});

test('signing out after another tab renewed the session ends it', async ({
  page,
  context,
  request,
}) => {
  await withAdministrator(request, async (baseURL) => {
    await signInAsAdministrator(context, baseURL);
    await page.goto(`${baseURL}/runtime`);
    await fillRefusedPassword(page);
    await passwordRefused(page);
    await page.getByTestId('settings-drawer-close').click();
    await expect(page.getByTestId('settings-drawer')).toHaveCount(0);

    // The tabs share the cookies, and this one still holds the CSRF token of
    // the access token that the renewal replaced.
    const renewed = await context.request.post(`${baseURL}/api/v1/auth/refresh`);
    expect(renewed.status()).toBe(200);
    await page.getByTestId('sidebar-desktop').getByTestId('rail-sign-out').click();
    await expect(page.getByTestId('login-title')).toBeVisible();
    expect(await sessionStatus(context, baseURL)).toBe(401);
    await expect(page.getByTestId('login-notice')).toHaveCount(0);

    await page.reload();
    await expect(page.getByTestId('login-title')).toBeVisible();
  });
});

for (const [answer, sessionAfter] of [
  ['accepted', 401],
  ['refused with 401', 200],
] as const) {
  test(`an unconfirmed sign-out offers no sign-in until it is ${answer}`, async ({
    page,
    context,
    request,
  }) => {
    await withAdministrator(request, async (baseURL) => {
      await signInAsAdministrator(context, baseURL);
      await page.goto(`${baseURL}/runtime`);
      await page.route('**/api/v1/auth/logout', (route) => route.abort());
      await page.getByTestId('sidebar-desktop').getByTestId('rail-sign-out').click();
      const unconfirmed = page.getByTestId('sign-out-unconfirmed');
      await expect(unconfirmed).toBeVisible();
      await expect(page.getByTestId('login-title')).toHaveCount(0);
      expect(await sessionStatus(context, baseURL)).toBe(200);

      await page.unroute('**/api/v1/auth/logout');
      if (answer !== 'accepted') {
        await page.route('**/api/v1/auth/logout', (route) =>
          route.fulfill({ status: 401, json: { code: 'unauthenticated', message: 'Sign in.' } }),
        );
      }
      await unconfirmed.getByRole('button', { name: 'Retry' }).click();
      await expect(page.getByTestId('login-title')).toBeVisible();
      await expect(page.getByTestId('login-notice')).toHaveCount(0);
      // The 401 is made up here, so the daemon still has that session.
      expect(await sessionStatus(context, baseURL)).toBe(sessionAfter);
    });
  });
}

test('a renewal the daemon is too busy for says so, and Retry keeps the session', async ({
  page,
  context,
  request,
}) => {
  await withAdministrator(request, async (baseURL) => {
    await signInAsAdministrator(context, baseURL);
    await context.clearCookies({ name: 'niac_access' });
    await context.route('**/api/v1/auth/refresh', (route) =>
      route.fulfill({
        status: 429,
        headers: { 'Retry-After': '1' },
        json: { code: 'rate_limited', message: 'Too many attempts from this address.' },
      }),
    );
    await page.goto(`${baseURL}/runtime`);
    await expect(page.getByTestId('auth-unreachable-error')).toContainText('Too many attempts');
    await expect(page.getByTestId('login-title')).toHaveCount(0);

    await context.unroute('**/api/v1/auth/refresh');
    await page.getByTestId('action-error-retry').click();
    await expect(page.getByTestId('sidebar-desktop')).toBeVisible();
  });
});

test('changing the password keeps this session and ends the others', async ({
  page,
  context,
  browser,
  request,
}) => {
  await withAdministrator(request, async (baseURL) => {
    const other = await browser.newContext(FRESH);
    await signInAsAdministrator(other, baseURL);
    await signInAsAdministrator(context, baseURL);

    await page.goto(`${baseURL}/runtime`);
    await page.getByTestId('sidebar-desktop').getByTestId('rail-settings').click();
    await page.getByTestId('settings-drawer').getByRole('tab', { name: 'Account' }).click();
    await page.getByTestId('account-password-change').click();
    const change = async (current: string) => {
      await page.getByTestId('account-current-password').fill(current);
      await page.getByTestId('account-new-password').fill(NEW_PASSWORD);
      await page.getByTestId('account-confirm').click();
    };

    // A wrong current password is refused on its field, and changes nothing.
    await change('not the password at all');
    await expect(page.getByTestId('account-current-password')).toHaveAttribute(
      'aria-invalid',
      'true',
    );
    expect(await sessionStatus(other, baseURL)).toBe(200);

    await change(TEST_CREDENTIALS.password);
    await expect(page.getByTestId('account-success')).toBeVisible();
    expect(await sessionStatus(other, baseURL)).toBe(401);
    await other.close();

    await page.reload();
    await expect(page.getByTestId('sidebar-desktop')).toBeVisible();
    await page.getByTestId('rail-sign-out').click();
    expect(await submit(page, TEST_CREDENTIALS.password)).toBe(401);
    await expect(page.getByTestId('login-error')).toBeVisible();
    expect(await submit(page, NEW_PASSWORD)).toBe(200);
    await expect(page.getByTestId('sidebar-desktop')).toBeVisible();
  });
});

test('a password reset from the host ends every session', async ({
  page,
  context,
  browser,
  request,
}) => {
  await withAdministrator(request, async (baseURL, root) => {
    const open = await browser.newContext(FRESH);
    await signInAsAdministrator(open, baseURL);

    // Creating the file is the request; the daemon answers with a token beside it.
    await writeFile(join(root, 'auth-recovery', 'recover'), '');
    await page.goto(baseURL);
    await page.getByTestId('login-forgot').click();
    const reset = async (token: string) => {
      await page.getByTestId('recovery-token').fill(token);
      await page.getByTestId('new-password').fill(NEW_PASSWORD);
      await page.getByTestId('confirm-password').fill(NEW_PASSWORD);
      await page.getByTestId('recovery-submit').click();
    };
    const tokenFile = join(root, 'auth-recovery', 'recovery-token');
    await expect(page.getByTestId('recovery-token-command')).toContainText(tokenFile);

    await reset('not-the-token');
    await expect(page.getByTestId('recovery-error')).toBeVisible();
    expect(await sessionStatus(open, baseURL)).toBe(200);

    await reset((await readFile(tokenFile, 'utf8')).trim());
    await expect(page.getByTestId('login-notice')).toContainText('1 API token still works.');
    // The reset opens no session of its own.
    expect(await sessionStatus(open, baseURL)).toBe(401);
    expect(await sessionStatus(context, baseURL)).toBe(401);
    await open.close();

    expect(await submit(page, TEST_CREDENTIALS.password)).toBe(401);
    await expect(page.getByTestId('login-error')).toBeVisible();
    expect(await submit(page, NEW_PASSWORD)).toBe(200);
    await expect(page.getByTestId('sidebar-desktop')).toBeVisible();
  });
});
