import { defineConfig } from '@playwright/test';
import { tokenFileShell } from './e2e/helpers/auth';
import baseConfig from './playwright.config';

const baseURL = 'https://127.0.0.1:22445';

const tokens = tokenFileShell('query_library');

export default defineConfig({
  ...baseConfig,
  testMatch: 'shared-resources.query.ts',
  globalSetup: undefined,
  fullyParallel: false,
  workers: 1,
  reporter: [['list'], ['json', { outputFile: 'playwright-report/results-query.json' }]],
  // The config-level testMatch above scopes this run to one file, so the
  // base projects' own filters are stripped rather than inherited.
  projects: (baseConfig.projects ?? []).map(
    ({ testMatch: _testMatch, testIgnore: _testIgnore, ...project }) => project,
  ),
  use: { ...baseConfig.use, baseURL, storageState: undefined, ignoreHTTPSErrors: true },
  webServer: {
    command:
      `cd .. && query_library=$(mktemp -d "\${TMPDIR:-/tmp}/niac-query.XXXXXX") && ` +
      "trap 'rm -rf \"$query_library\"' EXIT && trap 'exit 143' TERM && " +
      tokens.setup +
      'NIAC_LIBRARY_ROOT="$query_library/library" NIAC_CONFIGS_DIR="$query_library/configs" ' +
      'NIAC_E2E_DRY_RUN_SIMULATION=1 ./niac daemon --listen 127.0.0.1:22445 ' +
      '--storage disabled --attachment-policy e2e-query-a=access:200 ' +
      '--attachment-policy e2e-query-b=access:201' +
      tokens.flag,
    url: `${baseURL}/__version`,
    reuseExistingServer: false,
    gracefulShutdown: { signal: 'SIGTERM', timeout: 5000 },
    timeout: 120000,
    ignoreHTTPSErrors: true,
  },
});
