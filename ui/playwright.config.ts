import { defineConfig, devices } from '@playwright/test';
import { E2E_AUTH_HEADERS, tokenFileShell } from './e2e/helpers/auth';

if (process.env.FORCE_COLOR) {
  delete process.env.NO_COLOR;
}

const e2ePort = process.env.E2E_PORT ?? '18445';
const e2ePortNumber = Number(e2ePort);
if (!/^\d+$/.test(e2ePort) || e2ePortNumber < 1 || e2ePortNumber > 65535) {
  throw new Error('E2E_PORT must be a numeric TCP port between 1 and 65535');
}
const e2eHost = '127.0.0.1';
// The synthetic interface the dry-run daemon binds. Shared with the specs so
// the attachment policy below and the interface they select cannot drift.
export const e2eSimInterface = process.env.E2E_SIM_INTERFACE ?? 'e2e-dry-run0';
const baseURL = process.env.E2E_BASE_URL ?? `https://${e2eHost}:${e2ePort}`;
const e2eTokens = tokenFileShell('e2e_root');

/**
 * Playwright E2E Test Configuration
 *
 * End-to-end testing for NIAC user flows:
 * - Device management
 * - SNMP capture
 * - Template editing
 * - Replay functionality
 * - Network simulation
 *
 * Engines: Chromium and WebKit, the fleet policy in
 * msn-docs-internal/05-Engineering/E2E_CONVENTIONS.md. Chromium stands in for
 * Chrome and Edge (both Blink); WebKit stands in for Safari. Actual Safari
 * remains a manual release-candidate gate because Playwright drives WebKit
 * rather than Safari itself.
 */
export default defineConfig({
  testDir: './e2e',
  // Playwright 1.60 captures git diffs by default in CI. On PRs this runs a
  // shallow fetch for the base SHA, which can fail before tests execute.
  captureGitInfo: { commit: true, diff: false },
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  // One retry diagnoses intermittent failures; CI's zero-flake budget still
  // rejects a retry-pass.
  // Leave capacity for browser rendering, trace capture and the real daemon.
  // Four workers delayed WebKit actionability enough to exhaust the wizard
  // journey's deadline even while its API requests remained responsive.
  retries: process.env.CI ? 1 : 0,
  workers: process.env.CI ? 2 : undefined,
  // 60s per test. A few journeys raise this with test.setTimeout. The suite
  // cap is under the e2e job's timeout-minutes: 25, so a hung run fails inside
  // Playwright and the report upload and flake budget still run.
  timeout: 60_000,
  globalTimeout: 20 * 60 * 1000,
  expect: {
    timeout: 10000,
  },
  globalSetup: './e2e/global-setup.ts',
  reporter: [
    ['html', { outputFolder: 'playwright-report' }],
    ['list'],
    ['json', { outputFile: 'playwright-report/results.json' }],
  ],
  use: {
    baseURL,
    // The app follows the OS until the operator picks a side. The suite's
    // expectations (and the audit captures) were written against the dark
    // palette, so the emulated OS preference is dark; shell-top.spec.ts covers
    // light and the persisted override explicitly.
    colorScheme: 'dark',
    storageState: 'playwright/.auth/user.json',
    // Every daemon these suites start loads the admin API token; see
    // e2e/helpers/auth.ts. Sign-in itself is auth.e2e.ts's job.
    extraHTTPHeaders: E2E_AUTH_HEADERS,
    // Keep the failing attempt; a trace of a successful retry cannot explain a flake.
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'on-first-retry',
    // Default: gated to local dev only. CI MUST hit real TLS per
    // E2E_CONVENTIONS. The PLAYWRIGHT_IGNORE_HTTPS_ERRORS env var is
    // the documented escape hatch — used in CI when the backend's
    // self-signed cert can't be added to the runner's trust store
    // (most cases today, since the daemon auto-generates a self-signed
    // cert on first start with no CA-signing step). The CI workflow
    // sets this env var explicitly; locally it's unset and dev
    // ignores HTTPS errors implicitly.
    ignoreHTTPSErrors: process.env.PLAYWRIGHT_IGNORE_HTTPS_ERRORS === 'true' || !process.env.CI,
  },
  projects: [
    // Two engines, by fleet policy (E2E_CONVENTIONS.md "Browser coverage").
    // This list once grew to eight -- Firefox, installed Chrome and Edge, and
    // three phone/tablet presets -- each justified by docs/WEBUI.md rather
    // than the fleet doc (#2247). Narrow layouts are covered by a viewport
    // inside app-shell.mobile.spec.ts on these same engines, not by a device
    // project: the obligation is a responsive layout, not a phone.
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
    },
    {
      name: 'webkit',
      // three-way-authoring drives a *started* simulation, and the daemon
      // serves one at a time -- a second concurrent start answers 409. Running
      // it on both engines at once would have the projects stopping each
      // other's session, which is a race, not coverage. The UI half of the
      // same journey runs on both engines via wizard-authoring.spec.ts.
      testIgnore: [/three-way-authoring\.spec\.ts/],
      use: { ...devices['Desktop Safari'] },
    },
  ],
  // Explicit E2E_BASE_URL adopts an operator-managed daemon (CI uses 8445).
  // Otherwise Playwright owns the make-built HTTPS daemon and tears it down.
  webServer: process.env.E2E_BASE_URL
    ? undefined
    : {
        command:
          // The attachment policy is what lets an E2E reach *start*: a
          // binding with no approving policy fails preflight with
          // attachment_policy_denied, by design, so without this the
          // authoring journeys could only be driven as far as review.
          `cd .. && e2e_root=$(mktemp -d "\${TMPDIR:-/tmp}/niac-browser.XXXXXX") && ` +
          "trap 'rm -rf \"$e2e_root\"' EXIT && trap 'exit 143' TERM && " +
          e2eTokens.setup +
          'NIAC_LIBRARY_ROOT="$e2e_root/library" NIAC_CONFIGS_DIR="$e2e_root/configs" ' +
          `NIAC_E2E_DRY_RUN_SIMULATION=1 ./niac daemon --listen ${e2eHost}:${e2ePort} ` +
          `--storage disabled --attachment-policy ${e2eSimInterface}=access:200${e2eTokens.flag}`,
        url: `${baseURL}/__version`,
        reuseExistingServer: false,
        gracefulShutdown: { signal: 'SIGTERM', timeout: 5000 },
        timeout: 120000,
        ignoreHTTPSErrors: true,
      },
});
