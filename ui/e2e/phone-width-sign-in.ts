/**
 * The phone-width gate's setup-command (MustardSeedNetworks/.github
 * phone-width.yml). The shared runner launches the gate's own browser and
 * saves the session; niac signs in by claiming the fresh E2E daemon with the
 * setup code from its data directory. The setup request answers with the
 * session cookies, which land in the context's jar. Run under plain `node`, so
 * relative imports carry `.ts`.
 */
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import process from 'node:process';
import { runPhoneWidthSetup } from '@mustardseednetworks/ui-shared/e2e/phoneWidth';

import { TEST_CREDENTIALS } from './helpers/auth.ts';

const dataRoot = process.env.NIAC_E2E_DATA_ROOT;
if (!dataRoot) {
  process.stderr.write('NIAC_E2E_DATA_ROOT is required\n');
  process.exit(2);
}

await runPhoneWidthSetup(async (context) => {
  const code = (await readFile(join(dataRoot, 'auth-setup', 'setup-code'), 'utf8')).trim();
  const response = await context.request.post('/api/v1/setup/complete', {
    data: {
      code,
      username: TEST_CREDENTIALS.username,
      password: TEST_CREDENTIALS.password,
      // A test daemon never looks for releases.
      updates: 'off',
    },
  });
  if (!response.ok()) {
    throw new Error(`setup failed: ${response.status()} ${await response.text()}`);
  }
});
