import { defineConfig } from '@playwright/test';
import { tokenFileShell } from './e2e/helpers/auth';
import base from './playwright.config';

const baseURL = 'https://127.0.0.1:20446';

const tokens = tokenFileShell('unsaved_root');

export default defineConfig({
  ...base,
  testMatch: ['first-run.acceptance.ts', 'unsaved-changes.acceptance.ts'],
  globalSetup: undefined,
  fullyParallel: false,
  // Derived from the base matrix rather than restated: this file once carried
  // its own five-engine list while the base ran a different eight (#2247).
  projects: (base.projects ?? []).map(({ testIgnore: _testIgnore, ...project }) => project),
  workers: 1,
  retries: 0,
  reporter: [['list'], ['json', { outputFile: 'playwright-report/results-unsaved.json' }]],
  use: { ...base.use, baseURL, storageState: undefined, ignoreHTTPSErrors: true },
  webServer: {
    command:
      `cd .. && unsaved_root=$(mktemp -d "\${TMPDIR:-/tmp}/niac-unsaved.XXXXXX") && ` +
      "trap 'rm -rf \"$unsaved_root\"' EXIT && trap 'exit 143' TERM && " +
      tokens.setup +
      'NIAC_LIBRARY_ROOT="$unsaved_root/library" NIAC_CONFIGS_DIR="$unsaved_root/configs" ' +
      'NIAC_E2E_DRY_RUN_SIMULATION=1 ./niac daemon ' +
      '--listen 127.0.0.1:20446 --storage disabled --attachment-policy e2e-dry-run0=access:200' +
      tokens.flag,
    url: `${baseURL}/__version`,
    reuseExistingServer: false,
    gracefulShutdown: { signal: 'SIGTERM', timeout: 5000 },
    ignoreHTTPSErrors: true,
  },
});
