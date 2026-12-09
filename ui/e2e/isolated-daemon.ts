import { type ChildProcess, spawn } from 'node:child_process';
import { once } from 'node:events';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { resolve } from 'node:path';
import { type APIRequestContext, expect } from '@playwright/test';
import { E2E_ADMIN_TOKEN } from './helpers/auth';

async function unusedPort(): Promise<number> {
  const server = createServer();
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  const address = server.address();
  if (!address || typeof address === 'string') throw new Error('No TCP address assigned');
  await new Promise<void>((done) => server.close(() => done()));
  return address.port;
}

export async function withIsolatedDaemon(
  request: APIRequestContext,
  // restart stops the daemon and starts it again on the same data root,
  // address and flags, as a service restart would.
  check: (baseURL: string, restart: () => Promise<void>) => Promise<void>,
  attachmentPolicy = 'e2e-dry-run0=access:200',
  // Runs with the daemon's data root before it starts, to leave state behind
  // the way an earlier run would have (the recovery record lives in <root>/state).
  seed?: (root: string) => Promise<void>,
  // Off only for a test of the host checks a dry run skips. Such a daemon
  // really opens capture, so its starts must be refused before that happens.
  dryRunSimulation = true,
  // On for a test of approvals the daemon records: it reads and writes a
  // policy file of its own under the data root, which it can as this user,
  // instead of the installed root-owned one.
  ownPolicyFile = false,
) {
  const root = await mkdtemp(resolve(tmpdir(), 'niac-browser-isolated-'));
  try {
    await seed?.(root);
    // The admin token the request fixture and the browser already present.
    const tokenFile = resolve(root, 'tokens.json');
    await writeFile(
      tokenFile,
      JSON.stringify({ tokens: [{ value: E2E_ADMIN_TOKEN, scope: 'admin' }] }),
      { mode: 0o600 },
    );
    const baseURL = `https://127.0.0.1:${await unusedPort()}`;
    const args = [
      'daemon',
      '--listen',
      new URL(baseURL).host,
      '--storage',
      'disabled',
      '--cert-dir',
      resolve(root, 'certs'),
      '--attachment-policy',
      attachmentPolicy,
      '--token-file',
      tokenFile,
      ...(ownPolicyFile
        ? ['--attachment-policy-file', resolve(root, 'attachment-policy.conf')]
        : []),
    ];
    const launch = async (): Promise<RunningDaemon> => {
      const daemon = spawn(resolve('../niac'), args, {
        env: {
          ...process.env,
          NIAC_CONFIGS_DIR: resolve(root, 'configs'),
          NIAC_LIBRARY_ROOT: resolve(root, 'library'),
          NIAC_E2E_DRY_RUN_SIMULATION: dryRunSimulation ? '1' : '',
        },
        stdio: 'ignore',
      });
      const running = {
        daemon,
        closed: new Promise<void>((done) => daemon.once('close', () => done())),
      };
      let processError: Error | undefined;
      daemon.on('error', (error: Error) => {
        processError = error;
      });
      try {
        await once(daemon, 'spawn');
        await expect
          .poll(async () => {
            if (processError) throw processError;
            if (daemon.exitCode !== null)
              throw new Error(`Isolated daemon exited: ${daemon.exitCode}`);
            try {
              return (await request.get(`${baseURL}/__version`)).ok();
            } catch {
              return false;
            } // Listener startup is asynchronous.
          })
          .toBe(true);
      } catch (error) {
        await stopIsolatedDaemon(running.daemon, running.closed);
        throw error;
      }
      return running;
    };
    let running = await launch();
    try {
      await check(baseURL, async () => {
        await stopIsolatedDaemon(running.daemon, running.closed);
        running = await launch();
      });
    } finally {
      await stopIsolatedDaemon(running.daemon, running.closed);
    }
  } finally {
    await rm(root, { recursive: true });
  }
}

interface RunningDaemon {
  daemon: ChildProcess;
  closed: Promise<void>;
}

async function stopIsolatedDaemon(daemon: ChildProcess, closed: Promise<void>) {
  daemon.kill('SIGTERM');
  if (await closedWithinDeadline(closed)) return;
  daemon.kill('SIGKILL');
  await closedWithinDeadline(closed);
  throw new Error('Isolated daemon shutdown exceeded five seconds');
}

async function closedWithinDeadline(closed: Promise<void>): Promise<boolean> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    return await Promise.race([
      closed.then(() => true),
      new Promise<boolean>((done) => {
        timer = setTimeout(() => done(false), 5000);
      }),
    ]);
  } finally {
    clearTimeout(timer);
  }
}
