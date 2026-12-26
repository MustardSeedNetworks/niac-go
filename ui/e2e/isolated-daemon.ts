import { type ChildProcess, execFileSync, spawn } from 'node:child_process';
import { once } from 'node:events';
import { mkdtemp, open, readFile, rm, writeFile } from 'node:fs/promises';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { resolve } from 'node:path';
import { type APIRequestContext, type BrowserContext, expect, test } from '@playwright/test';
import { TEST_CREDENTIALS, tokenFileContent } from './helpers/auth';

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
  // pid is the running daemon's process ID, so a test can tell an in-place
  // re-exec (same PID) from a new process.
  check: (
    baseURL: string,
    restart: () => Promise<void>,
    pid: () => number | undefined,
  ) => Promise<void>,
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
  // On for a test that signs a person in (signInAsAdministrator): the
  // administrator account TEST_CREDENTIALS names is set up before the start.
  withAdministrator = false,
) {
  const root = await mkdtemp(resolve(tmpdir(), 'niac-browser-isolated-'));
  try {
    await seed?.(root);
    if (withAdministrator) {
      // The data directory is the library root's parent, as the daemon derives it.
      execFileSync(
        resolve('../niac'),
        ['setup', '--data-dir', root, '--password-stdin', '--updates', 'off'],
        {
          input: `${TEST_CREDENTIALS.password}\n`,
          stdio: ['pipe', 'ignore', 'inherit'],
        },
      );
    }
    // The admin token the request fixture and the browser already present.
    const tokenFile = resolve(root, 'tokens.json');
    await writeFile(tokenFile, tokenFileContent(), { mode: 0o600 });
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
    const logFile = resolve(root, 'daemon.log');
    let running: RunningDaemon | undefined;
    const launch = async () => {
      // Appended, so a failure after a restart still shows the run before it.
      const log = await open(logFile, 'a');
      const daemon = spawn(resolve('../niac'), args, {
        env: {
          ...process.env,
          NIAC_CONFIGS_DIR: resolve(root, 'configs'),
          NIAC_LIBRARY_ROOT: resolve(root, 'library'),
          NIAC_E2E_DRY_RUN_SIMULATION: dryRunSimulation ? '1' : '',
        },
        stdio: ['ignore', log.fd, log.fd],
      });
      running = {
        daemon,
        closed: new Promise<void>((done) => daemon.once('close', () => done())),
      };
      let processError: Error | undefined;
      daemon.on('error', (error: Error) => {
        processError = error;
      });
      await once(daemon, 'spawn').finally(() => log.close());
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
    };
    const stop = async () => {
      if (running) await stopIsolatedDaemon(running);
    };
    const errors: unknown[] = [];
    try {
      await launch();
      await check(
        baseURL,
        async () => {
          await stop();
          await launch();
        },
        () => (running?.daemon.exitCode === null ? running.daemon.pid : undefined),
      );
    } catch (error) {
      errors.push(error);
    }
    await stop().catch((error: unknown) => errors.push(error));
    if (errors.length > 0) {
      await test.info().attach('isolated-daemon.log', {
        body: await readFile(logFile),
        contentType: 'text/plain',
      });
      throw joined(errors);
    }
  } finally {
    await rm(root, { recursive: true });
  }
}

/**
 * Sign the page's browser context in as the administrator, the way the sign-in
 * form does, so its requests carry session cookies. The cookie session wins
 * over the bearer the E2E projects also send, so the step-up and every other
 * session-only path see a person, not automation.
 */
export async function signInAsAdministrator(context: BrowserContext, baseURL: string) {
  const response = await context.request.post(`${baseURL}/api/v1/auth/login`, {
    data: { username: TEST_CREDENTIALS.username, password: TEST_CREDENTIALS.password },
  });
  expect(response.ok(), await response.text()).toBe(true);
}

// joined names every error, so a daemon that also stops badly does not hide why
// the test failed.
function joined(errors: unknown[]): unknown {
  if (errors.length === 1) return errors[0];
  const messages = errors.map((error) => (error instanceof Error ? error.message : String(error)));
  return new AggregateError(errors, messages.join('\n\nand then: '), { cause: errors[0] });
}

interface RunningDaemon {
  daemon: ChildProcess;
  closed: Promise<void>;
}

async function stopIsolatedDaemon({ daemon, closed }: RunningDaemon) {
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
