import type { Page } from '@playwright/test';

/**
 * Shared E2E helpers — niac flavor.
 *
 * niac signs a human in with its one administrator account (setup code on
 * first start, then username and password). auth.e2e.ts drives that journey
 * end to end against a daemon of its own. Every other suite authenticates the
 * way automation does: the daemons the configs start load an admin-scoped API
 * token, and the browser presents it as a bearer on every request, so a spec
 * about the topology page does not also test sign-in. The file shape
 * (TEST_CREDENTIALS, AUTH_STORAGE_STATE, disableAnimations) is kept parallel
 * to seed and stem.
 *
 * Each repo owns its own copy — do not import from seed/stem.
 */

/** The administrator auth.e2e.ts creates on a fresh daemon. */
export const TEST_CREDENTIALS = {
  username: 'admin',
  password: 'niac e2e violet umbrella marching 42', // gitleaks:allow — local test fixture
} as const;

/** The admin-scoped API token every E2E daemon except the sign-in one loads. */
export const E2E_ADMIN_TOKEN = 'niac-e2e-admin-token'; // gitleaks:allow — local test fixture

/** Presented by the browser and the request fixture on every call. */
export const E2E_AUTH_HEADERS = { Authorization: `Bearer ${E2E_ADMIN_TOKEN}` } as const;

/**
 * Shell that writes the token file into the directory named by the shell
 * variable rootVar, and the daemon flag that loads it. The file is 0600, as
 * the daemon requires.
 */
export function tokenFileShell(rootVar: string): { setup: string; flag: string } {
  const file = `"$${rootVar}/tokens.json"`;
  const json = JSON.stringify({ tokens: [{ value: E2E_ADMIN_TOKEN, scope: 'admin' }] });
  return {
    setup: `printf '%s' '${json}' > ${file} && chmod 600 ${file} && `,
    flag: ` --token-file ${file}`,
  };
}

/**
 * Path (relative to `ui/`) where global-setup persists the (empty) storage
 * state. Mirrors the seed/stem path so per-spec storageState overrides use
 * the same literal.
 */
export const AUTH_STORAGE_STATE = 'playwright/.auth/user.json';

/**
 * Disable CSS transitions/animations on the page. The dropdown,
 * drawer, and topology-graph transitions otherwise race Playwright's
 * scroll-into-view + actionability checks under parallel CI load,
 * causing intermittent click failures on deep elements. Must be
 * called before `page.goto()` so the style installs on every
 * navigation.
 */
export async function disableAnimations(page: Page): Promise<void> {
  await page.addInitScript(() => {
    const style = document.createElement('style');
    style.textContent =
      '*,*::before,*::after{transition:none!important;animation:none!important;scroll-behavior:auto!important}';
    document.documentElement.appendChild(style);
  });
}
