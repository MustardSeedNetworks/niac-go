import { EventEmitter } from 'node:events';
import type { APIRequestContext } from '@playwright/test';
import { beforeEach, expect, it, vi } from 'vitest';
import { withIsolatedDaemon } from '../../e2e/isolated-daemon';

const mocks = vi.hoisted(() => ({
  spawn: vi.fn(),
  rm: vi.fn(),
  writeFile: vi.fn(),
  closeLog: vi.fn(async () => {}),
  attach: vi.fn(),
  check: vi.fn(),
}));
vi.mock('node:child_process', () => ({ spawn: mocks.spawn, default: { spawn: mocks.spawn } }));
vi.mock('node:fs/promises', () => {
  const methods = {
    mkdtemp: async () => '/tmp/niac-fixture-test',
    open: async () => ({ fd: 7, close: mocks.closeLog }),
    readFile: async () => 'cannot open store',
    rm: mocks.rm,
    writeFile: mocks.writeFile,
  };
  return { ...methods, default: methods };
});
vi.mock('@playwright/test', () => ({
  expect: { poll: (callback: () => Promise<boolean>) => ({ toBe: async () => callback() }) },
  test: { info: () => ({ attach: mocks.attach }) },
}));

beforeEach(() => {
  vi.clearAllMocks();
});

it('attaches the output and removes isolated files after a spawn failure without running the check', async () => {
  const child = new EventEmitter();
  Object.assign(child, { exitCode: null, kill: vi.fn() });
  mocks.spawn.mockImplementation(() => {
    queueMicrotask(() => {
      child.emit('error', new Error('spawn failed'));
      child.emit('close');
    });
    return child;
  });
  const request = { get: async () => ({ ok: () => false }) } as unknown as APIRequestContext;
  await expect(withIsolatedDaemon(request, mocks.check)).rejects.toThrow('spawn failed');
  expect(mocks.check).not.toHaveBeenCalled();
  expect(mocks.spawn.mock.calls[0]?.[2]).toMatchObject({ stdio: ['ignore', 7, 7] });
  expect(mocks.closeLog).toHaveBeenCalledOnce();
  expect(mocks.attach).toHaveBeenCalledExactlyOnceWith('isolated-daemon.log', {
    body: 'cannot open store',
    contentType: 'text/plain',
  });
  expect(mocks.rm).toHaveBeenCalledWith('/tmp/niac-fixture-test', { recursive: true });
});

it.each([
  { name: 'a passed test', check: async () => {}, named: [] },
  {
    name: 'a failed test, whose error it keeps',
    check: () => Promise.reject(new Error('the page never loaded')),
    named: ['the page never loaded'],
  },
])('bounds a stuck shutdown after $name, and removes isolated files', async ({ check, named }) => {
  vi.useFakeTimers();
  const child = new EventEmitter();
  const kill = vi.fn((signal: string) => {
    if (signal === 'SIGKILL') child.emit('close');
    return true;
  });
  Object.assign(child, { exitCode: null, signalCode: null, kill });
  mocks.spawn.mockImplementation(() => {
    queueMicrotask(() => child.emit('spawn'));
    return child;
  });
  const request = { get: async () => ({ ok: () => true }) } as unknown as APIRequestContext;
  try {
    const ended = withIsolatedDaemon(request, check).then(() => '', String);
    await vi.waitFor(() => expect(kill).toHaveBeenCalledWith('SIGTERM'));
    await vi.advanceTimersByTimeAsync(5000);
    const message = await ended;
    for (const part of [...named, 'shutdown']) expect(message).toContain(part);
    expect(kill).toHaveBeenCalledWith('SIGKILL');
    expect(mocks.attach).toHaveBeenCalledOnce();
    expect(mocks.rm).toHaveBeenCalledWith('/tmp/niac-fixture-test', { recursive: true });
  } finally {
    vi.useRealTimers();
  }
});
