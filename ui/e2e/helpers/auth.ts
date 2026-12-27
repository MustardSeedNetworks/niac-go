/**
 * Shared E2E helpers — niac flavor.
 *
 * niac signs a human in with its one administrator account (setup code on
 * first start, then username and password). auth.e2e.ts drives that journey
 * end to end against a daemon of its own. Every other suite authenticates the
 * way automation does: the daemons the configs start load an admin-scoped API
 * token, and the browser presents it as a bearer on every request, so a spec
 * about the topology page does not also test sign-in. AUTH_STORAGE_STATE
 * and disableAnimations come from @mustardseednetworks/ui-shared/e2e/auth.
 */

import { createHash } from 'node:crypto';

/** The administrator auth.e2e.ts creates on a fresh daemon. */
export const TEST_CREDENTIALS = {
  username: 'admin',
  password: 'niac e2e violet umbrella marching 42', // gitleaks:allow — local test fixture
} as const;

/** The admin-scoped API token every E2E daemon except the sign-in one loads. */
export const E2E_ADMIN_TOKEN = 'niac-e2e-admin-token'; // gitleaks:allow — local test fixture

/** Presented by the browser and the request fixture on every call. */
export const E2E_AUTH_HEADERS = { Authorization: `Bearer ${E2E_ADMIN_TOKEN}` } as const;

/** What the daemon's token file holds for E2E_ADMIN_TOKEN: its digest. */
export function tokenFileContent(): string {
  const sha256 = createHash('sha256').update(E2E_ADMIN_TOKEN).digest('hex');
  return JSON.stringify({ format: 1, tokens: [{ name: 'e2e', sha256, scope: 'admin' }] });
}

/**
 * Shell that writes the token file into the directory named by the shell
 * variable rootVar, and the daemon flag that loads it. The file is 0600, as
 * the daemon requires.
 */
export function tokenFileShell(rootVar: string): { setup: string; flag: string } {
  const file = `"$${rootVar}/tokens.json"`;
  const json = tokenFileContent();
  return {
    setup: `printf '%s' '${json}' > ${file} && chmod 600 ${file} && `,
    flag: ` --token-file ${file}`,
  };
}
