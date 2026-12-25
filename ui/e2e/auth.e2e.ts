import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { type BrowserContext, expect, type Page, test } from '@playwright/test';
import { TEST_CREDENTIALS } from './helpers/auth';

// One daemon, one account, driven the way an operator meets it: first-run
// setup with the code read from the host, then sign-out and sign-in. The
// engines run in turn against the same daemon, so whichever runs first sets
// the account up and the other signs in to it.

const root = process.env.NIAC_AUTH_E2E_ROOT ?? '';

async function cookie(context: BrowserContext, name: string) {
  return (await context.cookies()).find((c) => c.name === name);
}

async function signIn(page: Page, password: string) {
  await expect(page.getByTestId('login-title')).toBeVisible();
  await page.getByTestId('login-username').fill(TEST_CREDENTIALS.username);
  await page.getByTestId('login-password').fill(password);
  await page.getByTestId('login-submit').click();
}

test('first-run setup, sign-out and sign-in with the administrator account', async ({
  page,
  context,
  request,
}) => {
  expect(root, 'playwright.auth.config.ts sets NIAC_AUTH_E2E_ROOT').not.toBe('');
  // Arrive the way `niac setup link` sends an operator: the code rides in the
  // fragment, which is cleared, and the app starts at /.
  await page.goto('/setup#code=not-the-code');

  const setup = page.getByTestId('setup-title');
  const login = page.getByTestId('login-title');
  await expect(setup.or(login)).toBeVisible();
  await expect(page).toHaveURL(/\/$/);

  if (await setup.isVisible()) {
    // The Updates step's submit is the claim; a test daemon never looks for
    // releases, so it takes Off.
    const claim = async () => {
      await page.getByTestId('setup-continue').click();
      await page.getByTestId('setup-updates-off').check();
      await page.getByTestId('setup-submit').click();
    };

    // The link carried the code, so there is no field for it.
    await expect(page.getByTestId('setup-code')).toHaveCount(0);
    await expect(page.getByTestId('setup-username')).toHaveValue(TEST_CREDENTIALS.username);
    await page.getByTestId('setup-password').fill(TEST_CREDENTIALS.password);
    await page.getByTestId('setup-continue').click();
    await expect(page.getByTestId('setup-updates-on')).toBeChecked();
    await page.getByTestId('setup-back').click();
    await claim();
    // A refused code returns to the Account step with the reason on the field,
    // which now asks for the code.
    await expect(page.getByText('The setup code does not match or has expired.')).toBeVisible();

    // The field shows the exact command that prints the file on this host;
    // the code itself never crosses the network.
    const codeFile = join(root, 'auth-setup', 'setup-code');
    const command = page.getByTestId('setup-code-command');
    await expect(command).toContainText(codeFile);
    await expect(command).toContainText('cat ');
    await expect(command).toContainText('In a terminal on the NIAC host, run:');
    const code = (await readFile(codeFile, 'utf8')).trim();

    // A refused username leaves the code valid for the next try.
    await page.getByTestId('setup-code').fill(code);
    await page.getByTestId('setup-username').fill('two words');
    await claim();
    await expect(page.getByText('That username is not valid.')).toBeVisible();

    await page.getByTestId('setup-username').fill(TEST_CREDENTIALS.username);
    await claim();
    // The claim signed in; the Secure step offers an authenticator app, which
    // account-totp.spec.ts enrols. The last step offers the host's interfaces;
    // approving one can wait for Settings, so continuing opens the app.
    await page.getByTestId('setup-secure-skip').click();
    await page.getByTestId('setup-readiness-continue').click();
    await expect(page.getByTestId('sidebar-desktop')).toBeVisible();
    const update = await page.request.get('/api/v1/update');
    expect(((await update.json()) as { settings: { mode: string } }).settings.mode).toBe('off');
  } else {
    await signIn(page, TEST_CREDENTIALS.password);
  }

  await expect(page.getByTestId('sidebar-desktop')).toBeVisible();
  await expect(page.getByTestId('page-header-title')).toHaveText('Dashboard');

  // The session is HttpOnly, Secure, SameSite=Strict cookies; nothing is stored
  // where page script can read it.
  const access = await cookie(context, 'niac_access');
  expect(access?.httpOnly).toBe(true);
  expect(access?.secure).toBe(true);
  expect(access?.sameSite).toBe('Strict');
  const stored = await page.evaluate(() => [
    ...Object.keys({ ...localStorage }),
    ...Object.keys({ ...sessionStorage }),
  ]);
  expect(stored.some((key) => /token|session|auth/i.test(key))).toBe(false);

  // A reload keeps the session.
  await page.reload();
  await expect(page.getByTestId('page-header-title')).toHaveText('Dashboard');

  const refresh = await cookie(context, 'niac_refresh');
  expect(refresh).toBeDefined();
  await page.getByTestId('rail-sign-out').click();
  await expect(login).toBeVisible();
  await expect(page.getByTestId('login-notice')).toHaveCount(0);

  // Sign-out ended the session on the server: its refresh token is refused.
  const replay = await request.post('/api/v1/auth/refresh', {
    headers: { Cookie: `niac_refresh=${refresh?.value}` },
  });
  expect(replay.status()).toBe(401);
  expect((await request.get('/api/v1/auth/scope')).status()).toBe(401);

  await signIn(page, 'not the password at all');
  await expect(page.getByTestId('login-error')).toBeVisible();

  await signIn(page, TEST_CREDENTIALS.password);
  await expect(page.getByTestId('page-header-title')).toHaveText('Dashboard');

  // A write after the 15-minute access cookie has gone refreshes the session
  // from the refresh cookie instead of signing the operator out.
  await page.goto('/alerts');
  await expect(page.getByTestId('alert-packet-threshold')).toBeEditable();
  await context.clearCookies({ name: 'niac_access' });
  // The engines share the daemon, so each writes a value the other did not.
  const threshold = test.info().project.name === 'webkit' ? '4343' : '4242';
  await page.getByTestId('alert-packet-threshold').fill(threshold);
  const saved = page.waitForResponse(
    (response) =>
      response.url().endsWith('/api/v1/alerts') &&
      response.request().method() === 'PUT' &&
      response.ok(),
  );
  await page.getByRole('button', { name: 'Save alerts' }).click();
  await saved;
  await expect(page.getByText('Alert configuration saved')).toBeVisible();
  expect(await cookie(context, 'niac_access')).toBeDefined();
  await expect(page.getByTestId('login-title')).toHaveCount(0);
});

