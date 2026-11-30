import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { defineConfig } from '@playwright/test';
import baseConfig from './playwright.config';

const authPort = '18446';

// The sign-in journey needs the daemon's data directory: the setup code is
// read from it, as an operator would on the host. The runner and its workers
// load this file separately, so the first load creates the directory and
// hands it to the rest through the environment.
process.env.NIAC_AUTH_E2E_ROOT ??= mkdtempSync(join(tmpdir(), 'niac-auth-'));
const authRoot = process.env.NIAC_AUTH_E2E_ROOT;

export default defineConfig({
  ...baseConfig,
  // Spreading baseConfig carries its reporter array over, which would send this
  // suite's JSON to the same results.json the main run writes -- the second run
  // would overwrite the first and hide its flakes. Distinct file, so the flake
  // budget can glob both and see the whole picture.
  reporter: [['list'], ['json', { outputFile: 'playwright-report/results-auth.json' }]],
  testMatch: 'auth.e2e.ts',
  globalSetup: undefined,
  // Derived from baseConfig rather than restated, so the two-engine policy
  // is stated once. testIgnore is stripped because the config-level testMatch
  // above already scopes this run to one file. The engines share one daemon
  // and one account, so they run one after the other.
  projects: (baseConfig.projects ?? []).map(({ testIgnore: _testIgnore, ...project }) => project),
  fullyParallel: false,
  workers: 1,
  use: {
    ...baseConfig.use,
    baseURL: `https://127.0.0.1:${authPort}`,
    ignoreHTTPSErrors: true,
    storageState: undefined,
    // A browser with no credential but the one it signs in for.
    extraHTTPHeaders: {},
  },
  webServer: {
    command:
      `cd .. && trap 'rm -rf "${authRoot}"' EXIT && trap 'exit 143' TERM && ` +
      `NIAC_LIBRARY_ROOT="${authRoot}/library" NIAC_CONFIGS_DIR="${authRoot}/configs" ` +
      // The dry run and the approved interface let the signed-in journey
      // reach a running simulation without capture privileges.
      `NIAC_E2E_DRY_RUN_SIMULATION=1 ./niac daemon --listen 127.0.0.1:${authPort} --storage disabled ` +
      `--cert-dir "${authRoot}/certs" --attachment-policy e2e-dry-run0=direct`,
    url: `https://127.0.0.1:${authPort}/__version`,
    reuseExistingServer: false,
    gracefulShutdown: { signal: 'SIGTERM', timeout: 5000 },
    timeout: 120000,
    ignoreHTTPSErrors: true,
  },
});
