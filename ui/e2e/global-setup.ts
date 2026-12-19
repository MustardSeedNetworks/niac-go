import { mkdir, writeFile } from 'node:fs/promises';
import { dirname } from 'node:path';
import { AUTH_STORAGE_STATE } from '@mustardseednetworks/ui-shared/e2e/auth';

/**
 * Playwright globalSetup — runs ONCE per test process before any
 * test fixtures spawn.
 *
 * The suites this setup serves authenticate with the admin API token the
 * daemon loads (see e2e/helpers/auth.ts), so there is no session to mint.
 * It writes an empty-but-well-formed storage state to `AUTH_STORAGE_STATE`
 * so `playwright.config.ts`'s `use.storageState` resolves, and so specs that
 * mirror the seed/stem shape (`test.use({ storageState: AUTH_STORAGE_STATE })`)
 * keep working.
 *
 * No login, no API calls — just a literal empty state file.
 */
export default async function globalSetup(): Promise<void> {
  const path = AUTH_STORAGE_STATE;
  await mkdir(dirname(path), { recursive: true });
  await writeFile(path, JSON.stringify({ cookies: [], origins: [] }, null, 2));
}
