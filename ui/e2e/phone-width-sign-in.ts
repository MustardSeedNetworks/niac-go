/**
 * The phone-width gate's setup-command (MustardSeedNetworks/.github
 * phone-width.yml): claim the fresh E2E daemon with the setup code from its
 * data directory and write the session to STORAGE_STATE, so the gate visits
 * each route signed in rather than judging the sign-in screen. The setup
 * request answers with the session cookies, which land in the context's jar.
 *
 * The browser comes from the gate's own Playwright, not ui/'s: the gate
 * installs a build for its pinned driver only and passes that driver's
 * node_modules as NODE_PATH, so require() is anchored there. Run under plain
 * `node`, so imports carry `.ts`.
 */
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { join, resolve } from 'node:path';
import process from 'node:process';

import { TEST_CREDENTIALS } from './helpers/auth.ts';

const {
  BASE_URL: baseURL,
  STORAGE_STATE: outPath,
  NODE_PATH: gateModules,
  NIAC_E2E_DATA_ROOT: dataRoot,
} = process.env;
if (!baseURL || !outPath || !gateModules || !dataRoot) {
  process.stderr.write('BASE_URL, STORAGE_STATE, NODE_PATH and NIAC_E2E_DATA_ROOT are required\n');
  process.exit(2);
}
const { chromium } = createRequire(resolve(gateModules, '..', 'package.json'))(
  'playwright',
) as typeof import('playwright');

const code = (await readFile(join(dataRoot, 'auth-setup', 'setup-code'), 'utf8')).trim();
const browser = await chromium.launch();
try {
  const context = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
  const response = await context.request.post('/api/v1/setup/complete', {
    data: { code, username: TEST_CREDENTIALS.username, password: TEST_CREDENTIALS.password },
  });
  if (!response.ok()) {
    throw new Error(`setup failed: ${response.status()} ${await response.text()}`);
  }
  await context.storageState({ path: outPath });
} finally {
  await browser.close();
}