// A refresh token works once, so a reload that loses the renewal's answer
// used to leave the page with a spent one and sign the operator out (#3744).
test('a reload keeps the session when the access cookie has expired, during a renewal too', async ({
  page,
  context,
}) => {
  await page.goto('/');
  await signIn(page, TEST_CREDENTIALS.password);
  const title = page.getByTestId('page-header-title');
  await expect(title).toHaveText('Dashboard');

  await context.clearCookies({ name: 'niac_access' });
  await page.reload();
  await expect(title).toHaveText('Dashboard');

  // Reload again before the renewal's answer is in. The page does it itself as
  // it sends the renewal: asked for from here, the reload can reach Chromium
  // while it still switches pages. It starts from a blank page, because the old
  // one could renew first. This daemon answers before the page is gone, so only
  // `keepalive` tells whether a slower answer would still count: without it the
  // page does not reload, and the last check fails.
  await page.addInitScript(() => {
    const send = window.fetch;
    window.fetch = (input, init) => {
      const answer = send(input, init);
      const renewal = String(input).endsWith('/auth/refresh') && init?.keepalive;
      if (renewal && sessionStorage.getItem('reload-once')) {
        sessionStorage.removeItem('reload-once');
        document.documentElement.dataset.left = '';
        window.location.reload();
      }
      return answer;
    };
  });
  await page.evaluate(() => sessionStorage.setItem('reload-once', 'yes'));
  await page.goto('about:blank');
  await context.clearCookies({ name: 'niac_access' });
  await page.goto('/');
  await expect(page.locator('html:not([data-left])').getByTestId('page-header-title')).toHaveText(
    'Dashboard',
  );
  await expect(page.getByTestId('login-title')).toHaveCount(0);
  expect(await page.evaluate(() => sessionStorage.getItem('reload-once'))).toBeNull();
});

// Owner report 2026-11-30 (Safari, 0.131.1): every Start click was refused
// with csrf_token_invalid and shown as a flash. Signed in the way an operator
// is -- session cookies, no bearer -- each write of the start journey
// (attachments, preflight, start, stop) must carry a CSRF token the daemon
// accepts, on both engines.
test('a signed-in operator starts and stops a simulation from the Simulation page', async ({
  page,
}) => {
  await page.goto('/runtime');
  await signIn(page, TEST_CREDENTIALS.password);
  await expect(page.getByTestId('interface-e2e-dry-run0')).toContainText('approved (direct)');

  await page.getByTestId('runtime-interface').selectOption('e2e-dry-run0');
  await page.getByTestId('start-panel-scenario').selectOption('basic-network');
  await page.getByTestId('wizard-preflight-check').click();
  await page.getByTestId('wizard-preflight-start').click();

  await expect(page.getByTestId('running-simulation-card')).toBeVisible();
  await expect(page.getByTestId('start-error')).toHaveCount(0);
  await expect(page.getByRole('alert')).toHaveCount(0);

  // The engines share the daemon; leave it idle for the next one.
  await page.getByTestId('runtime-stop').click();
  await page
    .getByTestId('confirm-dialog')
    .getByRole('button', { name: 'Stop', exact: true })
    .click();
  await expect(page.getByTestId('running-simulation-card')).toHaveCount(0);
});
