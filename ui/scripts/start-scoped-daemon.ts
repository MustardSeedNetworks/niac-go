import { spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const directory = mkdtempSync(join(tmpdir(), 'niac-scope-e2e-'));
const tokenFile = join(directory, 'tokens.json');
const tokens = ['read-only', 'read-write', 'admin'].map((scope) => ({
  name: scope,
  sha256: createHash('sha256').update(`niac-scope-test-${scope}`).digest('hex'),
  scope,
}));
writeFileSync(tokenFile, JSON.stringify({ format: 1, tokens }), { mode: 0o600 });
const child = spawn(
  '../niac',
  // Every start needs an approved binding; this is the interface the
  // permissions spec starts on.
  [
    'daemon',
    '--listen',
    '127.0.0.1:18447',
    '--storage',
    'disabled',
    '--attachment-policy',
    'e2e-dry-run0=direct',
    '--token-file',
    tokenFile,
  ],
  {
    stdio: 'inherit',
    env: {
      ...process.env,
      NIAC_E2E_DRY_RUN_SIMULATION: '1',
      NIAC_LIBRARY_ROOT: join(directory, 'library'),
      NIAC_CONFIGS_DIR: join(directory, 'configs'),
    },
  },
);
for (const signal of ['SIGINT', 'SIGTERM'] as const) {
  process.on(signal, () => child.kill(signal));
}
child.on('exit', (code) => {
  rmSync(directory, { recursive: true });
  process.exit(code ?? 1);
});
child.on('error', (error) => {
  rmSync(directory, { recursive: true });
  throw error;
});
