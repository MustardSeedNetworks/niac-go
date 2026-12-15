/**
 * App.daemonFailures.test.tsx — a daemon that answers every read with
 * unparseable JSON degrades; it does not white-screen the operator. A JSON
 * parse error surfacing during render is exactly what would trip the
 * ErrorBoundary, so the shell must still be there and the fallback absent.
 */
import { render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { ScopeProvider } from './contexts/ScopeContext';
import { MemoryDataRouter } from './test/MemoryDataRouter';

const fetchMock = vi.fn<typeof fetch>();

beforeEach(() => {
  fetchMock.mockImplementation(() =>
    Promise.resolve(
      new Response('invalid json{{{', {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    ),
  );
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

describe('App with a daemon that returns malformed JSON', () => {
  it.each(['/', '/devices'])('keeps the shell on %s and shows no crash fallback', async (path) => {
    render(
      <MemoryDataRouter initialEntries={[path]}>
        <ScopeProvider>
          <App />
        </ScopeProvider>
      </MemoryDataRouter>,
    );
    expect((await screen.findAllByTestId('rail-settings')).length).toBeGreaterThan(0);
    expect(screen.queryByTestId('error-boundary-fallback')).not.toBeInTheDocument();
  });
});
