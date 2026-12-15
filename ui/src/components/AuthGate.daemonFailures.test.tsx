/**
 * AuthGate.daemonFailures.test.tsx — the connect screen is what a daemon that
 * refuses, 500s or 400s produces, driven through the real session probe
 * rather than a mocked one. A bad daemon degrades to a notice; it never
 * renders the app or crashes.
 */
import { render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import '../i18n';
import { AuthGate } from './AuthGate';

const fetchMock = vi.fn<typeof fetch>();

beforeEach(() => vi.stubGlobal('fetch', fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const apiError = (status: number, code: string, message: string, requestId: string) =>
  Response.json({ code, message, requestId }, { status });

describe.each([
  ['refuses every connection', () => Promise.reject(new TypeError('Failed to fetch'))],
  [
    'answers HTTP 500',
    () =>
      Promise.resolve(
        apiError(500, 'internal', 'The action failed on an internal fault.', 'E2E-500'),
      ),
  ],
  [
    'answers HTTP 400',
    () =>
      Promise.resolve(apiError(400, 'invalid_input', 'The request has invalid fields.', 'E2E-400')),
  ],
])('a daemon that %s', (_name, respond) => {
  it('shows the connect gate with an error, not the app', async () => {
    fetchMock.mockImplementation(respond);
    render(
      <AuthGate>
        <div data-testid="protected">protected content</div>
      </AuthGate>,
    );
    expect(await screen.findByTestId('auth-unreachable')).toBeVisible();
    expect(screen.getByTestId('auth-unreachable-error')).toBeVisible();
    expect(screen.queryByTestId('protected')).not.toBeInTheDocument();
    expect(screen.queryByTestId('error-boundary-fallback')).not.toBeInTheDocument();
  });
});
