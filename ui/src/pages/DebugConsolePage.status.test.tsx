/**
 * DebugConsolePage.status.test.tsx — the stream's connection state is a status
 * to read while it holds, and an action only once it has dropped.
 */
import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import { DebugConsolePage } from './DebugConsolePage';

const stream = vi.hoisted(() => ({ connected: true, opened: vi.fn() }));
const scope = vi.hoisted(() => ({ isAdmin: true, loading: false, error: null as string | null }));

vi.mock('../contexts/ScopeContext', () => ({ useScope: () => scope }));

vi.mock('../hooks/useEventSource', () => ({
  useLogStream: () => {
    stream.opened();
    return {
      data: null,
      connected: stream.connected,
      error: null,
      close: vi.fn(),
      reconnect: vi.fn(),
    };
  },
}));

vi.mock('../hooks/useToast', () => ({ useToast: () => ({ addToast: vi.fn() }) }));

beforeEach(() => {
  stream.connected = true;
  stream.opened.mockReset();
  scope.isAdmin = true;
  scope.loading = false;
  scope.error = null;
});

describe('debug console for another role', () => {
  it.each([
    ['en', 'Only an administrator can read the service log.'],
    ['es', 'Solo un administrador puede leer el registro del servicio.'],
  ])('says in %s who may read the log, and opens no stream', async (language, text) => {
    scope.isAdmin = false;
    await i18n.changeLanguage(language);
    render(<DebugConsolePage />);

    expect(screen.getByTestId('debug-admin-only')).toHaveTextContent(text);
    expect(stream.opened).not.toHaveBeenCalled();
    await i18n.changeLanguage('en');
  });

  it('says nothing about roles while the role loads', () => {
    scope.isAdmin = false;
    scope.loading = true;
    render(<DebugConsolePage />);

    expect(screen.queryByTestId('debug-admin-only')).not.toBeInTheDocument();
  });

  it('shows the error, not a rule, when the role could not be read', () => {
    scope.isAdmin = false;
    scope.error = 'The daemon did not answer.';
    render(<DebugConsolePage />);

    expect(screen.getByTestId('debug-admin-only')).toHaveTextContent('The daemon did not answer.');
  });
});

describe('debug console connection status', () => {
  it('says the stream is live as a status, not a button', () => {
    render(<DebugConsolePage />);

    const status = screen.getByTestId('debug-connection-status');
    expect(status).toHaveAttribute('role', 'status');
    expect(status).toHaveTextContent('Live');
    expect(screen.queryByRole('button', { name: 'Reconnect' })).not.toBeInTheDocument();
  });

  it('offers Reconnect, and no status, once the stream has dropped', () => {
    stream.connected = false;
    render(<DebugConsolePage />);

    expect(screen.getByRole('button', { name: 'Reconnect' })).toBe(
      screen.getByTestId('debug-connection-status'),
    );
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });
});
